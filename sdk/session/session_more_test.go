// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package session

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/pkg/networking/address"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/api"
	"github.com/happy-sdk/happy/sdk/events"
	"github.com/happy-sdk/happy/sdk/internal"
	"github.com/happy-sdk/happy/sdk/services/service"
)

type otherAPI struct{ api.Provider }

// newConfig returns a valid Config and the event channel it dispatches to.
func newConfig(t *testing.T, opts ...*options.OptionSpec) (Config, chan events.Event, *logging.Buffer) {
	t.Helper()
	buf := logging.NewBuffer()
	lc := logging.DefaultConfig()
	lc.SetSlogOutput = false
	lc.Level = logging.LevelInfo
	logger := logging.New(lc, logging.NewTextAdapter(buf))
	t.Cleanup(func() { _ = logger.Dispose() })

	bp, err := (&testSettings{}).Blueprint()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	schema, err := bp.Schema("test.module", "v1.0.0")
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	profile, err := schema.Profile("test", nil)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	spec, err := options.New("test", opts...)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	sealed, err := spec.Seal()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	ctx, cancel := context.WithCancel(context.Background())
	evch := make(chan events.Event, 4)
	return Config{
		Logger:     logger,
		Profile:    profile,
		Opts:       sealed,
		ReadyEvent: ReadyEvent(),
		EventCh:    evch,
		APIs:       map[string]api.Provider{},
		Context:    ctx,
		CancelFunc: cancel,
	}, evch, buf
}

func TestInitRejectsIncompleteConfig(t *testing.T) {
	tests := []struct {
		name string
		mod  func(c *Config)
		want string
	}{
		{"logger", func(c *Config) { c.Logger = nil }, "logger is nil"},
		{"profile", func(c *Config) { c.Profile = nil }, "profile is nil"},
		{"opts", func(c *Config) { c.Opts = nil }, "options is nil"},
		{"ready", func(c *Config) { c.ReadyEvent = nil }, "ready event is nil"},
		{"evch", func(c *Config) { c.EventCh = nil }, "event channel is nil"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, _, _ := newConfig(t)
			tt.mod(&cfg)
			sess, err := cfg.Init()
			testutils.Nil(t, sess)
			if !testutils.Error(t, err) {
				return
			}
			testutils.Assert(t, errors.Is(err, Error), "error should wrap session.Error: %v", err)
			testutils.ContainsString(t, err.Error(), tt.want)
		})
	}
}

func TestInitInvalidTimeLocation(t *testing.T) {
	cfg, _, _ := newConfig(t, options.NewOption("app.datetime.location", "Not/AZone"))
	sess, err := cfg.Init()
	testutils.Nil(t, sess)
	if !testutils.Error(t, err) {
		return
	}
	testutils.ContainsString(t, err.Error(), "failed to load time location")
}

func TestInitTimeLocation(t *testing.T) {
	cfg, _, _ := newConfig(t, options.NewOption("app.datetime.location", "Europe/Tallinn"))
	sess, err := cfg.Init()
	if !testutils.NoError(t, err) {
		return
	}
	defer sess.Destroy(nil)
	ts := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	testutils.Equal(t, "Europe/Tallinn", sess.Time(ts).Location().String())
	testutils.Equal(t, 14, sess.Time(ts).Hour())
}

func TestDispatchForwardsEventsAndReadyEvent(t *testing.T) {
	cfg, evch, _ := newConfig(t)
	ready := cfg.ReadyEvent
	sess, err := cfg.Init()
	if !testutils.NoError(t, err) {
		return
	}
	defer sess.Destroy(nil)

	select {
	case <-sess.Ready():
		t.Fatal("session ready before ready event")
	default:
	}

	// the ready event is consumed, never forwarded
	sess.Dispatch(ready)
	<-sess.Ready()
	testutils.Equal(t, 0, len(evch))

	ev := events.New("test", "forward").Create("k", nil)
	sess.Dispatch(ev)
	testutils.Equal(t, 1, len(evch))
	testutils.Assert(t, <-evch == ev, "forwarded event differs")

	// a second delivery of the ready event is forwarded as a normal event
	sess.Dispatch(ready)
	testutils.Equal(t, 1, len(evch))
}

func TestDispatchAfterTerminate(t *testing.T) {
	cfg, evch, buf := newConfig(t)
	sess, err := cfg.Init()
	if !testutils.NoError(t, err) {
		return
	}
	defer sess.Destroy(nil)

	sess.Dispatch(internal.TerminateSessionEvent)
	_, open := <-evch
	testutils.Assert(t, !open, "event channel should be closed")

	sess.Dispatch(events.New("test", "late").Create("k", nil))
	testutils.ContainsString(t, buf.String(), "event channel is closed, dropping event")

	// terminating twice is harmless
	notPanics(t, func() { sess.Dispatch(internal.TerminateSessionEvent) })
}

func TestTerminateAfterDestroyDropsDone(t *testing.T) {
	cfg, _, _ := newConfig(t)
	sess, err := cfg.Init()
	if !testutils.NoError(t, err) {
		return
	}
	done := sess.Done()
	sess.Destroy(nil)
	<-done
	sess.Dispatch(internal.TerminateSessionEvent)
	// Done after terminate hands out a fresh channel, not the closed one.
	select {
	case <-sess.Done():
		t.Fatal("done channel should have been reset")
	default:
	}
}

func TestDestroySemantics(t *testing.T) {
	cfg, _, _ := newConfig(t)
	sess, err := cfg.Init()
	if !testutils.NoError(t, err) {
		return
	}
	done := sess.Done()
	ready := sess.Ready()
	boom := errors.New("boom")

	sess.Destroy(nil)
	<-done
	<-ready
	<-sess.Context().Done()
	testutils.Assert(t, errors.Is(sess.Err(), ErrExitSuccess), "err: %v", sess.Err())

	// a real error replaces a success exit
	sess.Destroy(boom)
	testutils.Assert(t, errors.Is(sess.Err(), boom), "err: %v", sess.Err())

	// once a real error is set it stays, even against another success
	sess.Destroy(nil)
	sess.Destroy(errors.New("later"))
	testutils.Assert(t, errors.Is(sess.Err(), boom), "err: %v", sess.Err())
	testutils.Assert(t, !sess.CanRecover(nil), "failed session must not recover")

	// a destroyed session reports ErrDestroyed for any Value lookup
	testutils.Assert(t, sess.Value("x") == ErrDestroyed, "value should be ErrDestroyed")
}

func TestDestroyBeforeDoneRequested(t *testing.T) {
	cfg, _, _ := newConfig(t)
	sess, err := cfg.Init()
	if !testutils.NoError(t, err) {
		return
	}
	sess.Destroy(nil)
	select {
	case <-sess.Done():
	default:
		t.Fatal("Done requested after Destroy should not block forever")
	}
}

func TestWait(t *testing.T) {
	t.Run("running", func(t *testing.T) {
		cfg, _, _ := newConfig(t)
		sess, err := cfg.Init()
		if !testutils.NoError(t, err) {
			return
		}
		defer sess.Destroy(nil)
		ch := sess.Wait(false)
		select {
		case <-ch:
			t.Fatal("wait returned before session ended")
		default:
		}
		sess.Destroy(nil)
		<-ch
	})
	t.Run("released", func(t *testing.T) {
		cfg, _, _ := newConfig(t)
		sess, err := cfg.Init()
		if !testutils.NoError(t, err) {
			return
		}
		defer sess.Destroy(nil)
		sess.Release()
		sess.Wait(false)
	})
	t.Run("terminated", func(t *testing.T) {
		cfg, _, _ := newConfig(t)
		sess, err := cfg.Init()
		if !testutils.NoError(t, err) {
			return
		}
		sess.Destroy(nil)
		<-sess.Wait(false)
	})
}

func TestDeadlineHasNone(t *testing.T) {
	sess, _, cleanup, err := CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()
	_, ok := sess.Deadline()
	testutils.Assert(t, !ok, "session has no deadline")
}

func TestValueSignalContext(t *testing.T) {
	// A cancelled signal context ends the session when Value is asked for
	// the session-internal key, as the standard library does on context probing.
	for _, tt := range []struct {
		name      string
		wait      bool
		release   bool
		wantExit  bool
		wantAlive bool
	}{
		{name: "interrupt", wantExit: false},
		{name: "interrupt while waiting", wait: true, wantExit: true},
		{name: "released ignores", release: true, wantAlive: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, _, _ := newConfig(t)
			sess, err := cfg.Init()
			if !testutils.NoError(t, err) {
				return
			}
			defer sess.Destroy(nil)
			if tt.wait {
				sess.Wait(false)
			}
			if tt.release {
				// Release cancels the signal ctx, but must not end the session
				sess.Release()
			} else {
				sess.sigCancel() // stands in for SIGINT
			}
			var k *int
			_ = sess.Value(k)
			if tt.wantAlive {
				testutils.Nil(t, sess.Err())
				return
			}
			if !testutils.Error(t, sess.Err()) {
				return
			}
			testutils.Equal(t, tt.wantExit, errors.Is(sess.Err(), ErrExitSuccess))
			testutils.Equal(t, tt.wantExit, sess.CanRecover(nil))
		})
	}
}

func TestValueLookups(t *testing.T) {
	sess, _, cleanup, err := CreateTestSession(nil, options.NewOption("a.b", "val"))
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()
	testutils.Equal(t, "val", fmt.Sprint(sess.Value("a.b")))
	testutils.Nil(t, sess.Value("missing"))
	testutils.Nil(t, sess.Value(42))
}

func mustInfo(t *testing.T, addr string) *service.Info {
	t.Helper()
	a, err := address.Parse(addr)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return service.NewInfo("svc", "Service", a, time.Second)
}

func TestServiceInfo(t *testing.T) {
	cfg, _, _ := newConfig(t, options.NewOption("app.address", "happy://localhost/inst"))
	sess, err := cfg.Init()
	if !testutils.NoError(t, err) {
		return
	}
	defer sess.Destroy(nil)

	info := mustInfo(t, "happy://localhost/inst/service/svc")
	if !testutils.NoError(t, AttachServiceInfo(sess, info)) {
		return
	}

	// by short name and by full address
	for _, name := range []string{"svc", "happy://localhost/inst/service/svc"} {
		got, err := sess.ServiceInfo(name)
		if !testutils.NoError(t, err) {
			continue
		}
		testutils.Assert(t, got == info, "wrong info for %s", name)
	}

	got, err := sess.ServiceInfo("nope")
	testutils.Nil(t, got)
	if testutils.Error(t, err) {
		testutils.Assert(t, errors.Is(err, Error), "err: %v", err)
		testutils.ContainsString(t, err.Error(), "unknown service")
	}
}

func TestAPIs(t *testing.T) {
	sess, _, cleanup, err := CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()

	a := &testAPI{}
	if !testutils.NoError(t, sess.AttachAPI("one", a)) {
		return
	}
	err = sess.AttachAPI("one", &testAPI{})
	if testutils.Error(t, err) {
		testutils.ContainsString(t, err.Error(), "already registered")
	}

	got, err := APIBySlug[*testAPI](sess, "one")
	testutils.NoError(t, err)
	testutils.Assert(t, got == a, "wrong api")

	_, err = APIBySlug[*testAPI](sess, "missing")
	testutils.Error(t, err)
	_, err = APIBySlug[*otherAPI](sess, "one")
	if testutils.Error(t, err) {
		testutils.ContainsString(t, err.Error(), "unable to cast")
	}

	var found *testAPI
	testutils.NoError(t, API(sess, &found))
	testutils.Assert(t, found == a, "wrong api")
	var none *otherAPI
	testutils.Error(t, API(sess, &none))
	testutils.Nil(t, none)
}

type descSettings struct {
	settings.Settings
	Name settings.String `key:"name,save" default:"x" desc:"the name"`
}

func (s *descSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func TestSettingsPrecedenceInHasGetDescribe(t *testing.T) {
	sess, _, cleanup, err := CreateTestSession(&descSettings{}, options.NewOption("opt.key", "ov"))
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()
	testutils.Assert(t, sess.Has("name"), "setting visible")
	testutils.Equal(t, "x", sess.Get("name").String())
	testutils.Equal(t, "the name", sess.Describe("name"))
	testutils.Equal(t, "undefined", sess.Describe("missing"))
}

func TestSettingsWarnsWhenProfileNotLoaded(t *testing.T) {
	cfg, _, buf := newConfig(t)
	sess, err := cfg.Init()
	if !testutils.NoError(t, err) {
		return
	}
	defer sess.Destroy(nil)
	sess.profile = nil
	testutils.Nil(t, sess.Settings())
	testutils.ContainsString(t, buf.String(), "session profile not loaded")
	// without a profile Has/Get/Describe fall back to options
	testutils.Assert(t, !sess.Has("name"), "no profile, no setting")
	testutils.Equal(t, "undefined", sess.Describe("name"))
}

func TestDestroyConcurrentWithReaders(t *testing.T) {
	cfg, _, _ := newConfig(t, options.NewOption("k", "v"))
	sess, err := cfg.Init()
	if !testutils.NoError(t, err) {
		return
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = sess.Value("k")
			_ = sess.Err()
			_ = sess.Valid()
			sess.Destroy(nil)
			<-sess.Done()
			<-sess.Context().Done()
		}()
	}
	wg.Wait()
	testutils.Assert(t, errors.Is(sess.Err(), ErrExitSuccess), "err: %v", sess.Err())
}

func notPanics(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("unexpected panic: %v", r)
		}
	}()
	f()
}
