// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package action

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
)

func newFlags(t *testing.T, argv ...string) varflag.Flags {
	t.Helper()
	fs, err := varflag.NewFlagSet("app", 10)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	verbose, err := varflag.Bool("verbose", false, "")
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.NoError(t, fs.Add(verbose)) {
		t.FailNow()
	}
	if !testutils.NoError(t, fs.Parse(append([]string{"app"}, argv...))) {
		t.FailNow()
	}
	return fs
}

func TestNewArgs(t *testing.T) {
	a := NewArgs(newFlags(t, "--verbose", "one", "two"))
	if !testutils.Assert(t, a.Argn() == 2 && len(a.Args()) == 2, "Argn=%d len=%d, want 2", a.Argn(), len(a.Args())) {
		t.FailNow()
	}
	testutils.Assert(t, a.Arg(0).String() == "one" && a.Arg(1).String() == "two", "args = %v", a.Args())
	testutils.Assert(t, a.Flag("verbose").Present(), "verbose flag should be present")
}

func TestArgOutOfRange(t *testing.T) {
	a := NewArgs(newFlags(t, "one"))
	v := a.Arg(1)
	testutils.Assert(t, v.Empty(), "Arg(1) = %q, want empty", v.String())
	v = a.Arg(100)
	testutils.Assert(t, v.Empty(), "Arg(100) = %q, want empty", v.String())
	empty := NewArgs(newFlags(t))
	testutils.Assert(t, empty.Arg(0).Empty() && empty.Argn() == 0, "no args: Arg(0) should be empty")
}

func TestArgDefault(t *testing.T) {
	a := NewArgs(newFlags(t, "one"))
	v, err := a.ArgDefault(0, "fallback")
	testutils.Assert(t, err == nil && v.String() == "one", "ArgDefault(0) = %q, %v; want one", v.String(), err)
	v, err = a.ArgDefault(1, "fallback")
	testutils.Assert(t, err == nil && v.String() == "fallback", "ArgDefault(1) = %q, %v; want fallback", v.String(), err)
	v, err = a.ArgDefault(2, 42)
	testutils.Assert(t, err == nil && v.String() == "42", "ArgDefault(2, 42) = %q, %v", v.String(), err)
}

func TestArgVarDefault(t *testing.T) {
	a := NewArgs(newFlags(t, "one")).(*args)
	v, err := a.ArgVarDefault(0, "k", "d")
	testutils.Assert(t, err == nil && v.String() == "one" && v.Name() == "k", "got %v, %v", v, err)
	v, err = a.ArgVarDefault(3, "k", "d")
	testutils.Assert(t, err == nil && v.String() == "d", "got %v, %v", v, err)
}

func TestUnknownFlagIsUsable(t *testing.T) {
	a := NewArgs(newFlags(t))
	f := a.Flag("nope")
	if !testutils.NotNil(t, f, "Flag returned nil") {
		t.FailNow()
	}
	testutils.Assert(t, !f.Present(), "unknown flag must not be present")
	testutils.Assert(t, !f.Var().Bool(), "unknown flag must be false")
}

func TestEnsureArgs(t *testing.T) {
	old := NewArgs(newFlags(t, "--verbose", "one"))
	n, err := EnsureArgs(old, "one", "two", "two2")
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.Equal(t, 3, n.Argn(), "Argn, want 3 (existing duplicate skipped)") {
		t.FailNow()
	}
	for i, want := range []string{"one", "two", "two2"} {
		testutils.Equal(t, want, n.Arg(uint(i)).String(), "Arg(%d)", i)
	}
	testutils.Assert(t, n.Flag("verbose").Present(), "flags must be preserved")
	testutils.Equal(t, 1, old.Argn(), "original args must not be modified")
}

type argsAlias = Args

type foreignArgs struct{ argsAlias }

func TestEnsureArgsForeignImpl(t *testing.T) {
	_, err := EnsureArgs(foreignArgs{}, "a")
	testutils.Error(t, err, "expected error for non-native Args implementation")
}
