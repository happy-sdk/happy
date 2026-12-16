// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package engine_test

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
	"github.com/happy-sdk/happy/sdk/api"
	"github.com/happy-sdk/happy/sdk/app/engine"
	"github.com/happy-sdk/happy/sdk/events"
	"github.com/happy-sdk/happy/sdk/services"
	"github.com/happy-sdk/happy/sdk/services/service"
	"github.com/happy-sdk/happy/sdk/session"
)

const waitLimit = 30 * time.Second

type noSettings struct{ settings.Settings }

func (s *noSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

// harness is a session whose events reach the channel the engine reads, and
// which can be made ready, as a running application is.
type harness struct {
	t     *testing.T
	sess  *session.Context
	buf   *logging.Buffer
	evch  chan events.Event
	ready events.Event
}

type opt struct {
	key string
	val any
}

func newHarness(t *testing.T, opts ...opt) *harness {
	t.Helper()
	buf := logging.NewBuffer()
	cfg := logging.DefaultConfig()
	cfg.SetSlogOutput = false
	cfg.Level = logging.LevelHappy
	logger := logging.New(cfg, logging.NewTextAdapter(buf))

	bp, err := (&noSettings{}).Blueprint()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	schema, err := bp.Schema("test.module", version.Version("v1.0.0"))
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	profile, err := schema.Profile("test", nil)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	// an option given by the test replaces the default of the same key
	given := make(map[string]bool)
	for _, o := range opts {
		given[o.key] = true
	}
	var all []*options.OptionSpec
	for key, val := range map[string]any{
		"app.address":                 "happy://test.local/engine",
		"app.engine.throttle_ticks":   int64(time.Millisecond),
		"app.services.loader_timeout": int64(10 * time.Second),
		"app.stats.enabled":           false,
	} {
		if !given[key] {
			all = append(all, options.NewOption(key, val))
		}
	}
	for _, o := range opts {
		all = append(all, options.NewOption(o.key, o.val))
	}
	spec, err := options.New("test", all...)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	sealed, err := spec.Seal()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &harness{t: t, buf: buf, evch: make(chan events.Event, 256), ready: session.ReadyEvent()}
	sess, err := (&session.Config{
		Logger:     logger,
		Profile:    profile,
		Opts:       sealed,
		ReadyEvent: h.ready,
		EventCh:    h.evch,
		APIs:       make(map[string]api.Provider),
		Context:    ctx,
		CancelFunc: cancel,
	}).Init()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	h.sess = sess
	t.Cleanup(func() {
		cancel()
		sess.Destroy(nil)
		_ = logger.Dispose()
	})
	return h
}

func (h *harness) makeReady() { h.sess.Dispatch(h.ready) }

// newEngine is an engine reading the harness events.
func (h *harness) newEngine(tick action2Tick, tock action2Tock, svcs ...*services.Service) *engine.Engine {
	h.t.Helper()
	e := engine.New(h.evch, tick, tock)
	for _, svc := range svcs {
		if !testutils.NoError(h.t, e.RegisterService(h.sess, svc)) {
			h.t.FailNow()
		}
	}
	return e
}

type (
	action2Tick = func(sess *session.Context, ts time.Time, delta time.Duration) error
	action2Tock = func(sess *session.Context, delta time.Duration, tps int) error
)

// waitFor blocks until the channel delivers or the test is over.
func waitFor[T any](t *testing.T, ch <-chan T, what string) (v T) {
	t.Helper()
	select {
	case v = <-ch:
	case <-time.After(waitLimit):
		t.Fatalf("timed out waiting for %s", what)
	}
	return v
}

func (h *harness) waitLog(what string) {
	h.t.Helper()
	deadline := time.Now().Add(waitLimit)
	for !strings.Contains(h.buf.String(), what) {
		if time.Now().After(deadline) {
			h.t.Fatalf("log never contained %q:\n%s", what, h.buf.String())
		}
		runtime.Gosched()
	}
}

func svc(name string) *services.Service {
	return services.New(service.Config{Name: settings.String(name)})
}

func startEngine(h *harness, e *engine.Engine) {
	h.t.Helper()
	if !testutils.NoError(h.t, e.Start(h.sess)) {
		h.t.FailNow()
	}
}
