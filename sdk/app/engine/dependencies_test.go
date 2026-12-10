// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package engine

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/services"
	"github.com/happy-sdk/happy/sdk/services/service"
	"github.com/happy-sdk/happy/sdk/session"
)

type recorder struct {
	mu  sync.Mutex
	log []string
}

func (r *recorder) add(what string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.log = append(r.log, what)
}

func (r *recorder) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	log := r.log
	r.log = nil
	return log
}

// service is one that notes when it starts and stops; stopping takes a while, as draining requests does.
func (r *recorder) service(name string, drain time.Duration, needs ...string) *services.Service {
	svc := services.New(service.Config{Name: settings.String(name)})
	svc.OnStart(func(*session.Context) error {
		r.add("start " + name)
		return nil
	})
	svc.OnStop(func(*session.Context, error) error {
		time.Sleep(drain)
		r.add("stopped " + name)
		return nil
	})
	return svc.DependsOn(needs...)
}

func testEngine(t *testing.T, svcs ...*services.Service) (*Engine, *session.Context, func(string) string) {
	t.Helper()
	sess, _, cleanup, err := session.CreateTestSession(nil, options.NewOption("app.address", "happy://test.local/dependencies"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	e := New(nil, nil, nil)
	for _, svc := range svcs {
		if err := e.RegisterService(sess, svc); err != nil {
			t.Fatal(err)
		}
	}
	return e, sess, func(slug string) string {
		for addr, c := range e.registry {
			if c.Info().Slug() == slug {
				return addr
			}
		}
		t.Fatalf("no service %s", slug)
		return ""
	}
}

func TestDependenciesStartFirstAndStopLast(t *testing.T) {
	r := new(recorder)
	e, sess, addr := testEngine(t,
		r.service("api", 100*time.Millisecond, "counts", "db"),
		r.service("counts", 50*time.Millisecond, "db"),
		r.service("db", 0),
	)
	if err := e.Start(sess); err != nil {
		t.Fatal(err)
	}
	// only the api is asked for
	e.serviceStart(sess, addr("api"))
	if got, want := r.take(), []string{"start db", "start counts", "start api"}; !slices.Equal(got, want) {
		t.Fatalf("started %v, want %v", got, want)
	}
	if err := e.Stop(sess); err != nil {
		t.Fatal(err)
	}
	if got, want := r.take(), []string{"stopped api", "stopped counts", "stopped db"}; !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}

func TestStoppingADependencyStopsItsDependentsFirst(t *testing.T) {
	r := new(recorder)
	e, sess, addr := testEngine(t, r.service("api", 50*time.Millisecond, "db"), r.service("db", 0), r.service("other", 0))
	if err := e.Start(sess); err != nil {
		t.Fatal(err)
	}
	e.serviceStart(sess, addr("api"))
	e.serviceStart(sess, addr("other"))
	r.take()
	e.serviceStopRequested(sess, addr("db"))
	if got, want := r.take(), []string{"stopped api", "stopped db"}; !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if err := e.Stop(sess); err != nil {
		t.Fatal(err)
	}
	if got := r.take(); !slices.Equal(got, []string{"stopped other"}) {
		t.Fatalf("%v", got)
	}
}

func TestDependenciesThatCannotBeMet(t *testing.T) {
	r := new(recorder)
	for want, svcs := range map[string][]*services.Service{
		"not registered":       {r.service("api", 0, "db")},
		"depend on each other": {r.service("a", 0, "b"), r.service("b", 0, "c"), r.service("c", 0, "a")},
	} {
		e, sess, _ := testEngine(t, svcs...)
		if err := e.linkDependencies(sess); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", want, err)
		}
	}
}

func TestAServiceDoesNotStartWithoutWhatItNeeds(t *testing.T) {
	r := new(recorder)
	db := services.New(service.Config{Name: "db"})
	db.OnStart(func(*session.Context) error { return errors.New("no database") })
	e, sess, addr := testEngine(t, r.service("api", 0, "db"), db)
	if err := e.Start(sess); err != nil {
		t.Fatal(err)
	}
	e.serviceStart(sess, addr("api"))
	if api := e.registry[addr("api")].Info(); api.Running() || !api.Failed() {
		t.Errorf("api: running=%v failed=%v", api.Running(), api.Failed())
	}
	if got := r.take(); len(got) != 0 {
		t.Errorf("%v", got)
	}
	if err := e.Stop(sess); err != nil {
		t.Fatal(err)
	}
}
