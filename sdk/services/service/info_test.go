// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package service

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/networking/address"
)

func testAddr(t *testing.T, raw string) *address.Address {
	t.Helper()
	a, err := address.Parse("happy://localhost/inst/" + raw)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return a
}

func TestInfoAccessorsAndValid(t *testing.T) {
	a := testAddr(t, "svc")
	i := NewInfo("slug", "Name", a, time.Second)
	testutils.Assert(t, i.Slug() == "slug" && i.Name() == "Name" && i.Addr() == a && i.LoaderTimeout() == time.Second,
		"accessors do not return constructor values")
	testutils.Assert(t, i.Valid(), "expected valid")
	testutils.Assert(t, !NewInfo("s", "", a, 0).Valid() && !NewInfo("s", "n", nil, 0).Valid(),
		"empty name or nil addr must be invalid")
}

func TestInfoStateMachine(t *testing.T) {
	i := NewInfo("s", "n", testAddr(t, "svc"), 0)
	if !testutils.Assert(t, !i.Starting() && !i.Running() && !i.Failed(), "fresh info must be idle") {
		t.FailNow()
	}
	MarkStarting(i)
	testutils.Assert(t, i.Starting() && !i.Running(), "after MarkStarting: starting=%v running=%v", i.Starting(), i.Running())
	MarkStarted(i)
	testutils.Assert(t, !i.Starting() && i.Running(), "after MarkStarted: starting=%v running=%v", i.Starting(), i.Running())
	testutils.Assert(t, !i.StartedAt().IsZero() && i.StoppedAt().IsZero(), "StartedAt should be set, StoppedAt zero")
	MarkStopped(i)
	testutils.Assert(t, !i.Starting() && !i.Running(), "after MarkStopped must be idle")
	testutils.Assert(t, !i.StoppedAt().IsZero(), "StoppedAt should be set")
}

func TestInfoStartFailureFromStarting(t *testing.T) {
	i := NewInfo("s", "n", testAddr(t, "svc"), 0)
	MarkStarting(i)
	AddError(i, errors.New("boom"))
	MarkStopped(i)
	testutils.Assert(t, !i.Starting() && !i.Running() && i.Failed(), "starting=%v running=%v failed=%v", i.Starting(), i.Running(), i.Failed())
}

func TestInfoErrsReturnsCopy(t *testing.T) {
	i := NewInfo("s", "n", testAddr(t, "svc"), 0)
	testutils.Assert(t, i.Errs() == nil, "Errs of clean info should be nil")
	AddError(i, nil)
	testutils.Assert(t, !i.Failed(), "nil error must be ignored")
	AddError(i, errors.New("one"))
	errs := i.Errs()
	if !testutils.Equal(t, 1, len(errs), "len") {
		t.FailNow()
	}
	for k := range errs {
		delete(errs, k)
	}
	errs[time.Unix(1, 0)] = errors.New("injected")
	got := i.Errs()
	testutils.Assert(t, len(got) == 1, "mutating returned map changed internal state: %v", got)
}

func TestInfoDependenciesCopied(t *testing.T) {
	i := NewInfo("s", "n", testAddr(t, "svc"), 0)
	in := []string{"a", "b"}
	SetDependencies(i, in)
	in[0] = "x"
	out := i.Dependencies()
	testutils.Equal(t, "a", out[0], "SetDependencies must copy input")
	out[1] = "y"
	testutils.Equal(t, "b", i.Dependencies()[1], "Dependencies must return a copy")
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
	testutils.Assert(t, i.Addr() == orig, "addr with different path must not replace")

	full, err := address.Parse("happy://localhost/inst/svc?x=1")
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	SetFullStartAddr(i, full)
	testutils.Assert(t, i.Addr() == full, "addr with same path should replace")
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
	testutils.Assert(t, i.Addr() == orig, "nil addr must not replace")

	// Info built with nil addr must not panic and stays untouched.
	j := NewInfo("s", "n", nil, 0)
	SetFullStartAddr(j, orig)
	testutils.Assert(t, j.Addr() == nil, "info with nil addr must stay nil")
	SetFullStartAddr(j, nil)
}
