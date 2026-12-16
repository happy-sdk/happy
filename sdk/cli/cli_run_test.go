// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package cli_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/sdk/cli"
	"github.com/happy-sdk/happy/sdk/session"
)

func TestExecShowExecLogsCommand(t *testing.T) {
	sess, buf, cleanup, err := session.CreateTestSession(nil,
		options.NewOption("app.main.exec.x", true))
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()

	out, err := cli.Exec(sess, exec.Command("echo", "shown"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "shown", out)
	testutils.Assert(t, strings.Contains(buf.String(), "echo shown"),
		"-x must print the executed command, got: "+buf.String())
}

func TestExecWithoutShowExecDoesNotLogCommand(t *testing.T) {
	sess, buf, cleanup, err := session.CreateTestSession(nil,
		options.NewOption("app.main.exec.x", false))
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()

	_, err = cli.Exec(sess, exec.Command("echo", "hidden"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, !strings.Contains(buf.String(), "echo hidden"),
		"command must not be printed without -x, got: "+buf.String())
}

func TestExecRawMissingBinary(t *testing.T) {
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()

	out, err := cli.ExecRaw(sess, exec.Command("/nonexistent/happy-binary"))
	testutils.Error(t, err)
	testutils.Equal(t, 0, len(out))
}

func TestExecRawEnvAndDir(t *testing.T) {
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()

	dir := t.TempDir()
	cmd := exec.Command("sh", "-c", "echo $HAPPY_TEST_VAR; pwd")
	cmd.Env = []string{"HAPPY_TEST_VAR=value"}
	cmd.Dir = dir
	out, err := cli.Exec(sess, cmd)
	if !testutils.NoError(t, err) {
		return
	}
	lines := strings.Split(out, "\n")
	if !testutils.Equal(t, 2, len(lines), out) {
		return
	}
	testutils.Equal(t, "value", lines[0])
	testutils.Assert(t, strings.HasSuffix(lines[1], strings.TrimPrefix(dir, "/")), lines[1])
}

func TestExecReturnsOutputOnFailure(t *testing.T) {
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()

	out, err := cli.Exec(sess, exec.Command("sh", "-c", "echo partial; echo bad >&2; exit 3"))
	testutils.Error(t, err)
	testutils.Equal(t, "partial", out)
	testutils.Assert(t, strings.Contains(err.Error(), "exit status 3"), err.Error())
	testutils.Assert(t, strings.Contains(err.Error(), "bad"), err.Error())
}

func TestRunShowExecLogsCommand(t *testing.T) {
	sess, buf, cleanup, err := session.CreateTestSession(nil,
		options.NewOption("app.main.exec.x", true))
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()

	if !testutils.NoError(t, cli.Run(sess, exec.Command("true"))) {
		return
	}
	testutils.Assert(t, strings.Contains(buf.String(), "true"), buf.String())
}

func TestRunMissingBinary(t *testing.T) {
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()

	testutils.Error(t, cli.Run(sess, exec.Command("/nonexistent/happy-binary")))
}

func TestRunStopsWithSessionContext(t *testing.T) {
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	defer cleanup()

	// Cancel the session before running: the command must not complete.
	cleanup()
	testutils.Error(t, cli.Run(sess, exec.Command("sh", "-c", "exit 0")))
}
