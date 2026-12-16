// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package services_test

import (
	"context"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/pkg/networking/address"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
	"github.com/happy-sdk/happy/sdk/api"
	"github.com/happy-sdk/happy/sdk/events"
	"github.com/happy-sdk/happy/sdk/services"
	"github.com/happy-sdk/happy/sdk/services/service"
	"github.com/happy-sdk/happy/sdk/session"
)

const hostAddress = "happy://test.local/svc"

type noSettings struct{ settings.Settings }

func (s *noSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

// harness is a session whose dispatched events can be read back.
type harness struct {
	t    *testing.T
	sess *session.Context
	buf  *logging.Buffer
	evch chan events.Event
	host *address.Address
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
	given := make(map[string]bool)
	for _, o := range opts {
		given[o.key] = true
	}
	var all []*options.OptionSpec
	if !given["app.address"] {
		all = append(all, options.NewOption("app.address", hostAddress))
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
	h := &harness{t: t, buf: buf, evch: make(chan events.Event, 256)}
	sess, err := (&session.Config{
		Logger:     logger,
		Profile:    profile,
		Opts:       sealed,
		ReadyEvent: session.ReadyEvent(),
		EventCh:    h.evch,
		APIs:       make(map[string]api.Provider),
		Context:    ctx,
		CancelFunc: cancel,
	}).Init()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	h.sess = sess
	if host, err := address.Parse(hostAddress); err == nil {
		h.host = host
	}
	t.Cleanup(func() {
		cancel()
		sess.Destroy(nil)
		_ = logger.Dispose()
	})
	return h
}

// drain returns the events dispatched since the last call.
func (h *harness) drain() []events.Event {
	var evs []events.Event
	for {
		select {
		case ev := <-h.evch:
			evs = append(evs, ev)
		default:
			return evs
		}
	}
}

// container registers a service under the host address.
func (h *harness) container(svc *services.Service) *services.Container {
	h.t.Helper()
	addr, err := h.host.ResolveService(svc.Slug())
	if !testutils.NoError(h.t, err) {
		h.t.FailNow()
	}
	c, err := services.NewContainer(h.sess, addr, svc)
	if !testutils.NoError(h.t, err) {
		h.t.FailNow()
	}
	return c
}

func newService(name string) *services.Service {
	return services.New(service.Config{Name: settings.String(name)})
}

// keys is the scope.key of each event.
func keys(evs []events.Event) []string {
	var out []string
	for _, ev := range evs {
		out = append(out, ev.Scope()+"."+ev.Key())
	}
	return out
}

func waitFor[T any](t *testing.T, ch <-chan T, what string) (v T) {
	t.Helper()
	select {
	case v = <-ch:
	case <-time.After(30 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
	return v
}

// noPanic fails the test when f panics.
func noPanic(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("unexpected panic: %v", r)
		}
	}()
	f()
}
