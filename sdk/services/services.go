// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/pkg/networking/address"
	"github.com/happy-sdk/happy/pkg/scheduling/cron"
	"github.com/happy-sdk/happy/pkg/vars"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/events"
	"github.com/happy-sdk/happy/sdk/services/service"
	"github.com/happy-sdk/happy/sdk/session"
)

var (
	Error             = errors.New("services")
	ErrServiceStopped = errors.New("service stopped")

	// StartEvent starts services defined in payload
	StartEvent = events.New("services", "start.services")
	StopEvent  = events.New("services", "stop.services")
)

type Info interface {
	Running() bool
	Name() string
	StartedAt() time.Time
	StoppedAt() time.Time
	Addr() *address.Address
	Failed() bool
	Errs() map[time.Time]error
}

type ServiceLoader struct {
	started  atomic.Bool // Load was called
	loading  atomic.Bool // Load was called and has not finished
	loaderCh chan struct{}
	errs     []error
	sess     *session.Context
	hostaddr *address.Address
	svcAddrs map[string]string
}

// NewLoader creates a new ServiceLoader instance that initializes and prepares services for loading.
//
// It accepts a session context and an optional list of service addresses. The loader will attempt
// to resolve and store service addresses based on the provided session configuration.
//
// Example usage:
//
//	loader := NewLoader(sess, "serviceA", "serviceB")
//	<-loader.Load()
//	if err := loader.Err(); err != nil {
//	    log.Fatal("Service loading failed:", err)
//	}
//
// Returns a pointer to a ServiceLoader instance.
func NewLoader(sess *session.Context, svcs ...string) *ServiceLoader {
	loader := &ServiceLoader{
		sess:     sess,
		loaderCh: make(chan struct{}),
		svcAddrs: make(map[string]string),
	}
	hostaddr, err := address.Parse(sess.Get("app.address").String())
	if err != nil {
		loader.addErr(err)
		loader.addErr(fmt.Errorf(
			"%w: loader requires valid app.address",
			Error,
		))
		return loader
	}

	loader.hostaddr = hostaddr
	for _, addr := range svcs {
		svcaddr, err := hostaddr.ResolveService(addr)

		if err != nil {
			loader.addErr(err)
		} else {
			loader.svcAddrs[addr] = svcaddr.String()
		}
	}

	return loader
}

// Load starts the service loading process and returns a channel that signals when the loading is complete.
//
// This function ensures that all requested services are either started or their failure is logged. If services
// fail to start within a configured timeout, Load will cancel the process and return an error via Err().
//
// Example:
//
//	loader := NewLoader(sess, "serviceA", "serviceB")
//	<-loader.Load()
//	if err := loader.Err(); err != nil {
//	    log.Fatal("Service loading failed:", err)
//	}
//
// Returns a receive-only channel that signals completion when closed.
func (sl *ServiceLoader) Load() <-chan struct{} {
	if !sl.started.CompareAndSwap(false, true) {
		return sl.loaderCh
	}
	sl.loading.Store(true)
	if len(sl.errs) > 0 {
		sl.cancel(fmt.Errorf(
			"%w: loader initializeton failed",
			Error,
		))
		return sl.loaderCh
	}

	var (
		timeout        time.Duration
		defaultTimeout = sl.sess.Get("app.services.loader_timeout").Duration()
	)

	if defaultTimeout <= 0 {
		defaultTimeout = time.Duration(time.Second * 30)

		sl.sess.Log().Log(
			sl.sess.Context(),
			logging.LevelNotImpl.Level(),
			"service loader using default timeout",
			slog.Duration("timeout", timeout),
			slog.Duration("app.services.loader_timeout", timeout),
		)
	}
	sl.sess.Log().Log(sl.sess.Context(), logging.LevelHappy.Level(), "loading services", slog.String("host", sl.hostaddr.Host()), slog.String("instance", sl.hostaddr.Instance()))

	queue := make(map[string]*service.Info)
	var require []string
	counted := make(map[*service.Info]bool)

	for _, svcaddr := range sl.svcAddrs {
		info, err := sl.sess.ServiceInfo(svcaddr)
		if err != nil {
			sl.cancel(err)
			return sl.loaderCh
		}
		timeout += sl.loadTime(info, defaultTimeout, counted)
		if _, ok := queue[svcaddr]; ok {
			sl.cancel(fmt.Errorf(
				"%w: duplicated service request %s",
				Error,
				svcaddr,
			))
			return sl.loaderCh
		}
		if info.Running() {
			sl.sess.Log().Log(sl.sess.Context(), logging.LevelNotice.Level(),
				"requested service is already running",
				slog.String("service", svcaddr),
			)
			continue
		}
		sl.sess.Log().Log(sl.sess.Context(), logging.LevelHappy.Level(), "requesting service", slog.String("service", svcaddr))
		queue[svcaddr] = info
		require = append(require, svcaddr)
	}

	if len(queue) == 0 {
		// Nothing to start: every requested service is already running or
		// none was requested. Waiting on a timeout derived from no services
		// would expire at once and report a deadline error.
		sl.done()
		return sl.loaderCh
	}

	sl.sess.Dispatch(startEvent(require...))

	ctx, cancel := context.WithTimeout(sl.sess, timeout)

	go func() {
		defer cancel()
		ltick := time.NewTicker(time.Millisecond * 100)
		defer ltick.Stop()
		qlen := len(queue)

	loader:
		for {
			select {
			case <-ctx.Done():
				sl.sess.Log().Info("loader context done")
				for _, status := range queue {
					if !status.Running() {
						sl.addErr(fmt.Errorf("service did not load on time %s", status.Addr().String()))
					}
				}
				sl.cancel(ctx.Err())
				return
			case <-ltick.C:
				var loaded int
				for _, status := range queue {
					if errs := status.Errs(); errs != nil {
						for _, err := range errs {
							sl.addErr(err)
						}
						var addr string
						if status.Addr() != nil {
							addr = status.Addr().String()
						}
						sl.cancel(fmt.Errorf("%w: service loader failed to load required services %s, %s", Error, addr, errors.Join(sl.errs...)))
						return
					}
					if status.Running() {
						loaded++
					}
				}
				if loaded == qlen {
					break loader
				}
			}
		}
		sl.done()
	}()

	return sl.loaderCh
}

// loadTime is how long a service may take to load: its own loader timeout and
// that of everything it depends on which is not running, each counted once.
func (sl *ServiceLoader) loadTime(info *service.Info, fallback time.Duration, counted map[*service.Info]bool) time.Duration {
	if counted[info] {
		return 0
	}
	counted[info] = true
	timeout := info.LoaderTimeout()
	if timeout <= 0 {
		timeout = fallback
	}
	for _, addr := range info.Dependencies() {
		needed, err := sl.sess.ServiceInfo(addr)
		if err != nil || needed.Running() {
			continue
		}
		timeout += sl.loadTime(needed, fallback, counted)
	}
	return timeout
}

// Err returns an aggregated error if any occurred during the service loading process.
//
// It should be called **after** the Load() channel unlocks to check whether loading was successful.
//
// Example:
//
//	loader := NewLoader(sess, "serviceA")
//	<-loader.Load()
//	if err := loader.Err(); err != nil {
//	    log.Fatal("Failed to load services:", err)
//	}
//
// Returns an error or nil if no errors occurred.
func (sl *ServiceLoader) Err() error {
	if sl.loading.Load() {
		return fmt.Errorf("%w: service loader error checked before loader finished! did you wait for .Loaded?", Error)
	}
	return errors.Join(sl.errs...)
}

// ResolveAddress resolves the given service name or address `s` into a full service address
// based on the current application’s configuration.
//
// It retrieves the base application address from the session context (`app.address`)
// and attempts to resolve `s` into a complete service address.
//
// Example:
//
//	addr, err := ResolveAddress(sess, "serviceA")
//	if err != nil {
//	    log.Fatal("Failed to resolve service address:", err)
//	}
//	fmt.Println("Resolved address:", addr)
//
// Returns the resolved service address as a string or an error if resolution fails.
func ResolveAddress(sess *session.Context, s string) (string, error) {
	hostaddr, err := address.Parse(sess.Get("app.address").String())
	if err != nil {
		return "", err
	}
	return resolveAddress(hostaddr, s)
}

func resolveAddress(hostaddr *address.Address, s string) (string, error) {
	addr, err := hostaddr.ResolveService(s)
	if err != nil {
		return "", err
	}
	return addr.String(), nil
}

// cancel is used internally to cancel loading
func (sl *ServiceLoader) cancel(reason error) {
	sl.sess.Log().Info("service loader canceled", slog.String("reason", reason.Error()))
	sl.addErr(reason)
	sl.loading.Store(false)
	close(sl.loaderCh)
}

func (sl *ServiceLoader) done() {
	sl.loading.Store(false)
	svcCount := len(sl.svcAddrs)
	svcMessage := fmt.Sprintf("%d service", svcCount)
	if svcCount > 1 {
		svcMessage += "s"
	}
	sl.sess.Log().Debug(fmt.Sprintf("service loader completed loading %s", svcMessage))
	close(sl.loaderCh)
}

func (sl *ServiceLoader) addErr(err error) {
	if err == nil {
		return
	}
	sl.errs = append(sl.errs, err)
}

func startEvent(svcs ...string) events.Event {
	payload := new(vars.Map)
	var errs []error
	for i, url := range svcs {
		if err := payload.Store(fmt.Sprintf("service.%d", i), url); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		_ = payload.Store("err", errors.Join(errs...).Error())
	}

	return StartEvent.Create("bundle", payload)
}

type serviceCron struct {
	sess     *session.Context
	lib      *cron.Cron
	jobIDs   []cron.EntryID
	jobInfos map[cron.EntryID]cronInfo
	// first tracks the first-run jobs started outside the scheduler so
	// that Stop waits for them as well.
	first sync.WaitGroup
}
type cronInfo struct {
	Name string
	Expr string
}

func newCron(sess *session.Context) *serviceCron {
	c := &serviceCron{
		jobInfos: make(map[cron.EntryID]cronInfo),
	}
	c.sess = sess
	c.lib = cron.New(cron.WithParser(cron.OptionalSecondParser()))
	return c
}

func (cs *serviceCron) Job(name, expr string, cb action.Action) {

	id, err := cs.lib.AddFunc(expr, func() {
		if err := cb(cs.sess); err != nil {
			cs.sess.Log().Error(fmt.Sprintf("%s:%s:%s", Error, cron.Error, err))
		}
	})
	if id == -1 {
		cs.sess.Log().Debug(fmt.Sprintf("cron(disabled): %s", name))
		return
	}
	cs.jobIDs = append(cs.jobIDs, id)
	cs.jobInfos[id] = cronInfo{name, expr}
	if err != nil {
		cs.sess.Log().Error(fmt.Sprintf(
			"%s:%s: failed to add job",
			Error,
			cron.Error), slog.Int("id", int(id)), slog.String("name", name), slog.String("expr", expr), slog.String("err", err.Error()))
		return
	}
}

func (cs *serviceCron) Start() error {
	if cs.sess.Get("app.services.cron_on_service_start").Bool() {
		for _, id := range cs.jobIDs {
			info, ok := cs.jobInfos[id]
			if !ok {
				cs.sess.Log().Error(fmt.Errorf("%w:%w: failed to find job info", Error, cron.Error).Error(), slog.Int("id", int(id)))
				continue
			}
			cs.sess.Log().Log(cs.sess.Context(), logging.LevelHappy.Level(), "executing cron first time", slog.Int("job-id", int(id)), slog.String("name", info.Name), slog.String("expr", info.Expr))
			job := cs.lib.Entry(id)
			if job.Job != nil {
				cs.first.Add(1)
				go func() {
					defer cs.first.Done()
					job.Job.Run()
				}()
			}
		}
	}
	cs.lib.Start()
	return nil
}

func (cs *serviceCron) Stop() error {
	ctx := cs.lib.Stop()
	<-ctx.Done()
	cs.first.Wait()
	return nil
}
