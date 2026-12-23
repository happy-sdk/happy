// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gitutils

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/session"
)

func realExec(t *testing.T) {
	t.Helper()
	origRaw, origRun := execRaw, execRun
	execRaw = func(_ *session.Context, cmd *exec.Cmd) ([]byte, error) { return cmd.Output() }
	execRun = func(_ *session.Context, cmd *exec.Cmd) error { return cmd.Run() }
	t.Cleanup(func() { execRaw, execRun = origRaw, origRun })
}

func gitIn(t *testing.T, d string, args ...string) string {
	t.Helper()
	c := exec.Command("git", append([]string{"-c", "tag.gpgsign=false"}, args...)...)
	c.Dir = d
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
	out, err := c.CombinedOutput()
	if !testutils.NoError(t, err, "git %v: %s", args, out) {
		t.FailNow()
	}
	return string(out)
}

func writeFile(t *testing.T, d, name, content string) {
	t.Helper()
	p := filepath.Join(d, name)
	if !testutils.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755)) {
		t.FailNow()
	}
	if !testutils.NoError(t, os.WriteFile(p, []byte(content), 0o644)) {
		t.FailNow()
	}
}

func scopedRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	realExec(t)
	d := t.TempDir()
	gitIn(t, d, "init", "-q")
	gitIn(t, d, "config", "user.name", "T")
	gitIn(t, d, "config", "user.email", "t@example.com")
	gitIn(t, d, "config", "commit.gpgsign", "false")
	writeFile(t, d, "sub/f", "1\n")
	writeFile(t, d, "o", "1\n")
	gitIn(t, d, "add", ".")
	gitIn(t, d, "commit", "-q", "-m", "init")
	return d
}

func TestCommitScopedToArgs(t *testing.T) {
	t.Run("no-op when only paths outside arg are dirty", func(t *testing.T) {
		d := scopedRepo(t)
		writeFile(t, d, "o", "2\n")
		before := gitIn(t, d, "rev-parse", "HEAD")
		if !testutils.NoError(t, Commit(nil, d, []string{"sub"}, "x"), "unexpected error") {
			t.FailNow()
		}
		testutils.Equal(t, before, gitIn(t, d, "rev-parse", "HEAD"), "expected no new commit")
	})

	t.Run("does not sweep in files staged outside arg", func(t *testing.T) {
		d := scopedRepo(t)
		writeFile(t, d, "o", "2\n")
		gitIn(t, d, "add", "o")
		writeFile(t, d, "sub/f", "2\n")
		if !testutils.NoError(t, Commit(nil, d, []string{"sub"}, "x"), "unexpected error") {
			t.FailNow()
		}
		files := gitIn(t, d, "show", "--name-only", "--format=", "HEAD")
		testutils.Assert(t, !strings.Contains(files, "o\n") && strings.Contains(files, "sub/f"),
			"commit has wrong files:\n%s", files)
		st := gitIn(t, d, "status", "--porcelain")
		testutils.Assert(t, strings.Contains(st, "M  o"), "o should remain staged, status:\n%s", st)
	})
}

func TestUntrackedFilesIgnoreUserConfig(t *testing.T) {
	d := scopedRepo(t)
	gitIn(t, d, "config", "status.showUntrackedFiles", "no")
	writeFile(t, d, "sub/new", "n\n")

	t.Run("CheckDirty sees an untracked file", func(t *testing.T) {
		dirty, err := CheckDirty(nil, d, "sub")
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		testutils.Assert(t, dirty, "expected dirty")
	})

	t.Run("Commit commits an untracked file", func(t *testing.T) {
		before := gitIn(t, d, "rev-parse", "HEAD")
		if !testutils.NoError(t, Commit(nil, d, []string{"sub"}, "add new"), "unexpected error") {
			t.FailNow()
		}
		testutils.Assert(t, before != gitIn(t, d, "rev-parse", "HEAD"), "expected a new commit")
		files := gitIn(t, d, "show", "--name-only", "--format=", "HEAD")
		testutils.Assert(t, strings.Contains(files, "sub/new"), "commit has wrong files:\n%s", files)
	})
}
