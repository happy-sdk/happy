// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package varflag

import (
	"errors"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestFlagSet(t *testing.T) {
	args := []string{
		"testing", "cmd1", "--flag1", "flag1-value", "--flag2", "flag2-value",
		"cmd-arg", "--flag3=on", "-v", // global flag can be any place
		"subcmd", "--flag4", "val 4 flag", "arg2", "arg3", "-x", "on", // global flag can be any place
	}

	global, err := NewFlagSet(args[0], 0)
	if err != nil {
		t.Error("did not expect error got ", err)
	}
	v, _ := Bool("verbose", false, "increase verbosity", "v")
	x, _ := Bool("x", false, "print commands")
	r, _ := Bool("random", false, "random flag")
	testutils.NoError(t, global.Add(v, x, r))
	flag1, _ := New("flag1", "", "first flag for first cmd")
	flag2, _ := New("flag2", "", "another flag for first cmd")
	flag3, _ := Bool("flag3", false, "bool flag for first command")

	cmd1, err := NewFlagSet("cmd1", 1)
	if err != nil {
		t.Error("did not expect error got ", err)
	}
	testutils.NoError(t, cmd1.Add(flag1, flag2, flag3))

	flag5, _ := New("flag5", "", "flag5 for second cmd")
	cmd2, err := NewFlagSet("cmd2", 0)
	if err != nil {
		t.Error("did not expect error got ", err)
	}
	testutils.NoError(t, cmd2.Add(flag5))

	subcmd, err := NewFlagSet("subcmd", 1)
	if err != nil {
		t.Error("did not expect error got ", err)
	}
	flag4, _ := New("flag4", "", "flag4 for sub command")
	testutils.NoError(t, subcmd.Add(flag4))
	testutils.NoError(t, cmd1.AddSet(subcmd))
	testutils.NoError(t, global.AddSet(cmd1, cmd2))

	if err := global.Parse(args); err != nil {
		t.Error("did not expect error got ", err)
	}

	if !v.Present() || !v.Value() {
		t.Error("expected verbose flag", v.Present(), v.Value())
	}
	if !x.Present() || !x.Value() {
		t.Error("expected x flag", x.Present(), x.Value())
	}

	if r.Present() || r.Value() {
		t.Error("expected no r flag", r.Present(), r.Value())
	}
	if !cmd1.Present() {
		t.Error("expected cmd1 to be present", cmd1.Present())
	}
	if !subcmd.Present() {
		t.Error("expected subcmd to be present", subcmd.Present())
	}
	if cmd2.Present() {
		t.Error("expected cmd2 not to be present", cmd2.Present())
	}

	testutils.Equal(t, "cmd1", cmd1.Name(), "unexpected cmd name")
	testutils.Equal(t, "subcmd", subcmd.Name(), "unexpected cmd name")

	if !flag1.Present() {
		t.Error("expected flag1 ", flag1.Present(), flag1.Value())
	}
	if !flag2.Present() {
		t.Error("expected flag2 ", flag2.Present(), flag2.Value())
	}
	if !flag3.Present() {
		t.Error("expected flag2 ", flag3.Present(), flag3.Value())
	}
	if !flag4.Present() {
		t.Error("expected flag4 ", flag4.Present(), flag4.Value())
	}
	if flag5.Present() {
		t.Error("expected no flag5", flag4.Present(), flag4.Value())
	}
	testutils.Equal(t, 0, len(global.Args()), "expected no global args got %v", global.Args())
	testutils.Equal(t, 1, len(cmd1.Args()), "expected cmd1 to have 1 args got %v", cmd1.Args())
	testutils.Equal(t, "cmd-arg", cmd1.Args()[0].String(), "expected cmd1 to have 1 args got %v", cmd1.Args())
	testutils.Equal(t, 0, len(cmd2.Args()), "expected no cmd2 args got %v", cmd2.Args())

	testutils.Equal(t, 2, len(subcmd.Args()), "expected subcmd to have 2 args got %v", subcmd.Args())

	active := global.GetActiveSets()
	testutils.Equal(t, 3, len(active), "active set len should be 3")
	testutils.Equal(t, "testing", active[0].Name(), "first set should be /")
	testutils.Equal(t, "cmd1", active[1].Name(), "invalid set name for 2nd set")
	testutils.Equal(t, "subcmd", active[2].Name(), "invalid set name for 3rd set")
	testutils.Equal(t, 2, subcmd.Pos(), "expected subcmd pos to be 2")
}

// TestFlagSetCommandNameCollision is a regression test for a real bug:
// a command name that collides with some OTHER command's name anywhere
// else in the tree (not just among its own siblings) must not cause
// mis-dispatch. Concretely: given a tree
//
//	root -> info                  (root-level "info")
//	root -> agentic -> info       (nested "info", same name, different branch)
//
// invoking `root agentic info` must resolve to agentic's nested "info",
// never to root's own "info", even though root's own "info" flag set will
// (unavoidably) find the literal token "info" somewhere in the argv.
func TestFlagSetCommandNameCollision(t *testing.T) {
	newTree := func() (root, rootInfo, agentic, agenticInfo *FlagSet) {
		var err error
		root, err = NewFlagSet("root", 0)
		testutils.NoError(t, err)
		rootInfo, err = NewFlagSet("info", 0)
		testutils.NoError(t, err)
		agentic, err = NewFlagSet("agentic", 0)
		testutils.NoError(t, err)
		agenticInfo, err = NewFlagSet("info", 0)
		testutils.NoError(t, err)
		testutils.NoError(t, agentic.AddSet(agenticInfo))
		testutils.NoError(t, root.AddSet(rootInfo, agentic))
		return
	}

	t.Run("nested info resolves to agentic's info, not root's", func(t *testing.T) {
		root, rootInfo, agentic, agenticInfo := newTree()
		args := []string{"root", "agentic", "info"}
		testutils.NoError(t, root.Parse(args))

		if rootInfo.Present() {
			t.Error("expected root-level info NOT to be present when invoking agentic info")
		}
		if !agentic.Present() {
			t.Error("expected agentic to be present")
		}
		if !agenticInfo.Present() {
			t.Error("expected agentic's nested info to be present")
		}

		active := root.GetActiveSets()
		testutils.Equal(t, 3, len(active), "active set len should be 3")
		testutils.Equal(t, "root", active[0].Name(), "unexpected 1st active set")
		testutils.Equal(t, "agentic", active[1].Name(), "unexpected 2nd active set")
		testutils.Equal(t, "info", active[2].Name(), "unexpected 3rd active set")
	})

	t.Run("root-level info still resolves when invoked directly", func(t *testing.T) {
		root, rootInfo, agentic, agenticInfo := newTree()
		args := []string{"root", "info"}
		testutils.NoError(t, root.Parse(args))

		if !rootInfo.Present() {
			t.Error("expected root-level info to be present")
		}
		if agentic.Present() {
			t.Error("expected agentic NOT to be present")
		}
		if agenticInfo.Present() {
			t.Error("expected agentic's nested info NOT to be present")
		}
	})
}

// TestFlagSetCommandNameCollisionWithGlobalFlags combines the command-name
// collision scenario above with global flags placed at arbitrary positions,
// since that "global flag can be any place" behavior (critical for things
// like -v/--debug verbosity flags) must keep working alongside the fix for
// the collision bug.
func TestFlagSetCommandNameCollisionWithGlobalFlags(t *testing.T) {
	root, err := NewFlagSet("root", 0)
	testutils.NoError(t, err)
	v, _ := Bool("verbose", false, "increase verbosity", "v")
	testutils.NoError(t, root.Add(v))

	rootInfo, err := NewFlagSet("info", 0)
	testutils.NoError(t, err)
	agentic, err := NewFlagSet("agentic", 0)
	testutils.NoError(t, err)
	agenticInfo, err := NewFlagSet("info", 0)
	testutils.NoError(t, err)
	testutils.NoError(t, agentic.AddSet(agenticInfo))
	testutils.NoError(t, root.AddSet(rootInfo, agentic))

	// global flag placed between the parent command and the nested
	// colliding subcommand name.
	args := []string{"root", "agentic", "-v", "info"}
	testutils.NoError(t, root.Parse(args))

	if !v.Present() || !v.Value() {
		t.Error("expected verbose flag to be present and true", v.Present(), v.Value())
	}
	if rootInfo.Present() {
		t.Error("expected root-level info NOT to be present")
	}
	if !agentic.Present() {
		t.Error("expected agentic to be present")
	}
	if !agenticInfo.Present() {
		t.Error("expected agentic's nested info to be present")
	}
}

// TestFlagSetArgValueMatchesOwnName is a regression test for a related bug:
// FlagSet.Parse used to scan the *entire* remaining argv for its own name
// and kept scanning past the first match, so if a command's own positional
// argument value happened to equal the command's own name, the position
// (and therefore the extracted argument) would be wrong.
func TestFlagSetArgValueMatchesOwnName(t *testing.T) {
	root, err := NewFlagSet("root", 0)
	testutils.NoError(t, err)
	echo, err := NewFlagSet("echo", 1)
	testutils.NoError(t, err)
	testutils.NoError(t, root.AddSet(echo))

	args := []string{"root", "echo", "echo"}
	testutils.NoError(t, root.Parse(args))

	if !echo.Present() {
		t.Error("expected echo to be present")
	}
	testutils.Equal(t, 1, echo.Pos(), "expected echo pos to be 1")
	testutils.Equal(t, 1, len(echo.Args()), "expected echo to have 1 arg")
	if len(echo.Args()) == 1 {
		testutils.Equal(t, "echo", echo.Args()[0].String(), "expected echo's arg value to be 'echo'")
	}
}

func TestFlagSetName(t *testing.T) {
	for _, tt := range testflags() {
		t.Run(tt.name, func(t *testing.T) {
			flag, err := NewFlagSet(tt.name, 0)
			if tt.valid {
				if err != nil {
					t.Errorf("valid flag set name %q did not expect error got %q", tt.name, err)
				}
				if n := flag.Name(); n != tt.name {
					t.Errorf("flag set name should be %q got %q", tt.name, n)
				}
				return
			}
			if err == nil {
				t.Errorf("invalid flag set %q expected error got <nil>", tt.name)
			}
			if flag != nil {
				t.Errorf("invalid flag set %q should be <nil> got %#v", tt.name, flag)
			}
		})
	}
}

func TestShaddowFlags(t *testing.T) {
	args := []string{
		"testing", "cmd2", "--flag", "val2",
	}

	global, err := NewFlagSet(args[0], 0)
	if err != nil {
		t.Error("did not expect error got ", err)
	}
	cmd1, err := NewFlagSet("cmd1", 1)
	if err != nil {
		t.Error("did not expect error got ", err)
	}
	cmd2, err := NewFlagSet("cmd2", 1)
	if err != nil {
		t.Error("did not expect error got ", err)
	}

	f1, _ := New("flag", "", "")
	testutils.NoError(t, cmd1.Add(f1))
	f2, _ := New("flag", "", "")
	testutils.NoError(t, cmd2.Add(f2))

	testutils.NoError(t, global.AddSet(cmd1, cmd2))
	if err := global.Parse(args); err != nil {
		t.Error("did not expect error got ", err)
	}

	if cmd1.Name() != "cmd1" {
		t.Error("expected cmd name cmd1 got ", cmd1.Name())
	}

	if cmd2.Name() != "cmd2" {
		t.Error("expected cmd name cmd2 got ", cmd2.Name())
	}

	if cmd1.Present() {
		t.Error("expected cmd1 not to be present", cmd1.Present())
	}

	if !cmd2.Present() {
		t.Error("expected cmd2 to be present", cmd2.Present())
	}

	if !f2.Present() {
		t.Error("expected cmd2 flag present: ", f2.Present(), f2.Value())
	}

	if f1.Present() {
		t.Error("did not expect cmd1 flag to be present :", f1.Present(), f1.Value())
	}

	if f1.Value() != "" {
		t.Error("f1 value should be empty got", f1.Value())
	}
	if f2.Value() != "val2" {
		t.Error("f2 value should val2 got", f2.Value())
	}
}

func newTerminatorSet(t *testing.T, argn int) (*FlagSet, *BoolFlag) {
	t.Helper()
	fs, err := NewFlagSet("/", argn)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	verbose, err := Bool("verbose", false, "verbose", "v")
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.NoError(t, fs.Add(verbose)) {
		t.FailNow()
	}
	return fs, verbose
}

func argStrings(fs *FlagSet) string {
	out := []string{}
	for _, a := range fs.Args() {
		out = append(out, a.String())
	}
	return strings.Join(out, "|")
}

func TestFlagSetTerminator(t *testing.T) {
	t.Run("dash value after terminator is positional", func(t *testing.T) {
		fs, _ := newTerminatorSet(t, -1)
		testutils.NoError(t, fs.Parse([]string{"--", "-x", "file"}))
		testutils.Equal(t, "-x|file", argStrings(fs))
	})
	t.Run("flag after terminator is not parsed", func(t *testing.T) {
		fs, verbose := newTerminatorSet(t, -1)
		testutils.NoError(t, fs.Parse([]string{"--", "--verbose"}))
		testutils.Assert(t, !verbose.Present(), "verbose must not be present")
		testutils.Equal(t, "--verbose", argStrings(fs))
	})
	t.Run("flags before terminator still work", func(t *testing.T) {
		fs, verbose := newTerminatorSet(t, -1)
		testutils.NoError(t, fs.Parse([]string{"-v", "a", "--", "-v", "b"}))
		testutils.Assert(t, verbose.Present(), "verbose must be present")
		testutils.Equal(t, "a|-v|b", argStrings(fs))
	})
	t.Run("second terminator is positional", func(t *testing.T) {
		fs, _ := newTerminatorSet(t, -1)
		testutils.NoError(t, fs.Parse([]string{"--", "--", "a"}))
		testutils.Equal(t, "--|a", argStrings(fs))
	})
	t.Run("terminator alone", func(t *testing.T) {
		fs, _ := newTerminatorSet(t, -1)
		testutils.NoError(t, fs.Parse([]string{"--"}))
		testutils.Equal(t, 0, len(fs.Args()))
	})
	t.Run("set without arguments rejects positional after terminator", func(t *testing.T) {
		fs, _ := newTerminatorSet(t, 0)
		err := fs.Parse([]string{"--", "-x"})
		testutils.Assert(t, errors.Is(err, ErrInvalidArguments), "expected ErrInvalidArguments, got %v", err)
	})
	t.Run("subcommand name after terminator is positional", func(t *testing.T) {
		fs, _ := newTerminatorSet(t, -1)
		sub, err := NewFlagSet("sub", 0)
		testutils.NoError(t, err)
		testutils.NoError(t, fs.AddSet(sub))
		testutils.NoError(t, fs.Parse([]string{"--", "sub"}))
		testutils.Assert(t, !sub.Present(), "sub must not be present")
		testutils.Equal(t, "sub", argStrings(fs))
	})
	t.Run("single flag parse stops at terminator", func(t *testing.T) {
		b, err := Bool("verbose", false, "verbose")
		testutils.NoError(t, err)
		ok, err := b.Parse([]string{"--", "--verbose"})
		testutils.NoError(t, err)
		testutils.Assert(t, !ok && !b.Present(), "flag must not be parsed after --")
	})
}
