// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package command

import (
	"errors"
	"os"
	"strings"
	"testing"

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
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	return sess
}

func TestVerify(t *testing.T) {
	t.Run("no Do and no subcommands", func(t *testing.T) {
		err := New("empty", Config{}).verify()
		if err == nil || !errors.Is(err, Error) || !strings.Contains(err.Error(), "must have Do action") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("Do only", func(t *testing.T) {
		if err := New("ok", Config{}).Do(noop).verify(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("wrapper with subcommands and no Do", func(t *testing.T) {
		root := New("root", Config{})
		root.WithSubCommands(New("sub", Config{}).Do(noop))
		if err := root.verify(); err != nil {
			t.Fatal(err)
		}
		if !root.isWrapperCommand {
			t.Error("root should be marked wrapper")
		}
	})
	t.Run("invalid subcommand without Do is reported", func(t *testing.T) {
		root := New("root", Config{})
		root.WithSubCommands(New("sub", Config{}))
		if err := root.verify(); err == nil {
			t.Fatal("expected error for subcommand without Do")
		}
	})
	t.Run("parents and usage", func(t *testing.T) {
		root := New("root", Config{})
		sub := New("sub", Config{Usage: "<thing>"}).AddUsage("--extra").Do(noop)
		root.WithSubCommands(sub)
		if err := root.verify(); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(sub.parents, " "); got != "root" {
			t.Errorf("parents = %q", got)
		}
		u := strings.Join(sub.usage, "|")
		for _, want := range []string{"root sub", "root sub <thing>", "root sub --extra"} {
			if !strings.Contains(u, want) {
				t.Errorf("usage %q missing %q", u, want)
			}
		}
	})
	t.Run("hide_default_usage", func(t *testing.T) {
		c := New("c", Config{Usage: "<x>", HideDefaultUsage: true}).Do(noop)
		if err := c.verify(); err != nil {
			t.Fatal(err)
		}
		if len(c.usage) != 1 || c.usage[0] != "c <x>" {
			t.Errorf("usage = %v", c.usage)
		}
	})
}

func TestDuplicateRegistration(t *testing.T) {
	t.Run("Do twice", func(t *testing.T) {
		c := New("c", Config{}).Do(noop).Do(noop)
		if c.Err() == nil || !strings.Contains(c.Err().Error(), "override Do") {
			t.Fatalf("got %v", c.Err())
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
			if c.Err() == nil || !strings.Contains(c.Err().Error(), "override ") {
				t.Errorf("%s: got %v", name, c.Err())
			}
		}
	})
	t.Run("duplicate subcommand", func(t *testing.T) {
		root := New("root", Config{}).WithSubCommands(New("sub", Config{}), New("sub", Config{}))
		if !errors.Is(root.Err(), Error) || !strings.Contains(root.Err().Error(), "sub") {
			t.Fatalf("got %v", root.Err())
		}
	})
	t.Run("duplicate flag", func(t *testing.T) {
		c := New("c", Config{}).WithFlags(varflag.BoolFunc("dup", false, ""), varflag.BoolFunc("dup", false, ""))
		if !errors.Is(c.Err(), ErrFlags) {
			t.Fatalf("got %v", c.Err())
		}
	})
	t.Run("invalid subcommand propagates", func(t *testing.T) {
		root := New("root", Config{})
		root.WithSubCommands(New("Bad_Name", Config{}))
		if root.Err() == nil {
			t.Fatal("expected error")
		}
		if _, _, err := Compile(root); err == nil {
			t.Fatal("Compile must fail")
		}
	})
	t.Run("nil subcommand ignored", func(t *testing.T) {
		root := New("root", Config{}).Do(noop)
		root.WithSubCommands(nil)
		if root.Err() != nil {
			t.Fatal(root.Err())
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
			if err != nil {
				t.Fatal(err)
			}
			if cmd.Name() != tc.want || cmd.IsRoot() != tc.root {
				t.Errorf("name=%q root=%v", cmd.Name(), cmd.IsRoot())
			}
			if tc.parent == "" {
				if cmd.Parent() != nil {
					t.Error("root has parent")
				}
			} else if cmd.Parent() == nil || cmd.Parent().Name() != tc.parent {
				t.Errorf("parent = %v, want %s", cmd.Parent(), tc.parent)
			}
		})
	}

	t.Run("lists subcommands of active", func(t *testing.T) {
		withArgs(t, "app")
		cmd, _, err := Compile(build())
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, s := range cmd.SubCommands() {
			names[s.Name] = true
		}
		if len(names) != 2 || !names["alpha"] || !names["beta"] {
			t.Errorf("subcommands = %v", names)
		}
	})

	t.Run("unknown subcommand when args not accepted", func(t *testing.T) {
		withArgs(t, "app", "nosuch")
		_, _, err := Compile(build())
		if err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("verify failure surfaces from Compile", func(t *testing.T) {
		withArgs(t, "app")
		if _, _, err := Compile(New("app", Config{})); err == nil {
			t.Fatal("expected error")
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
		if err != nil {
			t.Fatal(err)
		}
		if !flagNames(cmd.GlobalFlags())["global"] {
			t.Errorf("global flags = %v", flagNames(cmd.GlobalFlags()))
		}
		if !flagNames(cmd.SharedFlags())["shared"] {
			t.Errorf("shared flags = %v", flagNames(cmd.SharedFlags()))
		}
		if !flagNames(cmd.Flags())["own"] {
			t.Errorf("own flags = %v", flagNames(cmd.Flags()))
		}
		for _, n := range []string{"global", "shared", "own"} {
			if !cmd.Flag(n).Present() {
				t.Errorf("flag %s should be present", n)
			}
		}
	})

	t.Run("unknown flag gives usable absent flag", func(t *testing.T) {
		withArgs(t, "app", "mid", "leaf")
		cmd, _, err := Compile(build())
		if err != nil {
			t.Fatal(err)
		}
		f := cmd.Flag("missing")
		if f == nil || f.Present() {
			t.Errorf("got %v", f)
		}
	})

	t.Run("root has global flags only", func(t *testing.T) {
		withArgs(t, "app", "--global")
		cmd, _, err := Compile(build())
		if err != nil {
			t.Fatal(err)
		}
		if !cmd.IsRoot() || !flagNames(cmd.GlobalFlags())["global"] || len(cmd.SharedFlags()) != 0 {
			t.Errorf("root=%v global=%v shared=%v", cmd.IsRoot(), cmd.GlobalFlags(), cmd.SharedFlags())
		}
	})

	t.Run("direct child of root has no shared flags", func(t *testing.T) {
		withArgs(t, "app", "mid")
		root := New("app", Config{}).Do(noop)
		root.WithSubCommands(New("mid", Config{}).Do(noop).WithFlags(varflag.BoolFunc("x", false, "")))
		cmd, _, err := Compile(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(cmd.SharedFlags()) != 0 {
			t.Errorf("shared = %v", cmd.SharedFlags())
		}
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
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*SubCmdInfo{}
	for _, s := range cmd.SubCommands() {
		got[s.Name] = s
	}
	if got["on"].Description != "does on" || got["on"].Category != "cat" || got["on"].Disabled {
		t.Errorf("on = %+v", got["on"])
	}
	if !got["off"].Disabled {
		t.Errorf("off = %+v", got["off"])
	}
}

func TestDisabledAndDisableAction(t *testing.T) {
	sess := testSession(t)
	reason := errors.New("not available")

	t.Run("Disabled config", func(t *testing.T) {
		withArgs(t, "app", "sub")
		root := New("app", Config{}).Do(noop)
		root.WithSubCommands(New("sub", Config{Disabled: true}).Do(noop))
		cmd, _, err := Compile(root)
		if err != nil {
			t.Fatal(err)
		}
		if !cmd.Disabled() || !cmd.CheckDisabled(sess) {
			t.Error("expected disabled")
		}
		err = cmd.ExecBefore(sess)
		if err == nil || !strings.Contains(err.Error(), "sub disabled") || errors.Is(err, ErrCommandNotAllowed) {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("Disable action error disables with reason", func(t *testing.T) {
		withArgs(t, "app", "sub")
		root := New("app", Config{}).Do(noop)
		root.WithSubCommands(New("sub", Config{}).Do(noop).Disable(func(*session.Context) error { return reason }))
		cmd, _, err := Compile(root)
		if err != nil {
			t.Fatal(err)
		}
		if cmd.Disabled() {
			t.Error("not disabled before check")
		}
		err = cmd.ExecBefore(sess)
		if !errors.Is(err, reason) || !strings.Contains(err.Error(), "disabled") {
			t.Errorf("err = %v", err)
		}
		if !cmd.Disabled() {
			t.Error("must be disabled after action failed")
		}
	})

	t.Run("fail_disabled gives ErrCommandNotAllowed", func(t *testing.T) {
		withArgs(t, "app", "sub")
		root := New("app", Config{}).Do(noop)
		root.WithSubCommands(New("sub", Config{FailDisabled: true}).Do(noop).Disable(func(*session.Context) error { return reason }))
		cmd, _, err := Compile(root)
		if err != nil {
			t.Fatal(err)
		}
		err = cmd.ExecBefore(sess)
		if !errors.Is(err, ErrCommandNotAllowed) || !errors.Is(err, reason) {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("Disable action success keeps enabled", func(t *testing.T) {
		withArgs(t, "app", "sub")
		root := New("app", Config{}).Do(noop)
		root.WithSubCommands(New("sub", Config{}).Do(noop).Disable(func(*session.Context) error { return nil }))
		cmd, _, err := Compile(root)
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.ExecBefore(sess); err != nil {
			t.Fatal(err)
		}
		if cmd.Disabled() {
			t.Error("must stay enabled")
		}
	})

	t.Run("disabled parent disables children", func(t *testing.T) {
		withArgs(t, "app", "mid", "leaf")
		root := New("app", Config{}).Do(noop)
		mid := New("mid", Config{FailDisabled: true, SharedBeforeAction: true}).Disable(func(*session.Context) error { return reason })
		mid.WithSubCommands(New("leaf", Config{}).Do(noop))
		root.WithSubCommands(mid)
		cmd, _, err := Compile(root)
		if err != nil {
			t.Fatal(err)
		}
		err = cmd.ExecBefore(sess)
		if !errors.Is(err, ErrCommandNotAllowed) {
			t.Errorf("err = %v; child of disabled FailDisabled parent must fail with ErrCommandNotAllowed", err)
		}
		if !cmd.Disabled() {
			t.Error("child must be marked disabled")
		}
	})

	t.Run("disabled subcommand listed as disabled", func(t *testing.T) {
		withArgs(t, "app")
		root := New("app", Config{}).Do(noop)
		root.WithSubCommands(
			New("a", Config{}).Do(noop).Disable(func(*session.Context) error { return reason }),
			New("b", Config{}).Do(noop),
		)
		cmd, _, err := Compile(root)
		if err != nil {
			t.Fatal(err)
		}
		if cmd.CheckDisabled(sess) {
			t.Error("root must not be disabled")
		}
		for _, s := range cmd.SubCommands() {
			if want := s.Name == "a"; s.Disabled != want {
				t.Errorf("%s disabled=%v want %v", s.Name, s.Disabled, want)
			}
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
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%+v: %q", tc, err)
		}
		if errors.Is(err, ErrCommandNotAllowed) != tc.allowed {
			t.Errorf("%+v: ErrCommandNotAllowed=%v", tc, !tc.allowed)
		}
		if !errors.Is(err, Error) && !tc.allowed {
			t.Errorf("%+v: should wrap Error", tc)
		}
		if tc.err != nil && !errors.Is(err, tc.err) {
			t.Errorf("%+v: reason not wrapped", tc)
		}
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
		if err != nil {
			t.Fatal(err)
		}
		return cmd
	}

	t.Run("shared runs parent before child", func(t *testing.T) {
		c := &calls{}
		cmd := compile(t, build(c, true, false, nil))
		if !cmd.HasBefore() {
			t.Error("HasBefore")
		}
		if err := cmd.ExecBefore(sess); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(c.order, ","); got != "mid,leaf" {
			t.Errorf("order = %s", got)
		}
	})
	t.Run("not shared does not run parent before", func(t *testing.T) {
		c := &calls{}
		cmd := compile(t, build(c, false, false, nil))
		if err := cmd.ExecBefore(sess); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(c.order, ","); got != "leaf" {
			t.Errorf("order = %s", got)
		}
	})
	t.Run("skip_shared_before", func(t *testing.T) {
		c := &calls{}
		cmd := compile(t, build(c, true, true, nil))
		if !cmd.SkipSharedBeforeAction() {
			t.Error("SkipSharedBeforeAction")
		}
		if err := cmd.ExecBefore(sess); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(c.order, ","); got != "leaf" {
			t.Errorf("order = %s", got)
		}
	})
	t.Run("parent failure aborts child", func(t *testing.T) {
		c := &calls{}
		boom := errors.New("boom")
		cmd := compile(t, build(c, true, false, boom))
		if err := cmd.ExecBefore(sess); !errors.Is(err, boom) {
			t.Fatalf("err = %v", err)
		}
		if got := strings.Join(c.order, ","); got != "mid" {
			t.Errorf("order = %s; child must not run", got)
		}
	})
	t.Run("before runs once", func(t *testing.T) {
		c := &calls{}
		cmd := compile(t, build(c, true, false, nil))
		for i := 0; i < 2; i++ {
			if err := cmd.ExecBefore(sess); err != nil {
				t.Fatal(err)
			}
		}
		if got := strings.Join(c.order, ","); got != "mid,leaf" {
			t.Errorf("order = %s", got)
		}
		if cmd.HasBefore() {
			t.Error("before should be released after success")
		}
	})
}

func TestExecActions(t *testing.T) {
	sess := testSession(t)
	boom := errors.New("boom")

	t.Run("Do success and failure", func(t *testing.T) {
		withArgs(t, "app")
		var ran bool
		cmd, _, err := Compile(New("app", Config{}).Do(func(*session.Context, action.Args) error { ran = true; return nil }))
		if err != nil {
			t.Fatal(err)
		}
		if src, err := cmd.ExecDo(sess); err != nil || src != "" || !ran {
			t.Errorf("src=%q err=%v ran=%v", src, err, ran)
		}

		cmd, _, err = Compile(New("app", Config{}).Do(func(*session.Context, action.Args) error { return boom }))
		if err != nil {
			t.Fatal(err)
		}
		src, err := cmd.ExecDo(sess)
		if !errors.Is(err, boom) || !strings.Contains(src, "compile_test.go") {
			t.Errorf("src=%q err=%v", src, err)
		}
	})

	t.Run("after actions", func(t *testing.T) {
		withArgs(t, "app")
		var log []string
		root := New("app", Config{}).Do(noop).
			AfterSuccess(func(*session.Context) error { log = append(log, "success"); return nil }).
			AfterFailure(func(_ *session.Context, e error) error { log = append(log, "failure:"+e.Error()); return nil }).
			AfterAlways(func(_ *session.Context, e error) error { log = append(log, "always"); return boom })
		cmd, _, err := Compile(root)
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.ExecAfterSuccess(sess); err != nil {
			t.Fatal(err)
		}
		if err := cmd.ExecAfterFailure(sess, boom); err != nil {
			t.Fatal(err)
		}
		if err := cmd.ExecAfterAlways(sess, nil); !errors.Is(err, boom) {
			t.Fatalf("err = %v", err)
		}
		if got := strings.Join(log, ","); got != "success,failure:boom,always" {
			t.Errorf("log = %s", got)
		}
	})

	t.Run("no actions are noops", func(t *testing.T) {
		withArgs(t, "app")
		cmd, _, err := Compile(New("app", Config{}).Do(noop))
		if err != nil {
			t.Fatal(err)
		}
		if cmd.ExecAfterSuccess(sess) != nil || cmd.ExecAfterFailure(sess, boom) != nil || cmd.ExecAfterAlways(sess, nil) != nil {
			t.Error("expected nil")
		}
		if err := cmd.ExecBefore(sess); err != nil {
			t.Error(err)
		}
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

	if err := run(t, Config{}); err != nil {
		t.Errorf("no args: %v", err)
	}
	if err := run(t, Config{}, "x"); err == nil {
		t.Errorf("unexpected args: %v", err)
	}
	if err := run(t, Config{MinArgs: 2, MaxArgs: 3}, "x"); err == nil || !strings.Contains(err.Error(), "requires min 2") {
		t.Errorf("too few: %v", err)
	}
	if err := run(t, Config{MinArgs: 1, MaxArgs: 2}, "x", "y"); err != nil {
		t.Errorf("in range: %v", err)
	}
	// min_args > max_args raises max_args to min_args
	if err := run(t, Config{MinArgs: 2}, "x", "y"); err != nil {
		t.Errorf("min raises max: %v", err)
	}
	if err := run(t, Config{MinArgs: 1, MaxArgs: 1, MinArgsErr: "need one"}); err == nil {
		t.Error("too few with custom error")
	}
}

func TestCmdAccessors(t *testing.T) {
	withArgs(t, "app")
	root := New("app", Config{Immediate: true, Category: "tools"}).Do(noop).AddInfo("para one")
	cmd, _, err := Compile(root)
	if err != nil {
		t.Fatal(err)
	}
	if !cmd.IsImmediate() || cmd.IsWrapper() || cmd.Err() != nil || cmd.GetFlagSet() == nil || cmd.Config() == nil {
		t.Error("unexpected accessor values")
	}
	if len(cmd.Info()) != 1 || cmd.Info()[0] != "para one" {
		t.Errorf("info = %v", cmd.Info())
	}
	if len(cmd.Usage()) == 0 {
		t.Error("usage empty")
	}
	if got := cmd.Config().Get("category").String(); got != "tools" {
		t.Errorf("category = %q", got)
	}
}

func TestNotImplemented(t *testing.T) {
	if NotImplemented("") != ErrNotImplemented {
		t.Error("empty msg should return sentinel")
	}
	err := NotImplemented("later")
	if !errors.Is(err, ErrNotImplemented) || !strings.Contains(err.Error(), "later") {
		t.Errorf("err = %v", err)
	}
}

func TestSetCategory(t *testing.T) {
	withArgs(t, "app")
	root := New("app", Config{Category: "tools"}).Do(noop)
	root.SetCategory("other")
	cmd, _, err := Compile(root)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Err() != nil {
		t.Fatalf("command invalid: %v", cmd.Err())
	}
	if got := cmd.Config().Get("category").String(); got != "other" {
		t.Errorf("category = %q", got)
	}
}
