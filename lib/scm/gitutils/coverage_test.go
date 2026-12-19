// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gitutils

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestCloneErrors(t *testing.T) {
	t.Run("fails when the parent of the destination is a file", func(t *testing.T) {
		called := false
		withFakeExecRun(t, func(cmd *exec.Cmd) error {
			called = true
			return nil
		})
		file := filepath.Join(t.TempDir(), "file")
		if !testutils.NoError(t, os.WriteFile(file, []byte("x"), 0o600)) {
			return
		}
		err := Clone(nil, "https://example.com/r.git", filepath.Join(file, "repo"))
		testutils.ErrorIs(t, err, Error, "expected error to wrap gitutils.Error")
		testutils.Assert(t, !called, "git clone must not run when the parent cannot be created")
	})

	t.Run("wraps the git failure and names the remote", func(t *testing.T) {
		cause := errors.New("exit status 128")
		withFakeExecRun(t, func(cmd *exec.Cmd) error { return cause })
		remote := "https://example.com/missing.git"
		err := Clone(nil, remote, filepath.Join(t.TempDir(), "repo"))
		if !testutils.ErrorIs(t, err, Error, "expected error to wrap gitutils.Error") {
			return
		}
		testutils.ErrorIs(t, err, cause, "expected error to wrap the git failure")
		testutils.ContainsString(t, err.Error(), remote, "error should name the remote")
	})
}

func TestCloneRealGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")

	src := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@e.x", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = src
		out, err := cmd.CombinedOutput()
		if !testutils.NoError(t, err, "git %v: %s", args, out) {
			return
		}
	}

	withFakeExecRun(t, func(cmd *exec.Cmd) error { return cmd.Run() })
	dst := filepath.Join(t.TempDir(), "a", "b", "clone")
	if err := Clone(nil, src, dst); !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, IsRepository(dst), "expected %s to be a cloned repository", dst)
}

func TestCurrentRemoteBranchErrors(t *testing.T) {
	t.Run("detached HEAD", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			if containsArg(cmd, "@{u}") {
				return []byte("origin/main\n"), nil
			}
			return []byte("HEAD\n"), nil
		})
		name, url, err := CurrentRemote(nil, "/repo")
		if !testutils.ErrorIs(t, err, Error, "expected error to wrap gitutils.Error") {
			return
		}
		testutils.ContainsString(t, err.Error(), "detached HEAD", "error should mention detached HEAD")
		testutils.Equal(t, "", name, "name")
		testutils.Equal(t, "", url, "url")
	})

	t.Run("branch remote config missing", func(t *testing.T) {
		cause := errors.New("exit status 1")
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			switch {
			case containsArg(cmd, "@{u}"):
				return []byte("origin/main\n"), nil
			case containsArg(cmd, "--show-current"):
				return []byte("main\n"), nil
			}
			return nil, cause
		})
		name, url, err := CurrentRemote(nil, "/repo")
		testutils.ErrorIs(t, err, Error, "expected error to wrap gitutils.Error")
		testutils.ErrorIs(t, err, cause, "expected error to wrap the git failure")
		testutils.Equal(t, "", name, "name")
		testutils.Equal(t, "", url, "url")
	})
}

func TestFindRepositoryRootNotFoundReturnsInput(t *testing.T) {
	wd := t.TempDir()
	dir, found, err := FindRepositoryRoot(wd)
	testutils.NoError(t, err)
	testutils.Assert(t, !found, "expected no repository")
	testutils.Equal(t, wd, dir, "the original wd is returned")
}

func TestFindRepositoryRootAbsError(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	if !testutils.NoError(t, os.Mkdir(gone, 0o750)) {
		return
	}
	t.Chdir(gone)
	if err := os.Remove(gone); err != nil {
		t.Skipf("cannot remove the working directory: %v", err)
	}
	if _, err := os.Getwd(); err == nil {
		t.Skip("Getwd still succeeds in a removed directory")
	}
	dir, found, err := FindRepositoryRoot("relative")
	testutils.Assert(t, err != nil, "expected an error when the working directory is gone")
	testutils.Assert(t, !found, "expected not found")
	testutils.Equal(t, "relative", dir, "the original wd is returned")
}
