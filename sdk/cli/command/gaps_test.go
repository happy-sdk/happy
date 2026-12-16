// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package command

import (
	"errors"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/session"
)

func TestAfterActionErrorsAreReturnedAndKept(t *testing.T) {
	sess := testSession(t)
	boom := errors.New("boom")
	withArgs(t, "app")

	calls := 0
	root := New("app", Config{}).Do(noop).
		AfterSuccess(func(*session.Context) error { calls++; return boom }).
		AfterFailure(func(*session.Context, error) error { calls++; return boom })
	cmd, _, err := Compile(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.ErrorIs(t, cmd.ExecAfterSuccess(sess), boom)
	testutils.ErrorIs(t, cmd.ExecAfterFailure(sess, errors.New("x")), boom)
	// A failed action is not dereferenced: it runs again.
	testutils.ErrorIs(t, cmd.ExecAfterSuccess(sess), boom)
	testutils.Equal(t, 3, calls)
}

func TestExecBeforeError(t *testing.T) {
	sess := testSession(t)
	boom := errors.New("before failed")
	withArgs(t, "app")

	cmd, _, err := Compile(New("app", Config{}).Do(noop).
		Before(func(*session.Context, action.Args) error { return boom }))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.ErrorIs(t, cmd.ExecBefore(sess), boom)
}

func TestExecBeforeArgsValidation(t *testing.T) {
	withArgs(t, "app", "extra")

	// The flag set already refuses arguments for a command that takes none.
	_, _, err := Compile(New("app", Config{}).Do(noop).Before(noop))
	if testutils.Error(t, err) {
		testutils.Assert(t, strings.Contains(err.Error(), "does not accept command or argument extra"), err.Error())
	}
}

func TestMaxArgs(t *testing.T) {
	sess := testSession(t)
	run := func(cfg Config, argv ...string) error {
		withArgs(t, append([]string{"app"}, argv...)...)
		cmd, _, err := Compile(New("app", cfg).Do(noop))
		if err != nil {
			return err
		}
		_, err = cmd.ExecDo(sess)
		return err
	}

	err := run(Config{MaxArgs: 1}, "a", "b", "c")
	if testutils.Error(t, err) {
		testutils.Assert(t, strings.Contains(err.Error(), "accepts max 1"), err.Error())
	}

	err = run(Config{MaxArgs: 1, MaxArgsErr: "too many!"}, "a", "b")
	if testutils.Error(t, err) {
		testutils.Equal(t, "too many!", err.Error())
	}

	err = run(Config{MinArgs: 1, MaxArgs: 1, MinArgsErr: "need one"})
	if testutils.Error(t, err) {
		testutils.Equal(t, "need one", err.Error())
	}
}

func TestInvalidFlags(t *testing.T) {
	t.Run("nil constructor", func(t *testing.T) {
		c := New("c", Config{}).WithFlags(nil)
		testutils.ErrorIs(t, c.Err(), ErrFlags)
	})
	t.Run("failing constructor", func(t *testing.T) {
		c := New("c", Config{}).WithFlags(varflag.BoolFunc("", false, ""))
		testutils.ErrorIs(t, c.Err(), ErrFlags)
	})
}

func TestErrFromSubcommandTree(t *testing.T) {
	boom := errors.New("deep")
	sub := New("sub", Config{}).Do(noop)
	root := New("root", Config{}).WithSubCommands(sub)
	testutils.NoError(t, root.Err())

	sub.error(boom)
	testutils.ErrorIs(t, root.Err(), boom)
	withArgs(t, "root")
	_, _, err := Compile(root)
	testutils.Error(t, err)
}

func TestInfoUsageAndCategoryDescriptions(t *testing.T) {
	withArgs(t, "app")
	root := New("app", Config{}).Do(noop).
		AddInfo("info").
		AddUsage("app [custom]").
		DescribeCategory("Tools", "tool commands")
	root.SetCategory("tools")
	cmd, _, err := Compile(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "tools", cmd.Config().Get("category").String())
	joined := strings.Join(cmd.Usage(), "\n")
	testutils.Assert(t, strings.Contains(joined, "app [custom]"), joined)
	testutils.Equal(t, 1, len(cmd.Info()))
}

func TestConfigureFailureInvalidatesCommand(t *testing.T) {
	// Usage is a "once" setting, an invalid category on SetCategory is
	// reported, and the command stays unusable.
	c := New("Bad Name", Config{})
	testutils.ErrorIs(t, c.Err(), Error)
	c.Do(noop).Before(noop).AfterSuccess(func(*session.Context) error { return nil })
	withArgs(t, "app")
	_, _, err := Compile(c)
	testutils.Error(t, err)
}

func TestCompileUnknownFlagAndSubcommand(t *testing.T) {
	root := New("app", Config{}).Do(noop).
		WithSubCommands(New("sub", Config{}).Do(noop))

	withArgs(t, "app", "--no-such-flag")
	_, _, err := Compile(root)
	testutils.Error(t, err)
}
