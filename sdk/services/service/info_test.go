// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package service

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/networking/address"
)

func testAddr(t *testing.T, raw string) *address.Address {
	t.Helper()
	a, err := address.Parse("happy://localhost/inst/" + raw)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestInfoAccessorsAndValid(t *testing.T) {
	a := testAddr(t, "svc")
	i := NewInfo("slug", "Name", a, time.Second)
	if i.Slug() != "slug" || i.Name() != "Name" || i.Addr() != a || i.LoaderTimeout() != time.Second {
		t.Error("accessors do not return constructor values")
	}
	if !i.Valid() {
		t.Error("expected valid")
	}
	if NewInfo("s", "", a, 0).Valid() || NewInfo("s", "n", nil, 0).Valid() {
		t.Error("empty name or nil addr must be invalid")
	}
}

func TestInfoStateMachine(t *testing.T) {
	i := NewInfo("s", "n", testAddr(t, "svc"), 0)
	if i.Starting() || i.Running() || i.Failed() {
		t.Fatal("fresh info must be idle")
	}
	MarkStarting(i)
	if !i.Starting() || i.Running() {
		t.Errorf("after MarkStarting: starting=%v running=%v", i.Starting(), i.Running())
	}
	MarkStarted(i)
	if i.Starting() || !i.Running() {
		t.Errorf("after MarkStarted: starting=%v running=%v", i.Starting(), i.Running())
	}
	if i.StartedAt().IsZero() || !i.StoppedAt().IsZero() {
		t.Error("StartedAt should be set, StoppedAt zero")
	}
	MarkStopped(i)
	if i.Starting() || i.Running() {
		t.Error("after MarkStopped must be idle")
	}
	if i.StoppedAt().IsZero() {
		t.Error("StoppedAt should be set")
	}
}

func TestInfoStartFailureFromStarting(t *testing.T) {
	i := NewInfo("s", "n", testAddr(t, "svc"), 0)
	MarkStarting(i)
	AddError(i, errors.New("boom"))
	MarkStopped(i)
	if i.Starting() || i.Running() || !i.Failed() {
		t.Errorf("starting=%v running=%v failed=%v", i.Starting(), i.Running(), i.Failed())
	}
}

func TestInfoErrsReturnsCopy(t *testing.T) {
	i := NewInfo("s", "n", testAddr(t, "svc"), 0)
	if i.Errs() != nil {
		t.Error("Errs of clean info should be nil")
	}
	AddError(i, nil)
	if i.Failed() {
		t.Error("nil error must be ignored")
	}
	AddError(i, errors.New("one"))
	errs := i.Errs()
	if len(errs) != 1 {
		t.Fatalf("len = %d", len(errs))
	}
	for k := range errs {
		delete(errs, k)
	}
	errs[time.Unix(1, 0)] = errors.New("injected")
	if got := i.Errs(); len(got) != 1 {
		t.Errorf("mutating returned map changed internal state: %v", got)
	}
}

func TestInfoDependenciesCopied(t *testing.T) {
	i := NewInfo("s", "n", testAddr(t, "svc"), 0)
	in := []string{"a", "b"}
	SetDependencies(i, in)
	in[0] = "x"
	out := i.Dependencies()
	if out[0] != "a" {
		t.Error("SetDependencies must copy input")
	}
	out[1] = "y"
	if i.Dependencies()[1] != "b" {
		t.Error("Dependencies must return a copy")
	}
}

func TestNilInfoHelpersAreNoops(t *testing.T) {
	SetDependencies(nil, nil)
	AddError(nil, errors.New("x"))
	MarkStarting(nil)
	MarkStarted(nil)
	MarkStopped(nil)
	SetFullStartAddr(nil, nil)
}

func TestSetFullStartAddr(t *testing.T) {
	orig := testAddr(t, "svc")
	i := NewInfo("s", "n", orig, 0)

	other := testAddr(t, "other")
	SetFullStartAddr(i, other)
	if i.Addr() != orig {
		t.Error("addr with different path must not replace")
	}

	full, err := address.Parse("happy://localhost/inst/svc?x=1")
	if err != nil {
		t.Fatal(err)
	}
	SetFullStartAddr(i, full)
	if i.Addr() != full {
		t.Error("addr with same path should replace")
	}
}

func TestInfoConcurrentAccess(t *testing.T) {
	i := NewInfo("s", "n", testAddr(t, "svc"), 0)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for n := 0; n < 200; n++ {
				MarkStarting(i)
				MarkStarted(i)
				AddError(i, errors.New("e"))
				MarkStopped(i)
				SetDependencies(i, []string{"a"})
			}
		}()
		go func() {
			defer wg.Done()
			for n := 0; n < 200; n++ {
				_ = i.Running()
				_ = i.Starting()
				_ = i.Failed()
				_ = i.Errs()
				_ = i.StartedAt()
				_ = i.StoppedAt()
				_ = i.Dependencies()
				_ = i.Valid()
			}
		}()
	}
	wg.Wait()
}

func TestSetFullStartAddrNilAddr(t *testing.T) {
	orig := testAddr(t, "svc")
	i := NewInfo("s", "n", orig, 0)
	SetFullStartAddr(i, nil)
	if i.Addr() != orig {
		t.Error("nil addr must not replace")
	}

	// Info built with nil addr must not panic and stays untouched.
	j := NewInfo("s", "n", nil, 0)
	SetFullStartAddr(j, orig)
	if j.Addr() != nil {
		t.Error("info with nil addr must stay nil")
	}
	SetFullStartAddr(j, nil)
}
