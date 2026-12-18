// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gitutils

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	git "github.com/go-git/go-git/v6"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// initRepo creates a real, structurally valid (non-bare) git repository at
// dir via go-git itself - no subprocess, no reliance on a git binary being
// on PATH - so tests can distinguish "a real repository" from "a directory
// that merely has something named .git in it".
func initRepo(t *testing.T, dir string) {
	t.Helper()
	if _, err := git.PlainInit(dir, false); !testutils.NoError(t, err, "failed to init fixture repository") {
		t.FailNow()
	}
}

func TestIsRepository(t *testing.T) {
	t.Run("true for a real repository", func(t *testing.T) {
		dir := t.TempDir()
		initRepo(t, dir)
		if !IsRepository(dir) {
			testutils.Assert(t, false, "expected a real git repository to be recognized as one")
		}
	})

	t.Run("false for a dummy .git directory", func(t *testing.T) {
		// A bare empty ".git" directory is not a valid repository - it's
		// missing HEAD, objects, refs, etc. This is the false positive
		// IsRepository must not report.
		dir := t.TempDir()
		if !testutils.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0750)) {
			return
		}
		testutils.Assert(t, !IsRepository(dir), "expected an empty dummy .git directory to not be recognized as a repository")
	})

	t.Run("false when .git is absent", func(t *testing.T) {
		dir := t.TempDir()
		testutils.Assert(t, !IsRepository(dir), "expected a directory with no .git to not be a repository")
	})

	t.Run("false for a nonexistent path", func(t *testing.T) {
		testutils.Assert(t, !IsRepository(filepath.Join(t.TempDir(), "does-not-exist")), "expected a nonexistent path to not be a repository")
	})
}

func TestFindRepositoryRoot(t *testing.T) {
	t.Run("finds an ancestor repository root", func(t *testing.T) {
		root := t.TempDir()
		initRepo(t, root)
		nested := filepath.Join(root, "a", "b", "c")
		if !testutils.NoError(t, os.MkdirAll(nested, 0750)) {
			return
		}

		dir, found, err := FindRepositoryRoot(nested)
		if !testutils.NoError(t, err) {
			return
		}
		if !testutils.Assert(t, found, "expected to find the repository root") {
			return
		}
		wantRoot, err := filepath.EvalSymlinks(root)
		if !testutils.NoError(t, err) {
			return
		}
		gotRoot, err := filepath.EvalSymlinks(dir)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, wantRoot, gotRoot, "repository root")
	})

	t.Run("resolves to the worktree root from inside the .git directory", func(t *testing.T) {
		root := t.TempDir()
		initRepo(t, root)
		wantRoot, err := filepath.EvalSymlinks(root)
		if !testutils.NoError(t, err) {
			return
		}
		for _, sub := range []string{".git", filepath.Join(".git", "refs"), filepath.Join(".git", "objects", "pack")} {
			dir, found, err := FindRepositoryRoot(filepath.Join(root, sub))
			if !testutils.NoError(t, err, sub) {
				return
			}
			if !testutils.Assert(t, found, "%s: expected to find the repository root", sub) {
				return
			}
			gotRoot, err := filepath.EvalSymlinks(dir)
			if !testutils.NoError(t, err, sub) {
				return
			}
			testutils.Equal(t, wantRoot, gotRoot, sub)
		}
	})

	t.Run("a bare repository resolves to itself", func(t *testing.T) {
		bare := filepath.Join(t.TempDir(), "project.git")
		_, err := git.PlainInit(bare, true)
		if !testutils.NoError(t, err) {
			return
		}
		for _, sub := range []string{"", "refs"} {
			dir, found, err := FindRepositoryRoot(filepath.Join(bare, sub))
			if !testutils.NoError(t, err, sub) {
				return
			}
			if !testutils.Assert(t, found, "%q: expected a bare repository to be found", sub) {
				return
			}
			testutils.Equal(t, bare, dir, sub)
		}
	})

	t.Run("returns not found when no ancestor is a repository", func(t *testing.T) {
		dir := t.TempDir()
		_, found, err := FindRepositoryRoot(dir)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Assert(t, !found, "expected not to find a repository root")
	})
}

func TestNewIgnoreMatcher(t *testing.T) {
	m := NewIgnoreMatcher([]string{"*.log", "build/"}, nil)

	testutils.Assert(t, m.Match([]string{"debug.log"}, false), "expected debug.log to be matched by *.log")
	testutils.Assert(t, m.Match([]string{"build"}, true), "expected build/ dir to be matched")
	testutils.Assert(t, !m.Match([]string{"main.go"}, false), "expected main.go to not be matched")
}

func TestClone(t *testing.T) {
	t.Run("runs git clone into the destination", func(t *testing.T) {
		var got []string
		withFakeExecRun(t, func(cmd *exec.Cmd) error {
			got = cmd.Args
			return nil
		})

		dir := filepath.Join(t.TempDir(), "nested", "repo")
		if !testutils.NoError(t, Clone(nil, "git@example.com:acme/repo.git", dir)) {
			return
		}
		want := []string{"git", "clone", "--", "git@example.com:acme/repo.git", dir}
		if !testutils.Assert(t, slices.Equal(got, want), "args = %v, want %v", got, want) {
			return
		}
		// The parent is created so callers need not prepare the destination.
		fi, err := os.Stat(filepath.Dir(dir))
		if !testutils.NoError(t, err, "parent directory not created") {
			return
		}
		testutils.Assert(t, fi.IsDir(), "parent directory is not a directory")
	})

	t.Run("rejects an empty remote", func(t *testing.T) {
		testutils.Error(t, Clone(nil, "", t.TempDir()), "expected an error for an empty remote")
	})
}
