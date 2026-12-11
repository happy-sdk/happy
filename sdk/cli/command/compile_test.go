// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package command

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/session"
)

func noop(*session.Context, action.Args) error { return nil }

func withArgs(t *testing.T, args ...string) {
	t.Helper()
	old := os.Args
	t.Cleanup(func() { os.Args = old })
	os.Args = args
}

func testSession(t *testing.T) *session.Context {
	t.Helper()
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)
	return sess
}

func TestVerify(t *testing.T) {
	t.Run("no Do and no subcommands", func(t *testing.T) {
		err := New("empty", Config{}).verify()
		if !testutils.Assert(t, err != nil && errors.Is(err, Error) && strings.Contains(err.Error(), "must have Do action"), "got %v", err) {
			t.FailNow()
		}
	})
	t.Run("Do only", func(t *testing.T) {
		if !testutils.NoError(t, New("ok", Config{}).Do(noop).verify()) {
			t.FailNow()
		}
	})
	t.Run("wrapper with subcommands and no Do", func(t *testing.T) {
		root := New("root", Config{})
		root.WithSubCommands(New("sub", Config{}).Do(noop))
		if !testutils.NoError(t, root.verify()) {
			t.FailNow()
		}
		testutils.Assert(t, root.isWrapperCommand, "root should be marked wrapper")
	})
	t.Run("invalid subcommand without Do is reported", func(t *testing.T) {
		root := New("root", Config{})
		root.WithSubCommands(New("sub", Config{}))
		if !testutils.Error(t, root.verify(), "expected error for subcommand without Do") {
			t.FailNow()
		}
	})
	t.Run("parents and usage", func(t *testing.T) {
		root := New("root", Config{})
		sub := New("sub", Config{Usage: "<thing>"}).AddUsage("--extra").Do(noop)
		root.WithSubCommands(sub)
		if !testutils.NoError(t, root.verify()) {
			t.FailNow()
		}
		testutils.Equal(t, "root", strings.Join(sub.parents, " "), "parents")
		u := strings.Join(sub.usage, "|")
		for _, want := range []string{"root sub", "root sub <thing>", "root sub --extra"} {
			testutils.Assert(t, strings.Contains(u, want), "usage %q missing %q", u, want)
		}
	})
	t.Run("hide_default_usage", func(t *testing.T) {
		c := New("c", Config{Usage: "<x>", HideDefaultUsage: true}).Do(noop)
		if !testutils.NoError(t, c.verify()) {
			t.FailNow()
		}
		testutils.Assert(t, len(c.usage) == 1 && c.usage[0] == "c <x>", "usage = %v", c.usage)
	})
}

func TestDuplicateRegistration(t *testing.T) {
	t.Run("Do twice", func(t *testing.T) {
		c := New("c", Config{}).Do(noop).Do(noop)
		if !testutils.Assert(t, c.Err() != nil && strings.Contains(c.Err().Error(), "override Do"), "got %v", c.Err()) {
			t.FailNow()
		}
	})
	t.Run("other actions twice", func(t *testing.T) {
		nilErr := func(*session.Context) error { return nil }
		prev := func(*session.Context, error) error { return nil }
		for name, c := range map[string]*Command{
			"Before":       New("c", Config{}).Before(noop).Before(noop),
			"Disable":      New("c", Config{}).Disable(nilErr).Disable(nilErr),
			"AfterSuccess": New("c", Config{}).AfterSuccess(nilErr).AfterSuccess(nilErr),
			"AfterFailure": New("c", Config{}).AfterFailure(prev).AfterFailure(prev),
			"AfterAlways":  New("c", Config{}).AfterAlways(prev).AfterAlways(prev),
		} {
			testutils.Assert(t, c.Err() != nil && strings.Contains(c.Err().Error(), "override "), "%s: got %v", name, c.Err())
		}
	})
	t.Run("duplicate subcommand", func(t *testing.T) {
		root := New("root", Config{}).WithSubCommands(New("sub", Config{}), New("sub", Config{}))
		if !testutils.Assert(t, errors.Is(root.Err(), Error) && strings.Contains(root.Err().Error(), "sub"), "got %v", root.Err()) {
			t.FailNow()
		}
	})
	t.Run("duplicate flag", func(t *testing.T) {
		c := New("c", Config{}).WithFlags(varflag.BoolFunc("dup", false, ""), varflag.BoolFunc("dup", false, ""))
		if !testutils.Assert(t, errors.Is(c.Err(), ErrFlags), "got %v", c.Err()) {
			t.FailNow()
		}
	})
	t.Run("invalid subcommand propagates", func(t *testing.T) {
		root := New("root", Config{})
		root.WithSubCommands(New("Bad_Name", Config{}))
		if !testutils.Error(t, root.Err(), "expected error") {
			t.FailNow()
		}
		if _, _, err := Compile(root); !testutils.Error(t, err, "Compile must fail") {
			t.FailNow()
		}
	})
	t.Run("nil subcommand ignored", func(t *testing.T) {
		root := New("root", Config{}).Do(noop)
		root.WithSubCommands(nil)
		if !testutils.NoError(t, root.Err()) {
			t.FailNow()
		}
	})
}

func TestCompileSubcommandResolution(t *testing.T) {
	build := func() *Command {
		root := New("app", Config{}).Do(noop)
		a := New("alpha", Config{}).Do(noop)
		a.WithSubCommands(New("deep", Config{}).Do(noop))
		root.WithSubCommands(a, New("beta", Config{}).Do(noop))
		return root
	}
	for _, tc := range []struct {
		args   []string
		want   string
		root   bool
		parent string
	}{
		{[]string{"app"}, "app", true, ""},
		{[]string{"app", "beta"}, "beta", false, "app"},
		{[]string{"app", "alpha"}, "alpha", false, "app"},
		{[]string{"app", "alpha", "deep"}, "deep", false, "alpha"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			withArgs(t, tc.args...)
			cmd, _, err := Compile(build())
			if !testutils.NoError(t, err) {
				t.FailNow()
			}
			testutils.Assert(t, cmd.Name() == tc.want && cmd.IsRoot() == tc.root, "name=%q root=%v", cmd.Name(), cmd.IsRoot())
			if tc.parent == "" {
				testutils.Assert(t, cmd.Parent() == nil, "root has parent")
			} else {
				testutils.Assert(t, cmd.Parent() != nil && cmd.Parent().Name() == tc.parent, "parent = %v, want %s", cmd.Parent(), tc.parent)
			}
		})
	}

	t.Run("lists subcommands of active", func(t *testing.T) {
		withArgs(t, "app")
		cmd, _, err := Compile(build())
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		names := map[string]bool{}
		for _, s := range cmd.SubCommands() {
			names[s.Name] = true
		}
		testutils.Assert(t, len(names) == 2 && names["alpha"] && names["beta"], "subcommands = %v", names)
	})

	t.Run("unknown subcommand when args not accepted", func(t *testing.T) {
		withArgs(t, "app", "nosuch")
		_, _, err := Compile(build())
		if !testutils.Error(t, err, "expected error") {
			t.FailNow()
		}
	})

	t.Run("verify failure surfaces from Compile", func(t *testing.T) {
		withArgs(t, "app")
		if _, _, err := Compile(New("app", Config{})); !testutils.Error(t, err, "expected error") {
			t.FailNow()
		}
	})
}

func flagNames(fl []varflag.Flag) map[string]bool {
	m := map[string]bool{}
	for _, f := range fl {
		m[f.Name()] = true
	}
	return m
}

func TestCompileFlagMerging(t *testing.T) {
	build := func() *Command {
		root := New("app", Config{}).Do(noop).WithFlags(varflag.BoolFunc("global", false, ""))
		mid := New("mid", Config{}).WithFlags(varflag.BoolFunc("shared", false, ""))
		leaf := New("leaf", Config{}).Do(noop).WithFlags(varflag.BoolFunc("own", false, ""))
		mid.WithSubCommands(leaf)
		root.WithSubCommands(mid)
		return root
	}

	t.Run("leaf sees global, shared and own", func(t *testing.T) {
		withArgs(t, "app", "mid", "leaf", "--global", "--shared", "--own")
		cmd, _, err := Compile(build())
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		testutils.Assert(t, flagNames(cmd.GlobalFlags())["global"], "global flags = %v", flagNames(cmd.GlobalFlags()))
		testutils.Assert(t, flagNames(cmd.SharedFlags())["shared"], "shared flags = %v", flagNames(cmd.SharedFlags()))
		testutils.Assert(t, flagNames(cmd.Flags())["own"], "own flags = %v", flagNames(cmd.Flags()))
		for _, n := range []string{"global", "shared", "own"} {
			testutils.Assert(t, cmd.Flag(n).Present(), "flag %s should be present", n)
		}
	})

	t.Run("unknown flag gives usable absent flag", func(t *testing.T) {
		withArgs(t, "app", "mid", "leaf")
		cmd, _, err := Compile(build())
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		f := cmd.Flag("missing")
		testutils.Assert(t, f != nil && !f.Present(), "got %v", f)
	})

	t.Run("root has global flags only", func(t *testing.T) {
		withArgs(t, "app", "--global")
		cmd, _, err := Compile(build())
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		testutils.Assert(t, cmd.IsRoot() && flagNames(cmd.GlobalFlags())["global"] && len(cmd.SharedFlags()) == 0,
			"root=%v global=%v shared=%v", cmd.IsRoot(), cmd.GlobalFlags(), cmd.SharedFlags())
	})

	t.Run("direct child of root has no shared flags", func(t *testing.T) {
		withArgs(t, "app", "mid")
		root := New("app", Config{}).Do(noop)
		root.WithSubCommands(New("mid", Config{}).Do(noop).WithFlags(varflag.BoolFunc("x", false, "")))
		cmd, _, err := Compile(root)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		testutils.Assert(t, len(cmd.SharedFlags()) == 0, "shared = %v", cmd.SharedFlags())
	})
}

func TestCompileSubcommandInfo(t *testing.T) {
	withArgs(t, "app")
	root := New("app", Config{}).Do(noop)
	root.WithSubCommands(
		New("on", Config{Description: "does on", Category: "cat"}).Do(noop),
		New("off", Config{Disabled: settings.Bool(true)}).Do(noop),
	)
	cmd, _, err := Compile(root)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	got := map[string]*SubCmdInfo{}
	for _, s := range cmd.SubCommands() {
		got[s.Name] = s
	}
	testutils.Assert(t, got["on"].Description == "does on" && got["on"].Category == "cat" && !got["on"].Disabled, "on = %+v", got["on"])
	testutils.Assert(t, got["off"].Disabled, "off = %+v", got["off"])
}

func TestDisabledAndDisableAction(t *testing.T) {
	sess := testSession(t)
	reason := errors.New("not available")

	t.Run("Disabled config", func(t *testing.T) {
		withArgs(t, "app", "sub")
		root := New("app", Config{}).Do(noop)
		root.WithSubCommands(New("sub", Config{Disabled: true}).Do(noop))
		cmd, _, err := Compile(root)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		testutils.Assert(t, cmd.Disabled() && cmd.CheckDisabled(sess), "expected disabled")
		err = cmd.ExecBefore(sess)
		testutils.Assert(t, err != nil && strings.Contains(err.Error(), "sub disabled") && !errors.Is(err, ErrCommandNotAllowed), "err = %v", err)
	})

	t.Run("Disable action error disables with reason", func(t *testing.T) {
		withArgs(t, "app", "sub")
		root := New("app", Config{}).Do(noop)
		root.WithSubCommands(New("sub", Config{}).Do(noop).Disable(func(*session.Context) error { return reason }))
		cmd, _, err := Compile(root)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		testutils.Assert(t, !cmd.Disabled(), "not disabled before check")
		err = cmd.ExecBefore(sess)
		testutils.Assert(t, errors.Is(err, reason) && strings.Contains(err.Error(), "disabled"), "err = %v", err)
		testutils.Assert(t, cmd.Disabled(), "must be disabled after action failed")
	})

	t.Run("fail_disabled gives ErrCommandNotAllowed", func(t *testing.T) {
		withArgs(t, "app", "sub")
		root := New("app", Config{}).Do(noop)
		root.WithSubCommands(New("sub", Config{FailDisabled: true}).Do(noop).Disable(func(*session.Context) error { return reason }))
		cmd, _, err := Compile(root)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		err = cmd.ExecBefore(sess)
		testutils.Assert(t, errors.Is(err, ErrCommandNotAllowed) && errors.Is(err, reason), "err = %v", err)
	})

	t.Run("Disable action success keeps enabled", func(t *testing.T) {
		withArgs(t, "app", "sub")
		root := New("app", Config{}).Do(noop)
		root.WithSubCommands(New("sub", Config{}).Do(noop).Disable(func(*session.Context) error { return nil }))
		cmd, _, err := Compile(root)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		if !testutils.NoError(t, cmd.ExecBefore(sess)) {
			t.FailNow()
		}
		testutils.Assert(t, !cmd.Disabled(), "must stay enabled")
	})

	t.Run("disabled parent disables children", func(t *testing.T) {
		withArgs(t, "app", "mid", "leaf")
		root := New("app", Config{}).Do(noop)
		mid := New("mid", Config{FailDisabled: true, SharedBeforeAction: true}).Disable(func(*session.Context) error { return reason })
		mid.WithSubCommands(New("leaf", Config{}).Do(noop))
		root.WithSubCommands(mid)
		cmd, _, err := Compile(root)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		err = cmd.ExecBefore(sess)
		testutils.ErrorIs(t, err, ErrCommandNotAllowed, "child of disabled FailDisabled parent must fail with ErrCommandNotAllowed")
		testutils.Assert(t, cmd.Disabled(), "child must be marked disabled")
	})

	t.Run("disabled subcommand listed as disabled", func(t *testing.T) {
		withArgs(t, "app")
		root := New("app", Config{}).Do(noop)
		root.WithSubCommands(
			New("a", Config{}).Do(noop).Disable(func(*session.Context) error { return reason }),
			New("b", Config{}).Do(noop),
		)
		cmd, _, err := Compile(root)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		testutils.Assert(t, !cmd.CheckDisabled(sess), "root must not be disabled")
		for _, s := range cmd.SubCommands() {
			testutils.Equal(t, s.Name == "a", s.Disabled, "%s disabled", s.Name)
		}
	})
}

func TestDisabledErrorMatrix(t *testing.T) {
	reason := errors.New("why")
	for _, tc := range []struct {
		fail    bool
		err     error
		want    string
		allowed bool
	}{
		{false, nil, "x disabled", false},
		{false, reason, "x disabled: why", false},
		{true, nil, "x", true},
		{true, reason, "x: why", true},
	} {
		c := &Cmd{name: "x", cnf: New("x", Config{FailDisabled: settings.Bool(tc.fail)}).cnf, err: tc.err}
		err := c.disabledError()
		testutils.Assert(t, strings.Contains(err.Error(), tc.want), "%+v: %q", tc, err)
		testutils.Equal(t, tc.allowed, errors.Is(err, ErrCommandNotAllowed), "%+v: ErrCommandNotAllowed", tc)
		testutils.Assert(t, errors.Is(err, Error) || tc.allowed, "%+v: should wrap Error", tc)
		testutils.Assert(t, tc.err == nil || errors.Is(err, tc.err), "%+v: reason not wrapped", tc)
	}
}

func TestSharedBeforeAction(t *testing.T) {
	sess := testSession(t)

	type calls struct{ order []string }
	build := func(c *calls, shared bool, skip bool, parentErr error) *Command {
		root := New("app", Config{}).Do(noop)
		mid := New("mid", Config{SharedBeforeAction: settings.Bool(shared)}).
			Before(func(*session.Context, action.Args) error {
				c.order = append(c.order, "mid")
				return parentErr
			})
		leaf := New("leaf", Config{SkipSharedBefore: settings.Bool(skip)}).Do(noop).
			Before(func(*session.Context, action.Args) error {
				c.order = append(c.order, "leaf")
				return nil
			})
		mid.WithSubCommands(leaf)
		root.WithSubCommands(mid)
		return root
	}
	compile := func(t *testing.T, root *Command) *Cmd {
		withArgs(t, "app", "mid", "leaf")
		cmd, _, err := Compile(root)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		return cmd
	}

	t.Run("shared runs parent before child", func(t *testing.T) {
		c := &calls{}
		cmd := compile(t, build(c, true, false, nil))
		testutils.Assert(t, cmd.HasBefore(), "HasBefore")
		if !testutils.NoError(t, cmd.ExecBefore(sess)) {
			t.FailNow()
		}
		testutils.Equal(t, "mid,leaf", strings.Join(c.order, ","), "order")
	})
	t.Run("not shared does not run parent before", func(t *testing.T) {
		c := &calls{}
		cmd := compile(t, build(c, false, false, nil))
		if !testutils.NoError(t, cmd.ExecBefore(sess)) {
			t.FailNow()
		}
		testutils.Equal(t, "leaf", strings.Join(c.order, ","), "order")
	})
	t.Run("skip_shared_before", func(t *testing.T) {
		c := &calls{}
		cmd := compile(t, build(c, true, true, nil))
		testutils.Assert(t, cmd.SkipSharedBeforeAction(), "SkipSharedBeforeAction")
		if !testutils.NoError(t, cmd.ExecBefore(sess)) {
			t.FailNow()
		}
		testutils.Equal(t, "leaf", strings.Join(c.order, ","), "order")
	})
	t.Run("parent failure aborts child", func(t *testing.T) {
		c := &calls{}
		boom := errors.New("boom")
		cmd := compile(t, build(c, true, false, boom))
		if err := cmd.ExecBefore(sess); !testutils.ErrorIs(t, err, boom) {
			t.FailNow()
		}
		testutils.Equal(t, "mid", strings.Join(c.order, ","), "order; child must not run")
	})
	t.Run("before runs once", func(t *testing.T) {
		c := &calls{}
		cmd := compile(t, build(c, true, false, nil))
		for i := 0; i < 2; i++ {
			if !testutils.NoError(t, cmd.ExecBefore(sess)) {
				t.FailNow()
			}
		}
		testutils.Equal(t, "mid,leaf", strings.Join(c.order, ","), "order")
		testutils.Assert(t, !cmd.HasBefore(), "before should be released after success")
	})
}

func TestExecActions(t *testing.T) {
	sess := testSession(t)
	boom := errors.New("boom")

	t.Run("Do success and failure", func(t *testing.T) {
		withArgs(t, "app")
		var ran bool
		cmd, _, err := Compile(New("app", Config{}).Do(func(*session.Context, action.Args) error { ran = true; return nil }))
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		src, err := cmd.ExecDo(sess)
		testutils.Assert(t, err == nil && src == "" && ran, "src=%q err=%v ran=%v", src, err, ran)

		cmd, _, err = Compile(New("app", Config{}).Do(func(*session.Context, action.Args) error { return boom }))
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		src, err = cmd.ExecDo(sess)
		testutils.Assert(t, errors.Is(err, boom) && strings.Contains(src, "compile_test.go"), "src=%q err=%v", src, err)
	})

	t.Run("after actions", func(t *testing.T) {
		withArgs(t, "app")
		var log []string
		root := New("app", Config{}).Do(noop).
			AfterSuccess(func(*session.Context) error { log = append(log, "success"); return nil }).
			AfterFailure(func(_ *session.Context, e error) error { log = append(log, "failure:"+e.Error()); return nil }).
			AfterAlways(func(_ *session.Context, e error) error { log = append(log, "always"); return boom })
		cmd, _, err := Compile(root)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		if !testutils.NoError(t, cmd.ExecAfterSuccess(sess)) {
			t.FailNow()
		}
		if !testutils.NoError(t, cmd.ExecAfterFailure(sess, boom)) {
			t.FailNow()
		}
		if err := cmd.ExecAfterAlways(sess, nil); !testutils.ErrorIs(t, err, boom) {
			t.FailNow()
		}
		testutils.Equal(t, "success,failure:boom,always", strings.Join(log, ","), "log")
	})

	t.Run("no actions are noops", func(t *testing.T) {
		withArgs(t, "app")
		cmd, _, err := Compile(New("app", Config{}).Do(noop))
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		testutils.Assert(t, cmd.ExecAfterSuccess(sess) == nil && cmd.ExecAfterFailure(sess, boom) == nil && cmd.ExecAfterAlways(sess, nil) == nil, "expected nil")
		testutils.NoError(t, cmd.ExecBefore(sess))
	})
}

func TestArgCountValidation(t *testing.T) {
	sess := testSession(t)
	run := func(t *testing.T, cfg Config, argv ...string) error {
		withArgs(t, append([]string{"app"}, argv...)...)
		cmd, _, err := Compile(New("app", cfg).Do(noop))
		if err != nil {
			return err
		}
		_, err = cmd.ExecDo(sess)
		return err
	}

	testutils.NoError(t, run(t, Config{}), "no args")
	testutils.Error(t, run(t, Config{}, "x"), "unexpected args")
	err := run(t, Config{MinArgs: 2, MaxArgs: 3}, "x")
	testutils.Assert(t, err != nil && strings.Contains(err.Error(), "requires min 2"), "too few: %v", err)
	testutils.NoError(t, run(t, Config{MinArgs: 1, MaxArgs: 2}, "x", "y"), "in range")
	// min_args > max_args raises max_args to min_args
	testutils.NoError(t, run(t, Config{MinArgs: 2}, "x", "y"), "min raises max")
	testutils.Error(t, run(t, Config{MinArgs: 1, MaxArgs: 1, MinArgsErr: "need one"}), "too few with custom error")
}

func TestCmdAccessors(t *testing.T) {
	withArgs(t, "app")
	root := New("app", Config{Immediate: true, Category: "tools"}).Do(noop).AddInfo("para one")
	cmd, _, err := Compile(root)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	testutils.Assert(t, cmd.IsImmediate() && !cmd.IsWrapper() && cmd.Err() == nil && cmd.GetFlagSet() != nil && cmd.Config() != nil,
		"unexpected accessor values")
	testutils.Assert(t, len(cmd.Info()) == 1 && cmd.Info()[0] == "para one", "info = %v", cmd.Info())
	testutils.Assert(t, len(cmd.Usage()) != 0, "usage empty")
	testutils.Equal(t, "tools", cmd.Config().Get("category").String(), "category")
}

func TestNotImplemented(t *testing.T) {
	testutils.Assert(t, NotImplemented("") == ErrNotImplemented, "empty msg should return sentinel")
	err := NotImplemented("later")
	testutils.Assert(t, errors.Is(err, ErrNotImplemented) && strings.Contains(err.Error(), "later"), "err = %v", err)
}

func TestSetCategory(t *testing.T) {
	withArgs(t, "app")
	root := New("app", Config{Category: "tools"}).Do(noop)
	root.SetCategory("other")
	cmd, _, err := Compile(root)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.NoError(t, cmd.Err(), "command invalid") {
		t.FailNow()
	}
	testutils.Equal(t, "other", cmd.Config().Get("category").String(), "category")
}
