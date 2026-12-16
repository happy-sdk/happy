// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package engine_test

import (
	"runtime"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/events"
	"github.com/happy-sdk/happy/sdk/services"
	"github.com/happy-sdk/happy/sdk/session"
)

// A service whose callback panics fails; it does not take the application down.
func TestEngineServiceCallbackPanics(t *testing.T) {
	boom := func() { panic("callback exploded") }
	for name, build := range map[string]func(*services.Service) *services.Service{
		"start": func(s *services.Service) *services.Service {
			return s.OnStart(func(*session.Context) error { boom(); return nil })
		},
		"tick": func(s *services.Service) *services.Service {
			return s.Tick(func(*session.Context, time.Time, time.Duration) error { boom(); return nil })
		},
		"tock": func(s *services.Service) *services.Service {
			return s.Tick(func(*session.Context, time.Time, time.Duration) error { return nil }).
				Tock(func(*session.Context, time.Duration, int) error { boom(); return nil })
		},
		"event": func(s *services.Service) *services.Service {
			return s.OnEvent("test", "ping", func(*session.Context, events.Event) error { boom(); return nil })
		},
		"stop": func(s *services.Service) *services.Service {
			return s.OnStop(func(*session.Context, error) error { boom(); return nil })
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			s := build(svc("panicky"))
			e := h.newEngine(nil, nil, s)
			startEngine(h, e)
			info, err := h.sess.ServiceInfo("panicky")
			if !testutils.NoError(t, err) {
				return
			}
			h.sess.Dispatch(s.StartEvent())
			switch name {
			case "event":
				for !info.Running() {
					runtime.Gosched()
				}
				h.sess.Dispatch(events.New("test", "ping").Create("x", nil))
			case "stop":
				for !info.Running() {
					runtime.Gosched()
				}
				h.sess.Dispatch(s.StopEvent())
			}
			h.waitLog("callback exploded")
			// the engine is still there and stops cleanly
			testutils.NoError(t, e.Stop(h.sess))
			testutils.False(t, info.Running())
			if name == "start" || name == "event" {
				testutils.Assert(t, info.Failed())
			}
		})
	}
}
