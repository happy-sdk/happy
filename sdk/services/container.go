// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/pkg/networking/address"
	"github.com/happy-sdk/happy/pkg/vars"
	"github.com/happy-sdk/happy/sdk/events"
	"github.com/happy-sdk/happy/sdk/services/service"
	"github.com/happy-sdk/happy/sdk/session"
)

type Container struct {
	mu       sync.RWMutex
	info     *service.Info
	svc      *Service
	cancel   context.CancelCauseFunc
	ctx      context.Context
	cron     *serviceCron
	retries  int
	lockInfo atomic.Value
}

func NewContainer(sess *session.Context, addr *address.Address, svc *Service) (*Container, error) {
	if svc == nil {
		return nil, fmt.Errorf("%w: service is nil", Error)
	}
	if addr == nil {
		return nil, fmt.Errorf("%w: address is nil", Error)
	}
	container := &Container{
		info: service.NewInfo(svc.Slug(), svc.Name(), addr, time.Duration(svc.settings.LoaderTimeout)),
		svc:  svc,
	}

	if err := session.AttachServiceInfo(sess, container.Info()); err != nil {
		return nil, err
	}
	return container, nil
}

func (c *Container) Cancel(err error) {
	c.rlock("cancel service")
	defer c.mu.RUnlock()
	if c.cancel != nil {
		c.cancel(err)
	}
}

func (c *Container) CanRetry() bool {
	c.rlock("check if service can retry")
	defer c.mu.RUnlock()
	return bool(c.svc.settings.RetryOnError) &&
		int(c.svc.settings.MaxRetries) > 0 &&
		c.retries <= int(c.svc.settings.MaxRetries)
}

// Dependencies are the services this one declared with Service.DependsOn.
func (c *Container) Dependencies() []string {
	c.svc.mu.Lock()
	defer c.svc.mu.Unlock()
	return slices.Clone(c.svc.dependsOn)
}

func (c *Container) Done() <-chan struct{} {
	c.rlock("get done channel")
	defer c.mu.RUnlock()
	return c.ctx.Done()
}

func (c *Container) Info() *service.Info {
	c.rlock("get info")
	defer c.mu.RUnlock()
	return c.info
}

func (c *Container) IsLocked() bool {
	locked := c.mu.TryLock()
	if locked {
		c.mu.Unlock()
	}
	return !locked
}

func (c *Container) HandleEvent(sess *session.Context, ev events.Event) {
	c.rlock("handle event")
	defer c.mu.RUnlock()
	if c.svc.listeners == nil || !c.info.Running() {
		return
	}
	lid := ev.Scope() + "." + ev.Key()
	for sk, listeners := range c.svc.listeners {
		for _, listener := range listeners {
			if sk == "any" || sk == lid {
				if err := recovered("event listener", func() error { return listener(sess, ev) }); err != nil {
					service.AddError(c.info, err)
					sess.Log().Error(err.Error(), slog.String("service", c.info.Addr().String()))
				}
			}
		}
	}
}

func (c *Container) HasTick() bool {
	c.rlock("check for tick")
	defer c.mu.RUnlock()
	return c.svc.tickAction != nil
}

func (c *Container) Listeners() []string {
	c.rlock("get listeners")
	defer c.mu.RUnlock()
	if c.svc.listeners == nil {
		return nil
	}
	var listeners []string
	for sk := range c.svc.listeners {
		listeners = append(listeners, sk)
	}
	return listeners
}

func (c *Container) Register(sess *session.Context) error {
	c.rlock("register service")
	defer c.mu.RUnlock()
	initerrs := errors.Join(c.svc.errs...)
	if initerrs != nil {
		return fmt.Errorf("%w(%s): service failed to initialize: %w", Error, c.info.Name(), initerrs)
	}
	if c.svc.registerAction != nil {
		if err := recovered("register action", func() error { return c.svc.registerAction(sess) }); err != nil {
			service.AddError(c.info, err)
			return err
		}
	}

	if c.svc.cronsetup != nil {
		c.cron = newCron(sess)
		c.svc.cronsetup(c.cron)
	}
	sess.Log().Debug("service registered",
		slog.String("name", c.info.Name()),
		slog.String("service", c.info.Addr().String()))
	return nil
}

func (c *Container) Retries() int {
	c.rlock("get retries")
	defer c.mu.RUnlock()
	return c.retries
}

func (c *Container) Settings() service.Config {
	c.rlock("get settings")
	defer c.mu.RUnlock()
	return c.svc.settings
}

func (c *Container) Start(ectx context.Context, sess *session.Context) (err error) {
	service.MarkStarting(c.info)
	c.rlock("starting service")
	retries := c.retries
	if c.svc.settings.RetryOnError && c.svc.settings.MaxRetries > 0 && c.retries > 0 {
		if c.retries > int(c.svc.settings.MaxRetries) {
			err := fmt.Errorf("%w: service start cancelled: max retries reached", Error)
			service.MarkStopped(c.info)
			service.AddError(c.info, err)
			c.mu.RUnlock()
			return err
		}
		if c.svc.settings.RetryBackoff > 0 {
			ctx, cancel := context.WithTimeout(ectx, time.Duration(c.svc.settings.RetryBackoff))
			defer cancel()
			<-ctx.Done()
			if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				err := fmt.Errorf("%w: service start cancelled: %s", Error, ctx.Err())
				service.MarkStopped(c.info)
				service.AddError(c.info, err)
				c.mu.RUnlock()
				return err
			}
			c.mu.RUnlock()
		}
	} else {
		c.mu.RUnlock()
	}

	if retries > 0 {
		c.lock(fmt.Sprintf("service start retry (%d)", retries))
	} else {
		c.lock("calling service start action")
	}
	defer c.mu.Unlock()

	c.retries++
	if c.svc.startAction != nil {
		if err := recovered("start action", func() error { return c.svc.startAction(sess) }); err != nil {
			service.MarkStopped(c.info)
			service.AddError(c.info, err)
			return err
		}
	}
	if c.cron != nil {
		sess.Log().Log(sess.Context(), logging.LevelHappy.Level(), "starting cron jobs", slog.String("service", c.info.Addr().String()))
		if err := c.cron.Start(); err != nil {
			service.MarkStopped(c.info)
			service.AddError(c.info, err)
			return err
		}
	}

	c.ctx, c.cancel = context.WithCancelCause(ectx) // with engine context
	// Running only now: a service whose start action failed must never look
	// started to a loader polling it.
	service.MarkStarted(c.info)

	payload := new(vars.Map)

	kv := map[string]any{
		"addr":       c.info.Addr().String(),
		"running":    c.info.Running(),
		"started.at": c.info.StartedAt(),
	}
	for k, v := range kv {
		if err := payload.Store(k, v); err != nil {
			service.MarkStopped(c.info)
			service.AddError(c.info, err)
			return err
		}
	}

	sess.Dispatch(service.StartedEvent.Create(c.info.Name(), payload))
	sess.Log().Debug("service started",
		slog.String("service", c.info.Addr().String()),
		slog.String("name", c.info.Name()),
	)
	return nil
}

func (c *Container) Stop(sess *session.Context, e error) (err error) {
	c.rlock("calling service stop")
	defer c.mu.RUnlock()
	if !c.info.Running() {
		sess.Dispatch(service.StoppedEvent.Create(c.info.Name(), nil))
		return nil
	}
	if e != nil {
		sess.Log().Error(e.Error(), slog.String("service", c.info.Addr().String()))
	}
	if c.cron != nil {
		sess.Log().Log(sess.Context(), logging.LevelHappy.Level(), "stopping cron scheduler, waiting jobs to finish", slog.String("service", c.info.Addr().String()))
		if err := c.cron.Stop(); err != nil {
			sess.Log().Error("error while stoping cron", slog.String("service", c.info.Addr().String()), slog.String("err", err.Error()))
		}
	}

	cancelErr := e
	if cancelErr == nil {
		cancelErr = ErrServiceStopped
	}
	if c.cancel != nil {
		c.cancel(cancelErr)
	}
	if c.svc.stopAction != nil {
		err = recovered("stop action", func() error { return c.svc.stopAction(sess, e) })
	}

	service.MarkStopped(c.info)

	payload := new(vars.Map)
	if err != nil {
		if errset := payload.Store("err", err.Error()); errset != nil {
			err = errors.Join(errset, err)
		}
	}

	info := c.info

	kv := map[string]any{
		"name":       info.Name(),
		"addr":       info.Addr().String(),
		"running":    info.Running(),
		"stopped.at": info.StoppedAt(),
	}

	for k, v := range kv {
		if errset := payload.Store(k, v); errset != nil {
			err = errors.Join(err, errset)
		}
	}
	sess.Dispatch(service.StoppedEvent.Create(c.info.Name(), payload))

	sess.Log().Debug("service stopped", slog.String("service", c.info.Addr().String()))
	return err
}

func (c *Container) Tick(sess *session.Context, ts time.Time, delta time.Duration) error {
	c.rlock("call servicetick ")
	defer c.mu.RUnlock()
	if c.svc.tickAction == nil {
		return nil
	}
	return recovered("tick action", func() error { return c.svc.tickAction(sess, ts, delta) })
}

func (c *Container) Tock(sess *session.Context, delta time.Duration, tps int) error {
	c.rlock("tock calling service")
	if c.svc.tockAction == nil {
		c.mu.RUnlock()
		return nil
	}
	if err := recovered("tock action", func() error { return c.svc.tockAction(sess, delta, tps) }); err != nil {
		c.mu.RUnlock()
		return err
	}
	retries := c.retries
	c.mu.RUnlock()

	if retries > 0 {
		c.lock("when resetting service tock retries")
		c.retries = 0
		c.mu.Unlock()
	}
	return nil
}

func (c *Container) ForceShutdown(sess *session.Context, err error) error {
	if !c.IsLocked() {
		// We acquired the lock ourselves as a barrier to ensure no other
		// operation is mid-flight; release it immediately since Stop below
		// manages its own locking. Only this branch may call Unlock, since
		// only this branch actually called lock.
		c.lock("force shutdown")
		c.mu.Unlock()
	} else {
		sess.Log().Warn(fmt.Sprintf("service previously locked when %s", c.lockInfo.Load().(string)))
	}
	return c.Stop(sess, err)
}

func (c *Container) lock(lockInfo string) {
	c.mu.Lock()
	c.lockInfo.Store(lockInfo)
}

func (c *Container) rlock(lockInfo string) {
	c.mu.RLock()
	c.lockInfo.Store(lockInfo)
}

// recovered calls a function a service author wrote, and turns its panic into
// an error: one faulty service must not end the application.
func recovered(what string, call func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%w: panic in %s: %v", Error, what, r)
		}
	}()
	return call()
}
