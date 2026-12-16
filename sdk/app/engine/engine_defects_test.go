// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package engine_test

import (
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/services"
	"github.com/happy-sdk/happy/sdk/services/service"
	"github.com/happy-sdk/happy/sdk/session"
)

// A failing start action leaves the service failed, and it is not started again.
func TestEngineServiceStartFailure(t *testing.T) {
	h := newHarness(t)
	s := svc("broken").OnStart(func(*session.Context) error { return errors.New("no way") })
	e := h.newEngine(nil, nil, s)
	startEngine(h, e)
	info, _ := h.sess.ServiceInfo("broken")
	h.sess.Dispatch(s.StartEvent())
	h.waitLog("no way")
	for !info.Failed() {
		runtime.Gosched()
	}
	testutils.False(t, info.Running())
	h.sess.Dispatch(s.StartEvent())
	h.waitLog("skip starting service due previous errors")
	testutils.NoError(t, e.Stop(h.sess))
}

func TestEngineRetriesServiceStart(t *testing.T) {
	h := newHarness(t)
	var mu sync.Mutex
	var attempts int
	started := make(chan struct{}, 1)
	s := services.New(service.Config{Name: "retry", RetryOnError: true, MaxRetries: 3, RetryBackoff: settings.Duration(time.Millisecond)}).
		OnStart(func(*session.Context) error {
			mu.Lock()
			attempts++
			n := attempts
			mu.Unlock()
			if n < 3 {
				return errors.New("not yet")
			}
			started <- struct{}{}
			return nil
		})
	e := h.newEngine(nil, nil, s)
	startEngine(h, e)
	h.sess.Dispatch(s.StartEvent())
	waitFor(t, started, "retried start")
	h.waitLog("retrying to start the service")
	testutils.NoError(t, e.Stop(h.sess))
	mu.Lock()
	defer mu.Unlock()
	testutils.Equal(t, 3, attempts)
}
