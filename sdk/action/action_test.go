// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package action

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/vars/varflag"
)

func newFlags(t *testing.T, argv ...string) varflag.Flags {
	t.Helper()
	fs, err := varflag.NewFlagSet("app", 10)
	if err != nil {
		t.Fatal(err)
	}
	verbose, err := varflag.Bool("verbose", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.Add(verbose); err != nil {
		t.Fatal(err)
	}
	if err := fs.Parse(append([]string{"app"}, argv...)); err != nil {
		t.Fatal(err)
	}
	return fs
}

func TestNewArgs(t *testing.T) {
	a := NewArgs(newFlags(t, "--verbose", "one", "two"))
	if a.Argn() != 2 || len(a.Args()) != 2 {
		t.Fatalf("Argn=%d len=%d, want 2", a.Argn(), len(a.Args()))
	}
	if a.Arg(0).String() != "one" || a.Arg(1).String() != "two" {
		t.Errorf("args = %v", a.Args())
	}
	if !a.Flag("verbose").Present() {
		t.Error("verbose flag should be present")
	}
}

func TestArgOutOfRange(t *testing.T) {
	a := NewArgs(newFlags(t, "one"))
	if v := a.Arg(1); !v.Empty() {
		t.Errorf("Arg(1) = %q, want empty", v.String())
	}
	if v := a.Arg(100); !v.Empty() {
		t.Errorf("Arg(100) = %q, want empty", v.String())
	}
	empty := NewArgs(newFlags(t))
	if !empty.Arg(0).Empty() || empty.Argn() != 0 {
		t.Error("no args: Arg(0) should be empty")
	}
}

func TestArgDefault(t *testing.T) {
	a := NewArgs(newFlags(t, "one"))
	v, err := a.ArgDefault(0, "fallback")
	if err != nil || v.String() != "one" {
		t.Errorf("ArgDefault(0) = %q, %v; want one", v.String(), err)
	}
	v, err = a.ArgDefault(1, "fallback")
	if err != nil || v.String() != "fallback" {
		t.Errorf("ArgDefault(1) = %q, %v; want fallback", v.String(), err)
	}
	v, err = a.ArgDefault(2, 42)
	if err != nil || v.String() != "42" {
		t.Errorf("ArgDefault(2, 42) = %q, %v", v.String(), err)
	}
}

func TestArgVarDefault(t *testing.T) {
	a := NewArgs(newFlags(t, "one")).(*args)
	v, err := a.ArgVarDefault(0, "k", "d")
	if err != nil || v.String() != "one" || v.Name() != "k" {
		t.Errorf("got %v, %v", v, err)
	}
	v, err = a.ArgVarDefault(3, "k", "d")
	if err != nil || v.String() != "d" {
		t.Errorf("got %v, %v", v, err)
	}
}

func TestUnknownFlagIsUsable(t *testing.T) {
	a := NewArgs(newFlags(t))
	f := a.Flag("nope")
	if f == nil {
		t.Fatal("Flag returned nil")
	}
	if f.Present() {
		t.Error("unknown flag must not be present")
	}
	if f.Var().Bool() {
		t.Error("unknown flag must be false")
	}
}

func TestEnsureArgs(t *testing.T) {
	old := NewArgs(newFlags(t, "--verbose", "one"))
	n, err := EnsureArgs(old, "one", "two", "two2")
	if err != nil {
		t.Fatal(err)
	}
	if n.Argn() != 3 {
		t.Fatalf("Argn = %d, want 3 (existing duplicate skipped)", n.Argn())
	}
	for i, want := range []string{"one", "two", "two2"} {
		if got := n.Arg(uint(i)).String(); got != want {
			t.Errorf("Arg(%d) = %q, want %q", i, got, want)
		}
	}
	if !n.Flag("verbose").Present() {
		t.Error("flags must be preserved")
	}
	if old.Argn() != 1 {
		t.Error("original args must not be modified")
	}
}

type argsAlias = Args

type foreignArgs struct{ argsAlias }

func TestEnsureArgsForeignImpl(t *testing.T) {
	if _, err := EnsureArgs(foreignArgs{}, "a"); err == nil {
		t.Error("expected error for non-native Args implementation")
	}
}
