// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package services_test

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/events"
	"github.com/happy-sdk/happy/sdk/services"
	"github.com/happy-sdk/happy/sdk/services/service"
	"github.com/happy-sdk/happy/sdk/session"
)

func TestNewContainerRejectsNil(t *testing.T) {
	h := newHarness(t)
	addr, err := h.host.ResolveService("x")
	if !testutils.NoError(t, err) {
		return
	}
	_, err = services.NewContainer(h.sess, addr, nil)
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, services.Error), "wraps services.Error")
	_, err = services.NewContainer(h.sess, nil, newService("x"))
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, services.Error), "wraps services.Error")
}

func TestContainerAccessors(t *testing.T) {
	h := newHarness(t)
	svc := services.New(service.Config{Name: "db", RetryOnError: true, MaxRetries: 2, LoaderTimeout: settings.Duration(time.Second)})
	svc.DependsOn("a", "b")
	svc.OnEvent("scope", "key", func(*session.Context, events.Event) error { return nil })
	svc.OnAnyEvent(func(*session.Context, events.Event) error { return nil })
	c := h.container(svc)

	testutils.Equal(t, "db", c.Info().Name())
	testutils.Equal(t, time.Second, c.Info().LoaderTimeout())
	testutils.EqualAny(t, []string{"a", "b"}, c.Dependencies())
	// the caller gets a copy
	c.Dependencies()[0] = "changed"
	testutils.EqualAny(t, []string{"a", "b"}, c.Dependencies())
	testutils.Equal(t, 2, int(c.Settings().MaxRetries))
	testutils.Assert(t, bool(c.Settings().RetryOnError), "retry on error")
	got := c.Listeners()
	slices.Sort(got)
	testutils.EqualAny(t, []string{"any", "scope.key"}, got)
	testutils.Assert(t, !c.HasTick(), "no tick")
	testutils.Equal(t, 0, c.Retries())
	testutils.Assert(t, !c.IsLocked(), "not locked")
	testutils.Assert(t, c.CanRetry(), "can retry before any retry")

	testutils.Equal(t, 0, len(h.container(newService("plain")).Listeners()))
	testutils.Assert(t, h.container(newService("ticker").Tick(func(*session.Context, time.Time, time.Duration) error { return nil })).HasTick(), "tick")
	testutils.Assert(t, !h.container(newService("noretry")).CanRetry(), "retry is off by default")
}

func TestContainerRegister(t *testing.T) {
	t.Run("runs the action", func(t *testing.T) {
		h := newHarness(t)
		var called atomic.Int32
		c := h.container(newService("ok").OnRegister(func(*session.Context) error {
			called.Add(1)
			return nil
		}))
		testutils.NoError(t, c.Register(h.sess))
		testutils.Equal(t, int32(1), called.Load())
	})
	t.Run("builder errors fail the registration", func(t *testing.T) {
		h := newHarness(t)
		svc := newService("twice").OnStart(func(*session.Context) error { return nil })
		svc.OnStart(func(*session.Context) error { return nil })
		err := h.container(svc).Register(h.sess)
		testutils.Error(t, err)
		testutils.Assert(t, errors.Is(err, services.Error), "wraps services.Error")
	})
	t.Run("action error is returned and recorded", func(t *testing.T) {
		h := newHarness(t)
		boom := errors.New("boom")
		c := h.container(newService("fail").OnRegister(func(*session.Context) error { return boom }))
		testutils.Assert(t, errors.Is(c.Register(h.sess), boom), "returns the action error")
		testutils.Assert(t, c.Info().Failed(), "failed")
	})
	t.Run("panic becomes an error", func(t *testing.T) {
		h := newHarness(t)
		c := h.container(newService("panic").OnRegister(func(*session.Context) error { panic("kaboom") }))
		err := c.Register(h.sess)
		testutils.Error(t, err)
		testutils.Assert(t, errors.Is(err, services.Error), "wraps services.Error")
		testutils.Assert(t, c.Info().Failed(), "failed")
	})
}

func TestContainerStartStop(t *testing.T) {
	h := newHarness(t)
	var order []string
	svc := newService("db").
		OnStart(func(*session.Context) error { order = append(order, "start"); return nil }).
		OnStop(func(_ *session.Context, prev error) error {
			testutils.Assert(t, errors.Is(prev, errBoom), "the stop reason reaches OnStop")
			order = append(order, "stop")
			return nil
		})
	c := h.container(svc)

	testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
	testutils.Assert(t, c.Info().Running(), "running")
	evs := h.drain()
	testutils.EqualAny(t, []string{"service.started"}, keys(evs))
	testutils.Equal(t, "db", evs[0].Value().String())
	started := evs[0].Payload().Get("addr")
	testutils.Equal(t, c.Info().Addr().String(), started.String())

	select {
	case <-c.Done():
		t.Fatal("done before the service stopped")
	default:
	}

	testutils.NoError(t, c.Stop(h.sess, errBoom))
	testutils.Assert(t, !c.Info().Running(), "stopped")
	testutils.EqualAny(t, []string{"start", "stop"}, order)
	select {
	case <-c.Done():
	default:
		t.Fatal("Done is not closed after Stop")
	}
	evs = h.drain()
	testutils.EqualAny(t, []string{"service.stopped"}, keys(evs))
	running := evs[0].Payload().Get("running")
	testutils.Equal(t, "false", running.String())
}

var errBoom = errors.New("boom")

func TestContainerStopWhenNotRunning(t *testing.T) {
	h := newHarness(t)
	var stopped atomic.Bool
	c := h.container(newService("idle").OnStop(func(*session.Context, error) error { stopped.Store(true); return nil }))
	testutils.NoError(t, c.Stop(h.sess, nil))
	testutils.Assert(t, !stopped.Load(), "OnStop is not called for a service that never ran")
	testutils.EqualAny(t, []string{"service.stopped"}, keys(h.drain()))
}

func TestContainerStopFailures(t *testing.T) {
	t.Run("the stop action error is returned and reported", func(t *testing.T) {
		h := newHarness(t)
		c := h.container(newService("a").OnStop(func(*session.Context, error) error { return errBoom }))
		testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
		h.drain()
		testutils.Assert(t, errors.Is(c.Stop(h.sess, nil), errBoom), "returns the action error")
		testutils.Assert(t, !c.Info().Running(), "stopped regardless")
		evs := h.drain()
		testutils.Equal(t, 1, len(evs))
		msg := evs[0].Payload().Get("err")
		testutils.Equal(t, "boom", msg.String())
	})
	t.Run("a panic in the stop action is an error", func(t *testing.T) {
		h := newHarness(t)
		c := h.container(newService("b").OnStop(func(*session.Context, error) error { panic("kaboom") }))
		testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
		err := c.Stop(h.sess, nil)
		testutils.Error(t, err)
		testutils.Assert(t, errors.Is(err, services.Error), "wraps services.Error")
		testutils.Assert(t, !c.Info().Running(), "stopped")
	})
}

func TestContainerStartFailures(t *testing.T) {
	t.Run("action error", func(t *testing.T) {
		h := newHarness(t)
		c := h.container(newService("a").OnStart(func(*session.Context) error { return errBoom }))
		testutils.Assert(t, errors.Is(c.Start(h.sess.Context(), h.sess), errBoom), "returns the action error")
		testutils.Assert(t, !c.Info().Running(), "not running")
		testutils.Assert(t, c.Info().Failed(), "failed")
		testutils.Equal(t, 0, len(h.drain()))
	})
	t.Run("action panic", func(t *testing.T) {
		h := newHarness(t)
		c := h.container(newService("b").OnStart(func(*session.Context) error { panic("kaboom") }))
		err := c.Start(h.sess.Context(), h.sess)
		testutils.Assert(t, errors.Is(err, services.Error), "wraps services.Error")
		testutils.Assert(t, !c.Info().Running(), "not running")
		testutils.Assert(t, c.Info().Failed(), "failed")
	})
}

// A start that fails is retried: Start again until the retries run out.
func TestContainerRetries(t *testing.T) {
	h := newHarness(t)
	var attempts atomic.Int32
	svc := services.New(service.Config{
		Name:         "flaky",
		RetryOnError: true,
		MaxRetries:   2,
		RetryBackoff: settings.Duration(time.Millisecond),
	}).OnStart(func(*session.Context) error {
		attempts.Add(1)
		return errBoom
	})
	c := h.container(svc)
	ctx := h.sess.Context()

	testutils.Assert(t, errors.Is(c.Start(ctx, h.sess), errBoom), "first attempt")
	testutils.Equal(t, 1, c.Retries())
	testutils.Assert(t, c.CanRetry(), "can retry")
	testutils.Assert(t, errors.Is(c.Start(ctx, h.sess), errBoom), "second attempt")
	testutils.Assert(t, errors.Is(c.Start(ctx, h.sess), errBoom), "third attempt")
	testutils.Equal(t, 3, c.Retries())
	testutils.Assert(t, !c.CanRetry(), "retries exhausted")

	err := c.Start(ctx, h.sess)
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, services.Error), "wraps services.Error")
	testutils.Assert(t, !errors.Is(err, errBoom), "the action is not called any more")
	testutils.Equal(t, int32(3), attempts.Load())
}

func TestContainerRetryBackoffIsCancelled(t *testing.T) {
	h := newHarness(t)
	svc := services.New(service.Config{
		Name:         "waiting",
		RetryOnError: true,
		MaxRetries:   3,
		RetryBackoff: settings.Duration(time.Hour),
	}).OnStart(func(*session.Context) error { return errBoom })
	c := h.container(svc)

	testutils.Assert(t, errors.Is(c.Start(h.sess.Context(), h.sess), errBoom), "first attempt")

	ctx, cancel := context.WithCancel(h.sess.Context())
	cancel()
	err := c.Start(ctx, h.sess)
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, services.Error), "wraps services.Error")
	testutils.Assert(t, !errors.Is(err, errBoom), "cancelled before the action")
	testutils.Assert(t, !c.Info().Running(), "not running")
}

func TestContainerCancel(t *testing.T) {
	h := newHarness(t)
	c := h.container(newService("a"))
	testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
	c.Cancel(errBoom)
	select {
	case <-c.Done():
	default:
		t.Fatal("Done is not closed after Cancel")
	}
}

func TestContainerDoneFollowsEngineContext(t *testing.T) {
	h := newHarness(t)
	c := h.container(newService("a"))
	ctx, cancel := context.WithCancel(h.sess.Context())
	testutils.NoError(t, c.Start(ctx, h.sess))
	cancel()
	waitFor(t, c.Done(), "the service context to end")
}

func TestContainerHandleEvent(t *testing.T) {
	h := newHarness(t)
	var got []string
	svc := newService("listener").
		OnEvent("app", "ping", func(_ *session.Context, ev events.Event) error {
			got = append(got, "ping:"+ev.Key())
			return nil
		}).
		OnAnyEvent(func(_ *session.Context, ev events.Event) error {
			got = append(got, "any:"+ev.Key())
			return nil
		}).
		OnEvent("app", "bad", func(*session.Context, events.Event) error { return errBoom }).
		OnEvent("app", "panic", func(*session.Context, events.Event) error { panic("kaboom") })
	c := h.container(svc)

	// not running: ignored
	c.HandleEvent(h.sess, events.New("app", "ping"))
	testutils.Equal(t, 0, len(got))

	testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
	c.HandleEvent(h.sess, events.New("app", "ping"))
	testutils.EqualAny(t, []string{"ping:ping", "any:ping"}, sortedCopy(got))
	got = nil
	c.HandleEvent(h.sess, events.New("other", "ping"))
	testutils.EqualAny(t, []string{"any:ping"}, got)

	testutils.Assert(t, !c.Info().Failed(), "no errors yet")
	c.HandleEvent(h.sess, events.New("app", "bad"))
	testutils.Assert(t, c.Info().Failed(), "a listener error is recorded")
	c.HandleEvent(h.sess, events.New("app", "panic"))
	testutils.Equal(t, 2, len(c.Info().Errs()))
	testutils.Assert(t, c.Info().Running(), "a failing listener does not stop the service")
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	slices.Reverse(out)
	return out
}

func TestContainerHandleEventWithoutListeners(t *testing.T) {
	h := newHarness(t)
	c := h.container(newService("deaf"))
	testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
	noPanic(t, func() { c.HandleEvent(h.sess, events.New("app", "ping")) })
}

func TestContainerTick(t *testing.T) {
	h := newHarness(t)
	var calls atomic.Int32
	now := time.Now()
	c := h.container(newService("tick").Tick(func(_ *session.Context, ts time.Time, delta time.Duration) error {
		calls.Add(1)
		testutils.Equal(t, now, ts)
		testutils.Equal(t, time.Second, delta)
		return nil
	}))
	testutils.NoError(t, c.Tick(h.sess, now, time.Second))
	testutils.Equal(t, int32(1), calls.Load())

	testutils.NoError(t, h.container(newService("none")).Tick(h.sess, now, 0))
	testutils.Assert(t, errors.Is(h.container(newService("bad").Tick(func(*session.Context, time.Time, time.Duration) error { return errBoom })).Tick(h.sess, now, 0), errBoom), "tick error")
	err := h.container(newService("panic").Tick(func(*session.Context, time.Time, time.Duration) error { panic("kaboom") })).Tick(h.sess, now, 0)
	testutils.Assert(t, errors.Is(err, services.Error), "panic becomes an error")
}

func TestContainerTock(t *testing.T) {
	h := newHarness(t)
	var calls atomic.Int32
	c := h.container(newService("tock").Tock(func(_ *session.Context, delta time.Duration, tps int) error {
		calls.Add(1)
		testutils.Equal(t, 60, tps)
		return nil
	}))
	testutils.NoError(t, c.Tock(h.sess, time.Second, 60))
	testutils.Equal(t, int32(1), calls.Load())

	testutils.NoError(t, h.container(newService("none")).Tock(h.sess, 0, 0))
	testutils.Assert(t, errors.Is(h.container(newService("bad").Tock(func(*session.Context, time.Duration, int) error { return errBoom })).Tock(h.sess, 0, 0), errBoom), "tock error")
	err := h.container(newService("panic").Tock(func(*session.Context, time.Duration, int) error { panic("kaboom") })).Tock(h.sess, 0, 0)
	testutils.Assert(t, errors.Is(err, services.Error), "panic becomes an error")
}

// A service that ticks well again has its retries forgiven.
func TestContainerTockResetsRetries(t *testing.T) {
	h := newHarness(t)
	svc := services.New(service.Config{Name: "healed", RetryOnError: true, MaxRetries: 3, RetryBackoff: settings.Duration(-1)}).
		OnStart(func(*session.Context) error { return errBoom }).
		Tock(func(*session.Context, time.Duration, int) error { return nil })
	c := h.container(svc)
	testutils.Assert(t, errors.Is(c.Start(h.sess.Context(), h.sess), errBoom), "start fails")
	testutils.Equal(t, 1, c.Retries())
	testutils.NoError(t, c.Tock(h.sess, 0, 0))
	testutils.Equal(t, 0, c.Retries())
}

func TestContainerConcurrentCallTickTock(t *testing.T) {
	h := newHarness(t)
	var ticks, tocks, heard int
	var mu sync.Mutex
	svc := newService("busy").
		Tick(func(*session.Context, time.Time, time.Duration) error { mu.Lock(); ticks++; mu.Unlock(); return nil }).
		Tock(func(*session.Context, time.Duration, int) error { mu.Lock(); tocks++; mu.Unlock(); return nil }).
		OnAnyEvent(func(*session.Context, events.Event) error { mu.Lock(); heard++; mu.Unlock(); return nil })
	c := h.container(svc)
	testutils.NoError(t, c.Start(h.sess.Context(), h.sess))

	const n = 16
	var wg sync.WaitGroup
	for range n {
		wg.Add(4)
		go func() { defer wg.Done(); testutils.NoError(t, c.Tick(h.sess, time.Now(), 0)) }()
		go func() { defer wg.Done(); testutils.NoError(t, c.Tock(h.sess, 0, 0)) }()
		go func() { defer wg.Done(); c.HandleEvent(h.sess, events.New("a", "b")) }()
		go func() { defer wg.Done(); _ = c.Info().Running(); _ = c.Retries(); _ = c.IsLocked() }()
	}
	wg.Wait()
	testutils.Equal(t, n, ticks)
	testutils.Equal(t, n, tocks)
	testutils.Equal(t, n, heard)
	testutils.NoError(t, c.Stop(h.sess, nil))
}

func TestContainerRestart(t *testing.T) {
	h := newHarness(t)
	var starts, stops int
	c := h.container(newService("again").
		OnStart(func(*session.Context) error { starts++; return nil }).
		OnStop(func(*session.Context, error) error { stops++; return nil }))
	for i := 1; i <= 3; i++ {
		testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
		testutils.Assert(t, c.Info().Running(), "running")
		testutils.NoError(t, c.Stop(h.sess, nil))
		testutils.Assert(t, !c.Info().Running(), "stopped")
		testutils.Equal(t, i, starts)
		testutils.Equal(t, i, stops)
	}
}

func TestContainerForceShutdown(t *testing.T) {
	h := newHarness(t)
	var stopped atomic.Bool
	c := h.container(newService("force").OnStop(func(*session.Context, error) error { stopped.Store(true); return nil }))
	testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
	testutils.NoError(t, c.ForceShutdown(h.sess, nil))
	testutils.Assert(t, stopped.Load(), "stop action called")
	testutils.Assert(t, !c.Info().Running(), "stopped")
}

// The shutdown must not hang behind a service which holds its lock
// (for instance one that is still starting): it is reported and stopped.
func TestContainerForceShutdownLockedWarns(t *testing.T) {
	h := newHarness(t)
	entered, release := make(chan struct{}), make(chan struct{})
	c := h.container(newService("slow").OnStart(func(*session.Context) error {
		close(entered)
		<-release
		return nil
	}))
	started := make(chan error, 1)
	go func() { started <- c.Start(h.sess.Context(), h.sess) }()
	waitFor(t, entered, "the start action")
	testutils.Assert(t, c.IsLocked(), "locked while starting")

	stopped := make(chan error, 1)
	go func() { stopped <- c.ForceShutdown(h.sess, nil) }()
	close(release)
	testutils.NoError(t, waitFor(t, started, "start"))
	testutils.NoError(t, waitFor(t, stopped, "force shutdown"))
	testutils.Assert(t, !c.Info().Running(), "stopped")
}

func TestContainerCron(t *testing.T) {
	h := newHarness(t, opt{"app.services.cron_on_service_start", true})
	ran := make(chan struct{}, 4)
	svc := newService("cron").Cron(func(s services.CronScheduler) {
		s.Job("every-hour", "@every 1h", func(*session.Context) error { ran <- struct{}{}; return nil })
		s.Job("broken", "not a cron expression", func(*session.Context) error { return nil })
	})
	c := h.container(svc)
	testutils.NoError(t, c.Register(h.sess))
	testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
	waitFor(t, ran, "the first cron run on start")
	testutils.NoError(t, c.Stop(h.sess, nil))
	testutils.Assert(t, !c.Info().Running(), "stopped")
}

func TestContainerCronNotRunAtStartByDefault(t *testing.T) {
	h := newHarness(t)
	var ran atomic.Int32
	svc := newService("cron").Cron(func(s services.CronScheduler) {
		s.Job("every-hour", "@every 1h", func(*session.Context) error { ran.Add(1); return nil })
	})
	c := h.container(svc)
	testutils.NoError(t, c.Register(h.sess))
	testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
	testutils.NoError(t, c.Stop(h.sess, nil))
	testutils.Equal(t, int32(0), ran.Load())
}

func TestContainerCronJobErrorIsLogged(t *testing.T) {
	h := newHarness(t, opt{"app.services.cron_on_service_start", true})
	done := make(chan struct{})
	svc := newService("cron").Cron(func(s services.CronScheduler) {
		s.Job("failing", "@every 1h", func(*session.Context) error { defer close(done); return errBoom })
	})
	c := h.container(svc)
	testutils.NoError(t, c.Register(h.sess))
	testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
	waitFor(t, done, "the job")
	// Stop waits for the running jobs: the error was logged by then.
	testutils.NoError(t, c.Stop(h.sess, nil))
	testutils.Assert(t, h.buf.String() != "", "something was logged")
}

func TestServiceEvents(t *testing.T) {
	svc := newService("db")
	testutils.Equal(t, "services", svc.StartEvent().Scope())
	testutils.Equal(t, "start.services", svc.StartEvent().Key())
	testutils.Equal(t, "db", svc.StartEvent().Value().String())
	testutils.Equal(t, "stop.services", svc.StopEvent().Key())
	testutils.Equal(t, "db", svc.StopEvent().Value().String())
	testutils.Equal(t, "db", svc.Name())
	testutils.Equal(t, "db", svc.Slug())
}

func TestContainerStopWaitsForFirstCronRun(t *testing.T) {
	h := newHarness(t, opt{"app.services.cron_on_service_start", true})
	started := make(chan struct{})
	release := make(chan struct{})
	var finished atomic.Bool
	svc := newService("cron").Cron(func(s services.CronScheduler) {
		s.Job("first", "@every 1h", func(*session.Context) error {
			close(started)
			<-release
			for range 10000 {
				runtime.Gosched()
			}
			finished.Store(true)
			return nil
		})
	})
	c := h.container(svc)
	testutils.NoError(t, c.Register(h.sess))
	testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
	waitFor(t, started, "the first cron run")
	// Release the job only once Stop has announced that it is waiting.
	go func() {
		for !strings.Contains(h.buf.String(), "waiting jobs to finish") {
			runtime.Gosched()
		}
		close(release)
	}()
	testutils.NoError(t, c.Stop(h.sess, nil))
	testutils.Assert(t, finished.Load(), "Stop returned while the first cron run was still running")
}
