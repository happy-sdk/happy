// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package engine_test

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/app/engine"
	"github.com/happy-sdk/happy/sdk/events"
	"github.com/happy-sdk/happy/sdk/services"
	"github.com/happy-sdk/happy/sdk/services/service"
	"github.com/happy-sdk/happy/sdk/session"
)

func TestEngineStartStop(t *testing.T) {
	h := newHarness(t)
	e := h.newEngine(nil, nil)
	// stopping what never started is not an error
	testutils.NoError(t, e.Stop(h.sess))
	startEngine(h, e)
	testutils.NotNil(t, e.Stats())
	err := e.Start(h.sess)
	testutils.ErrorIs(t, err, engine.Error)
	testutils.Assert(t, strings.Contains(err.Error(), "running"), "got %v", err)
	testutils.NoError(t, e.Stop(h.sess))
	testutils.NoError(t, e.Stop(h.sess))
	err = e.Start(h.sess)
	testutils.Assert(t, err != nil && strings.Contains(err.Error(), "stopped"), "got %v", err)
}

func TestEngineRefusesTockWithoutTick(t *testing.T) {
	h := newHarness(t)
	e := h.newEngine(nil, func(*session.Context, time.Duration, int) error { return nil })
	err := e.Start(h.sess)
	testutils.ErrorIs(t, err, engine.Error)
}

func TestEngineRegisterService(t *testing.T) {
	h := newHarness(t)
	e := engine.New(h.evch, nil, nil)
	err := e.RegisterService(h.sess, nil)
	testutils.ErrorIs(t, err, engine.Error)
	testutils.NoError(t, e.RegisterService(h.sess, svc("one")))
	err = e.RegisterService(h.sess, svc("one"))
	testutils.Assert(t, err != nil && strings.Contains(err.Error(), "already registered"), "got %v", err)

	startEngine(h, e)
	err = e.RegisterService(h.sess, svc("late"))
	testutils.Assert(t, err != nil && strings.Contains(err.Error(), "already running"), "got %v", err)
	testutils.NoError(t, e.Stop(h.sess))
}

func TestEngineRegisterServiceBadAddress(t *testing.T) {
	for _, address := range []string{"%zz", "not an address"} {
		h := newHarness(t, opt{"app.address", address})
		e := engine.New(nil, nil, nil)
		testutils.Error(t, e.RegisterService(h.sess, svc("one")), address)
	}
}

func TestEngineRegisterServicesConcurrently(t *testing.T) {
	h := newHarness(t)
	e := engine.New(h.evch, nil, nil)
	const n = 32
	var wg sync.WaitGroup
	errs := make([]error, n)
	dup := make([]error, n)
	for i := range n {
		wg.Go(func() {
			errs[i] = e.RegisterService(h.sess, svc(fmt.Sprintf("svc%d", i)))
			// every worker also races for the same name
			dup[i] = e.RegisterService(h.sess, svc("shared"))
		})
	}
	wg.Wait()
	for i := range n {
		testutils.NoError(t, errs[i])
	}
	var won int
	for _, err := range dup {
		if err == nil {
			won++
		}
	}
	testutils.Equal(t, 1, won)

	// every one of them is known to the session and starts
	startEngine(h, e)
	for i := range n {
		info, err := h.sess.ServiceInfo(fmt.Sprintf("svc%d", i))
		if testutils.NoError(t, err) {
			testutils.Equal(t, fmt.Sprintf("svc%d", i), info.Slug())
		}
	}
	testutils.NoError(t, e.Stop(h.sess))
}

func TestEngineRegisterEvent(t *testing.T) {
	e := engine.New(nil, nil, nil)
	custom := events.New("test", "custom")
	testutils.NoError(t, e.RegisterEvent(custom.Create(nil, nil)))
	testutils.ErrorIs(t, e.RegisterEvent(custom.Create(nil, nil)), engine.Error)
	// what the engine itself listens for is registered from the start
	testutils.ErrorIs(t, e.RegisterEvent(services.StartEvent.Create(nil, nil)), engine.Error)
	testutils.ErrorIs(t, e.RegisterEvent(service.StoppedEvent.Create(nil, nil)), engine.Error)
}

// A service starts when its start event arrives, ticks and tocks until it is
// asked to stop, and stops on request.
func TestEngineStartsAndStopsServicesOnEvents(t *testing.T) {
	h := newHarness(t)
	started := make(chan struct{}, 1)
	stopped := make(chan error, 1)
	ticked := make(chan struct{}, 1)
	tocked := make(chan struct{}, 1)
	s := svc("worker").
		OnStart(func(*session.Context) error { started <- struct{}{}; return nil }).
		OnStop(func(_ *session.Context, err error) error { stopped <- err; return nil }).
		Tick(func(*session.Context, time.Time, time.Duration) error {
			select {
			case ticked <- struct{}{}:
			default:
			}
			return nil
		}).
		Tock(func(*session.Context, time.Duration, int) error {
			select {
			case tocked <- struct{}{}:
			default:
			}
			return nil
		})
	e := h.newEngine(nil, nil, s)
	startEngine(h, e)
	info, err := h.sess.ServiceInfo("worker")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.False(t, info.Running())

	h.sess.Dispatch(s.StartEvent())
	waitFor(t, started, "service start")
	waitFor(t, ticked, "service tick")
	waitFor(t, tocked, "service tock")
	testutils.Assert(t, info.Running())

	h.sess.Dispatch(s.StopEvent())
	testutils.NoError(t, waitFor(t, stopped, "service stop"))
	// stopping is idempotent: a second request for a stopped service is harmless
	testutils.NoError(t, e.Stop(h.sess))
	testutils.False(t, info.Running())
}

// Starting a service that is running is refused, not repeated.
func TestEngineStartRunningServiceTwice(t *testing.T) {
	h := newHarness(t)
	var starts int
	var mu sync.Mutex
	started := make(chan struct{}, 4)
	s := svc("once").OnStart(func(*session.Context) error {
		mu.Lock()
		starts++
		mu.Unlock()
		started <- struct{}{}
		return nil
	})
	e := h.newEngine(nil, nil, s)
	startEngine(h, e)
	h.sess.Dispatch(s.StartEvent())
	waitFor(t, started, "start")
	h.sess.Dispatch(s.StartEvent())
	h.waitLog("service already running")
	testutils.NoError(t, e.Stop(h.sess))
	mu.Lock()
	defer mu.Unlock()
	testutils.Equal(t, 1, starts)
}

// A bundle start event, as the service loader sends it, starts what its payload lists.
func TestEngineStartsServicesWithTheLoader(t *testing.T) {
	h := newHarness(t)
	a, b := svc("a"), svc("b")
	e := h.newEngine(nil, nil, a, b)
	startEngine(h, e)
	loader := services.NewLoader(h.sess, "a", "b")
	<-loader.Load()
	testutils.NoError(t, loader.Err())
	for _, slug := range []string{"a", "b"} {
		info, err := h.sess.ServiceInfo(slug)
		if testutils.NoError(t, err) {
			testutils.Assert(t, info.Running(), slug)
		}
	}
	testutils.NoError(t, e.Stop(h.sess))
}

func TestEngineIgnoresBadServiceEvents(t *testing.T) {
	h := newHarness(t)
	e := h.newEngine(nil, nil, svc("known"))
	startEngine(h, e)
	for _, ev := range []events.Event{
		services.StartEvent.Create(nil, nil),
		services.StartEvent.Create(42, nil),
		services.StartEvent.Create("not/a/service/../address?", nil),
		services.StartEvent.Create("missing", nil),
		services.StopEvent.Create(nil, nil),
		services.StopEvent.Create("not/a/service/../address?", nil),
	} {
		h.sess.Dispatch(ev)
	}
	h.waitLog("start.services event is not addressable")
	h.waitLog("stop.services event has no payload")
	h.waitLog("no such service to start")
	info, err := h.sess.ServiceInfo("known")
	if testutils.NoError(t, err) {
		testutils.False(t, info.Running())
	}
	testutils.NoError(t, e.Stop(h.sess))
}

func TestEngineEventsReachRunningServices(t *testing.T) {
	h := newHarness(t)
	got := make(chan events.Event, 8)
	anyev := make(chan events.Event, 8)
	s := svc("listener").
		OnEvent("test", "ping", func(_ *session.Context, ev events.Event) error { got <- ev; return nil }).
		OnEvent("test", "fail", func(*session.Context, events.Event) error { return errors.New("handler failed") })
	idle := svc("idle").OnAnyEvent(func(_ *session.Context, ev events.Event) error { anyev <- ev; return nil })
	e := h.newEngine(nil, nil, s, idle)
	testutils.NoError(t, e.RegisterEvent(events.New("test", "barrier").Create(nil, nil)))
	startEngine(h, e)

	// events a service listens for were registered together with the service
	testutils.ErrorIs(t, e.RegisterEvent(events.New("test", "ping").Create(nil, nil)), engine.Error)

	// only running services hear events
	h.sess.Dispatch(s.StartEvent())
	h.sess.Dispatch(idle.StartEvent())
	infos := make([]*service.Info, 0, 2)
	for _, slug := range []string{"listener", "idle"} {
		info, err := h.sess.ServiceInfo(slug)
		if !testutils.NoError(t, err) {
			return
		}
		infos = append(infos, info)
	}
	for _, info := range infos {
		for !info.Running() {
			runtime.Gosched()
		}
	}
	// an event nobody registered is dropped, not delivered
	h.sess.Dispatch(events.New("test", "unknown").Create("x", nil))
	h.sess.Dispatch(events.New("test", "ping").Create("hello", nil))
	testutils.Equal(t, "hello", waitFor(t, got, "ping").Value().String())
	h.sess.Dispatch(events.New("test", "fail").Create("boom", nil))
	h.waitLog("handler failed")
	h.sess.Dispatch(events.New("test", "barrier").Create("last", nil))
	// the any listener heard everything that was registered, and nothing else
	seen := make(map[string]bool)
	for !seen["test.barrier"] {
		ev := waitFor(t, anyev, "any event")
		seen[ev.Scope()+"."+ev.Key()] = true
	}
	testutils.Assert(t, !seen["test.unknown"])
	testutils.Assert(t, seen["test.ping"])
	testutils.NoError(t, e.Stop(h.sess))
}

// A service that fails to register is reported and does not take the engine down.
func TestEngineServiceRegisterFailure(t *testing.T) {
	h := newHarness(t)
	s := svc("badreg").OnRegister(func(*session.Context) error { return errors.New("register refused") })
	e := h.newEngine(nil, nil, s)
	startEngine(h, e)
	h.waitLog("failed to initialize service")
	testutils.NoError(t, e.Stop(h.sess))
}

// A failing tick stops the service; a retrying service is started again.
func TestEngineServiceTickErrorStopsService(t *testing.T) {
	for name, tick := range map[string]bool{"tick": true, "tock": false} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			stopped := make(chan error, 1)
			s := svc("flaky").OnStop(func(_ *session.Context, err error) error { stopped <- err; return nil })
			boom := errors.New("tick broke")
			if tick {
				s.Tick(func(*session.Context, time.Time, time.Duration) error { return boom })
			} else {
				s.Tick(func(*session.Context, time.Time, time.Duration) error { return nil })
				s.Tock(func(*session.Context, time.Duration, int) error { return boom })
			}
			e := h.newEngine(nil, nil, s)
			startEngine(h, e)
			h.sess.Dispatch(s.StartEvent())
			err := waitFor(t, stopped, "stop after error")
			testutils.ErrorIs(t, err, boom)
			testutils.NoError(t, e.Stop(h.sess))
		})
	}
}

func TestEngineDependencyErrorsFailTheStart(t *testing.T) {
	for want, svcs := range map[string][]*services.Service{
		"not registered":       {svc("api").DependsOn("db")},
		"depend on each other": {svc("a").DependsOn("b"), svc("b").DependsOn("a")},
	} {
		h := newHarness(t)
		e := h.newEngine(nil, nil, svcs...)
		testutils.NoError(t, e.Start(h.sess))
		h.waitLog(want)
		select {
		case <-h.sess.Done():
			testutils.ErrorIs(t, h.sess.Err(), engine.Error)
		case <-time.After(waitLimit):
			t.Fatalf("%s: session was not ended", want)
		}
		// a failed engine can not be started again, and has nothing to stop
		err := e.Start(h.sess)
		testutils.Assert(t, err != nil && strings.Contains(err.Error(), "failed"), "got %v", err)
		testutils.NoError(t, e.Stop(h.sess))
	}
}

func TestEngineBadAppAddressFailsDependencyLinking(t *testing.T) {
	h := newHarness(t, opt{"app.address", "%zz"})
	e := engine.New(nil, nil, nil)
	testutils.NoError(t, e.Start(h.sess))
	h.waitLog("invalid URL escape")
	<-h.sess.Done()
	testutils.ErrorIs(t, h.sess.Err(), engine.Error)
}

func TestEngineLoopTicksOnceSessionIsReady(t *testing.T) {
	h := newHarness(t)
	ticks := make(chan time.Duration, 1)
	tocks := make(chan int, 1)
	e := h.newEngine(
		func(_ *session.Context, _ time.Time, d time.Duration) error {
			select {
			case ticks <- d:
			default:
			}
			return nil
		},
		func(_ *session.Context, _ time.Duration, tps int) error {
			select {
			case tocks <- tps:
			default:
			}
			return nil
		})
	startEngine(h, e)
	// no tick before the session is ready
	select {
	case <-ticks:
		t.Fatal("ticked before the session was ready")
	default:
	}
	h.makeReady()
	testutils.Assert(t, waitFor(t, ticks, "engine tick") > 0)
	testutils.Assert(t, waitFor(t, tocks, "engine tock") > 0)
	testutils.NoError(t, e.Stop(h.sess))
}

func TestEngineLoopTickWithoutTock(t *testing.T) {
	h := newHarness(t, opt{"app.engine.throttle_ticks", int64(time.Second)})
	ticked := make(chan struct{}, 1)
	e := h.newEngine(func(*session.Context, time.Time, time.Duration) error {
		select {
		case ticked <- struct{}{}:
		default:
		}
		return nil
	}, nil)
	startEngine(h, e)
	h.makeReady()
	// a tick without a tock; at a throttle of a second the loop keeps no tps
	waitFor(t, ticked, "engine tick")
	testutils.NoError(t, e.Stop(h.sess))
}

func TestEngineLoopErrorsAreDispatched(t *testing.T) {
	tickErr := errors.New("tick failed")
	tockErr := errors.New("tock failed")
	for name, tc := range map[string]struct {
		tick action2Tick
		tock action2Tock
		want string
	}{
		"tick": {
			tick: func(*session.Context, time.Time, time.Duration) error { return tickErr },
			want: "engine tick error",
		},
		"tock": {
			tick: func(*session.Context, time.Time, time.Duration) error { return nil },
			tock: func(*session.Context, time.Duration, int) error { return tockErr },
			want: "tock error",
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			e := h.newEngine(tc.tick, tc.tock)
			startEngine(h, e)
			h.makeReady()
			h.waitLog(tc.want)
			testutils.NoError(t, e.Stop(h.sess))
		})
	}
}

// A panic in the engine tick is recovered and ends the session instead of the process.
func TestEngineLoopPanicEndsSession(t *testing.T) {
	h := newHarness(t)
	e := h.newEngine(func(*session.Context, time.Time, time.Duration) error { panic("tick exploded") }, nil)
	startEngine(h, e)
	h.makeReady()
	select {
	case <-h.sess.Done():
	case <-time.After(waitLimit):
		t.Fatal("session was not ended")
	}
	testutils.ErrorIs(t, h.sess.Err(), engine.Error)
	h.waitLog("tick exploded")
	testutils.NoError(t, e.Stop(h.sess))
}

func TestEngineLoopPanicWithError(t *testing.T) {
	h := newHarness(t)
	e := h.newEngine(func(*session.Context, time.Time, time.Duration) error { panic(errors.New("an error value")) }, nil)
	startEngine(h, e)
	h.makeReady()
	h.waitLog("an error value")
	testutils.NoError(t, e.Stop(h.sess))
}

func TestEngineEndsWhileWaitingForReady(t *testing.T) {
	h := newHarness(t)
	e := h.newEngine(func(*session.Context, time.Time, time.Duration) error { return nil }, nil)
	startEngine(h, e)
	// never ready: stopping the engine releases the loop
	testutils.NoError(t, e.Stop(h.sess))
}

func TestEngineEndsWhenSessionEndsBeforeReady(t *testing.T) {
	h := newHarness(t)
	e := h.newEngine(func(*session.Context, time.Time, time.Duration) error { return nil }, nil)
	startEngine(h, e)
	h.sess.Destroy(nil)
	testutils.NoError(t, e.Stop(h.sess))
}

// Stop waits for a service that is still starting, instead of abandoning it.
func TestEngineStopWhileServiceIsStarting(t *testing.T) {
	h := newHarness(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	stopped := make(chan error, 1)
	s := svc("slow").
		OnStart(func(*session.Context) error {
			close(entered)
			<-release
			return nil
		}).
		OnStop(func(_ *session.Context, err error) error { stopped <- err; return nil })
	e := h.newEngine(nil, nil, s)
	startEngine(h, e)
	h.sess.Dispatch(s.StartEvent())
	waitFor(t, entered, "service start")

	done := make(chan error, 1)
	go func() { done <- e.Stop(h.sess) }()
	h.waitLog("quarantined")
	close(release)
	testutils.NoError(t, waitFor(t, done, "engine stop"))
	testutils.NoError(t, waitFor(t, stopped, "service stop"))
	info, _ := h.sess.ServiceInfo("slow")
	testutils.False(t, info.Running())
	h.waitLog("released lock")
}

// Stop does not return before a service that is busy in a tick has finished it.
func TestEngineStopWaitsForServiceTick(t *testing.T) {
	h := newHarness(t)
	inTick := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var mu sync.Mutex
	var order []string
	note := func(s string) { mu.Lock(); order = append(order, s); mu.Unlock() }
	s := svc("busy").
		Tick(func(*session.Context, time.Time, time.Duration) error {
			once.Do(func() { close(inTick) })
			<-release
			note("tick done")
			return nil
		}).
		OnStop(func(*session.Context, error) error { note("stopped"); return nil })
	e := h.newEngine(nil, nil, s)
	startEngine(h, e)
	h.sess.Dispatch(s.StartEvent())
	waitFor(t, inTick, "service tick")
	done := make(chan error, 1)
	go func() { done <- e.Stop(h.sess) }()
	h.waitLog("quarantined")
	close(release)
	testutils.NoError(t, waitFor(t, done, "engine stop"))
	mu.Lock()
	defer mu.Unlock()
	testutils.Equal(t, "tick done", order[0])
	testutils.Equal(t, "stopped", order[len(order)-1])
}

func TestEngineStatsService(t *testing.T) {
	h := newHarness(t, opt{"app.stats.enabled", true})
	e := h.newEngine(nil, nil)
	startEngine(h, e)
	info, err := h.sess.ServiceInfo("app-runtime-stats")
	if testutils.NoError(t, err) {
		testutils.Assert(t, info.Running())
	}
	testutils.NoError(t, e.Stop(h.sess))
	testutils.False(t, info.Running())
}

func TestEngineStatsServiceCannotBeRegisteredTwice(t *testing.T) {
	h := newHarness(t, opt{"app.stats.enabled", true})
	e := h.newEngine(nil, nil, svc("app-runtime-stats"))
	err := e.Start(h.sess)
	testutils.Error(t, err)
}

func TestEngineWithoutEventChannel(t *testing.T) {
	h := newHarness(t)
	e := engine.New(nil, nil, nil)
	startEngine(h, e)
	h.waitLog("event channel is nil")
	testutils.NoError(t, e.Stop(h.sess))
}
