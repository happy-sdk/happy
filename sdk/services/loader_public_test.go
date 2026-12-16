// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package services_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/services"
	"github.com/happy-sdk/happy/sdk/services/service"
	"github.com/happy-sdk/happy/sdk/session"
)

func TestResolveAddressInvalidHost(t *testing.T) {
	h := newHarness(t, opt{"app.address", "%zz"})
	_, err := services.ResolveAddress(h.sess, "db")
	testutils.Error(t, err)
}

func TestLoaderInvalidAppAddress(t *testing.T) {
	h := newHarness(t, opt{"app.address", "%zz"})
	l := services.NewLoader(h.sess, "db")
	waitFor(t, l.Load(), "the loader")
	err := l.Err()
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, services.Error), "wraps services.Error")
}

func TestLoaderUnresolvableService(t *testing.T) {
	h := newHarness(t)
	l := services.NewLoader(h.sess, "happy://other.host/svc/service/db")
	waitFor(t, l.Load(), "the loader")
	err := l.Err()
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, services.Error), "wraps services.Error")
}

func TestLoaderUnknownService(t *testing.T) {
	h := newHarness(t)
	l := services.NewLoader(h.sess, "missing")
	waitFor(t, l.Load(), "the loader")
	testutils.Error(t, l.Err())
	testutils.Equal(t, 0, len(h.drain()))
}

func TestLoaderNothingRequested(t *testing.T) {
	h := newHarness(t)
	l := services.NewLoader(h.sess)
	waitFor(t, l.Load(), "the loader")
	testutils.NoError(t, l.Err())
	testutils.Equal(t, 0, len(h.drain()))
}

func TestLoaderServiceAlreadyRunning(t *testing.T) {
	h := newHarness(t)
	c := h.container(newService("db"))
	testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
	h.drain()

	l := services.NewLoader(h.sess, "db")
	waitFor(t, l.Load(), "the loader")
	testutils.NoError(t, l.Err())
	testutils.Equal(t, 0, len(h.drain()))
}

func TestLoaderDuplicatedRequest(t *testing.T) {
	h := newHarness(t)
	h.container(newService("db"))
	// the same service, by slug and by address
	l := services.NewLoader(h.sess, "db", "happy://test.local/svc/service/db")
	waitFor(t, l.Load(), "the loader")
	err := l.Err()
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, services.Error), "wraps services.Error")
}

// The loader asks for the services to start and returns once they run.
func TestLoaderLoadsServices(t *testing.T) {
	h := newHarness(t)
	db := h.container(newService("db"))
	api := h.container(newService("api"))

	l := services.NewLoader(h.sess, "db", "api")
	done := l.Load()
	// Load asks for the start of the services requested
	evs := h.drain()
	testutils.EqualAny(t, []string{"services.start.services"}, keys(evs))
	testutils.Assert(t, evs[0].Payload().Get("service.0").String() != "", "the first service is named")
	testutils.Assert(t, evs[0].Payload().Get("service.1").String() != "", "the second service is named")

	testutils.NoError(t, db.Start(h.sess.Context(), h.sess))
	testutils.NoError(t, api.Start(h.sess.Context(), h.sess))
	waitFor(t, done, "the loader")
	testutils.NoError(t, l.Err())
}

func TestLoaderServiceFailsToStart(t *testing.T) {
	h := newHarness(t)
	c := h.container(newService("db").OnStart(func(*session.Context) error { return errBoom }))

	l := services.NewLoader(h.sess, "db")
	done := l.Load()
	testutils.Assert(t, errors.Is(c.Start(h.sess.Context(), h.sess), errBoom), "start fails")
	waitFor(t, done, "the loader")
	err := l.Err()
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, services.Error), "wraps services.Error")
	testutils.Assert(t, errors.Is(err, errBoom), "carries the error of the service")
}

func TestLoaderTimesOut(t *testing.T) {
	h := newHarness(t)
	h.container(services.New(service.Config{Name: "slow", LoaderTimeout: settings.Duration(time.Millisecond)}))

	l := services.NewLoader(h.sess, "slow")
	waitFor(t, l.Load(), "the loader")
	err := l.Err()
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, errDeadline), "the deadline passed")
}

var errDeadline = context.DeadlineExceeded

func TestLoaderStopsWithTheSession(t *testing.T) {
	h := newHarness(t)
	h.container(newService("never"))

	l := services.NewLoader(h.sess, "never")
	done := l.Load()
	h.sess.Destroy(nil)
	waitFor(t, done, "the loader")
	testutils.Error(t, l.Err())
}

func TestLoaderUsesTheConfiguredDefaultTimeout(t *testing.T) {
	h := newHarness(t, opt{"app.services.loader_timeout", time.Millisecond})
	h.container(newService("slow"))
	l := services.NewLoader(h.sess, "slow")
	waitFor(t, l.Load(), "the loader")
	testutils.Assert(t, errors.Is(l.Err(), errDeadline), "the deadline passed")
}

func TestLoaderDependenciesExtendTheTimeout(t *testing.T) {
	h := newHarness(t)
	h.container(services.New(service.Config{Name: "db", LoaderTimeout: settings.Duration(time.Hour)}))
	api := h.container(services.New(service.Config{Name: "api", LoaderTimeout: settings.Duration(time.Millisecond)}).DependsOn("db"))
	service.SetDependencies(api.Info(), api.Dependencies())

	l := services.NewLoader(h.sess, "api")
	done := l.Load()
	// the dependency is not running: its hour is added, so nothing timed out
	select {
	case <-done:
		t.Fatalf("loader ended early: %v", l.Err())
	case <-time.After(300 * time.Millisecond):
	}
	h.sess.Destroy(nil)
	waitFor(t, done, "the loader")
}
