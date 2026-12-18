// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gitutils

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/session"
)

// useRealGit routes execRaw/execRun through the real git binary.
func useRealGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	origRaw, origRun := execRaw, execRun
	execRaw = func(_ *session.Context, cmd *exec.Cmd) ([]byte, error) { return cmd.Output() }
	execRun = func(_ *session.Context, cmd *exec.Cmd) error { return cmd.Run() }
	t.Cleanup(func() { execRaw, execRun = origRaw, origRun })
}

func TestCommitSurfacesStatusError(t *testing.T) {
	useRealGit(t)
	t.Setenv("GIT_CEILING_DIRECTORIES", t.TempDir())
	err := Commit(nil, t.TempDir(), []string{"."}, "x")
	if !testutils.Error(t, err, "expected error committing in a non-repository") {
		t.FailNow()
	}
	testutils.ErrorIs(t, err, Error, "expected error wrapping Error")
}

func TestCheckHelpersReturnErrors(t *testing.T) {
	boom := errors.New("boom")
	withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) { return nil, boom })

	_, err := CheckDirty(nil, "/r", ".")
	testutils.ErrorIs(t, err, Error, "CheckDirty: want error wrapping Error")
	testutils.ErrorIs(t, err, boom, "CheckDirty: want error wrapping cause")
	_, err = CheckTagExists(nil, "/r", "v1")
	testutils.ErrorIs(t, err, Error, "CheckTagExists: want error wrapping Error")
	testutils.ErrorIs(t, err, boom, "CheckTagExists: want error wrapping cause")
	_, err = CheckRemoteTagExists(nil, "/r", "origin", "v1")
	testutils.ErrorIs(t, err, Error, "CheckRemoteTagExists: want error wrapping Error")
	testutils.ErrorIs(t, err, boom, "CheckRemoteTagExists: want error wrapping cause")
	// Legacy bool wrappers keep reporting false on error.
	testutils.Assert(t, !Dirty(nil, "/r", "."), "Dirty must report false on error")
	testutils.Assert(t, !TagExists(nil, "/r", "v1"), "TagExists must report false on error")
	testutils.Assert(t, !RemoteTagExists(nil, "/r", "origin", "v1"), "RemoteTagExists must report false on error")
}

func TestCheckHelpersSuccess(t *testing.T) {
	withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
		if cmd.Args[1] == "status" {
			return []byte(" M a\n"), nil
		}
		return []byte("v1\n"), nil
	})
	d, err := CheckDirty(nil, "/r", ".")
	testutils.NoError(t, err, "CheckDirty")
	testutils.Assert(t, d, "CheckDirty should report dirty")
	ok, err := CheckTagExists(nil, "/r", "v1")
	testutils.NoError(t, err, "CheckTagExists")
	testutils.Assert(t, ok, "CheckTagExists v1 should exist")
	ok, err = CheckTagExists(nil, "/r", "v2")
	testutils.NoError(t, err, "CheckTagExists v2")
	testutils.Assert(t, !ok, "CheckTagExists v2 should not exist")
}

func TestCommitNoArgsIncludesUntrackedRealGit(t *testing.T) {
	useRealGit(t)
	dir := t.TempDir()
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_SYSTEM": "/dev/null",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@e.x",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@e.x",
	} {
		t.Setenv(k, v)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			testutils.Assert(t, false, "git %v: %v: %s", args, err, out)
			t.FailNow()
		}
		return string(out)
	}
	write := func(name, body string) {
		t.Helper()
		if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644)) {
			t.FailNow()
		}
	}
	git("init", "-q", "-b", "master")
	write("a", "1")
	git("add", "a")
	git("commit", "-q", "-m", "init")
	write("a", "2")
	write("new", "x")

	if !testutils.NoError(t, Commit(nil, dir, nil, "x")) {
		return
	}
	testutils.Assert(t, strings.TrimSpace(git("status", "--porcelain")) == "",
		"untracked file left out of the commit")

	// Only untracked changes must commit too.
	write("only", "y")
	if !testutils.NoError(t, Commit(nil, dir, nil, "y")) {
		return
	}
	testutils.Assert(t, strings.TrimSpace(git("status", "--porcelain")) == "",
		"untracked-only change not committed")
}
