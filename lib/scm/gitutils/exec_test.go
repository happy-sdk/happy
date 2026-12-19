// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gitutils

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/session"
)

// withFakeExecRaw substitutes execRaw for the duration of the test with fn,
// which decides the (output, error) for a command purely from its Args -
// this exercises this package's own argument-building and output-parsing
// logic without a real session or a real git binary.
func withFakeExecRaw(t *testing.T, fn func(cmd *exec.Cmd) ([]byte, error)) {
	t.Helper()
	orig := execRaw
	execRaw = func(_ *session.Context, cmd *exec.Cmd) ([]byte, error) {
		return fn(cmd)
	}
	t.Cleanup(func() { execRaw = orig })
}

// withFakeExecRun substitutes execRun the same way, for the Run-based
// functions (Commit, Tag).
func withFakeExecRun(t *testing.T, fn func(cmd *exec.Cmd) error) {
	t.Helper()
	orig := execRun
	execRun = func(_ *session.Context, cmd *exec.Cmd) error {
		return fn(cmd)
	}
	t.Cleanup(func() { execRun = orig })
}

func TestDirty(t *testing.T) {
	t.Run("dirty when status has output", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return []byte(" M main.go\n"), nil
		})
		testutils.Assert(t, Dirty(nil, "/repo", "."), "expected non-empty status output to be reported as dirty")
	})

	t.Run("clean when status is empty", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return []byte("  \n"), nil
		})
		testutils.Assert(t, !Dirty(nil, "/repo", "."), "expected blank status output to be reported as clean")
	})

	t.Run("false on exec error", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return nil, errors.New("boom")
		})
		testutils.Assert(t, !Dirty(nil, "/repo", "."), "expected an exec error to be reported as clean")
	})
}

func TestCurrentBranch(t *testing.T) {
	t.Run("trims and returns the branch", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return []byte(" main \n"), nil
		})
		got, err := CurrentBranch(nil, "/repo")
		if !testutils.NoError(t, err, "unexpected error") {
			t.FailNow()
		}
		testutils.Equal(t, "main", got)
	})

	t.Run("errors on detached HEAD", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return []byte("HEAD\n"), nil
		})
		got, err := CurrentBranch(nil, "/repo")
		testutils.ErrorIs(t, err, Error, "expected error wrapping gitutils.Error, got")
		testutils.Equal(t, "", got, "expected empty branch")
	})

	t.Run("wraps exec errors with Error", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return nil, errors.New("not a git repository")
		})
		_, err := CurrentBranch(nil, "/repo")
		testutils.ErrorIs(t, err, Error, "expected error to wrap gitutils.Error, got")
	})
}

func TestCurrentRemote(t *testing.T) {
	t.Run("happy path", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			switch {
			case containsArg(cmd, "@{u}"):
				return []byte("origin/main\n"), nil
			case containsArg(cmd, "--show-current"):
				return []byte("main\n"), nil
			case containsArg(cmd, "branch.main.remote"):
				return []byte("origin\n"), nil
			case containsArg(cmd, "remote.origin.url"):
				return []byte("git@github.com:happy-sdk/happy.git\n"), nil
			}
			testutils.Assert(t, false, "unexpected command: %v", cmd.Args)
			t.FailNow()
			return nil, nil
		})

		name, url, err := CurrentRemote(nil, "/repo")
		if !testutils.NoError(t, err, "unexpected error") {
			t.FailNow()
		}
		testutils.Equal(t, "origin", name, "remote name")
		testutils.Equal(t, "git@github.com:happy-sdk/happy.git", url, "remote url")
	})

	t.Run("propagates upstream lookup error without querying url", func(t *testing.T) {
		calls := 0
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			calls++
			return nil, errors.New("no upstream configured")
		})
		_, _, err := CurrentRemote(nil, "/repo")
		testutils.ErrorIs(t, err, Error, "expected error to wrap gitutils.Error, got")
		testutils.Equal(t, 1, calls, "expected only the upstream lookup to run")
	})

	t.Run("propagates url lookup error", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			switch {
			case containsArg(cmd, "@{u}"):
				return []byte("origin/main\n"), nil
			case containsArg(cmd, "--show-current"):
				return []byte("main\n"), nil
			case containsArg(cmd, "branch.main.remote"):
				return []byte("origin\n"), nil
			}
			return nil, errors.New("no such config key")
		})
		_, _, err := CurrentRemote(nil, "/repo")
		testutils.ErrorIs(t, err, Error, "expected error to wrap gitutils.Error, got")
	})
}

func TestCurrentRemoteSlashName(t *testing.T) {
	withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
		switch {
		case containsArg(cmd, "@{u}"):
			return []byte("team/fork/master\n"), nil
		case containsArg(cmd, "--show-current"):
			return []byte("master\n"), nil
		case containsArg(cmd, "branch.master.remote"):
			return []byte("team/fork\n"), nil
		case containsArg(cmd, "remote.team/fork.url"):
			return []byte("https://example.com/fork.git\n"), nil
		}
		testutils.Assert(t, false, "unexpected command: %v", cmd.Args)
		t.FailNow()
		return nil, nil
	})
	name, url, err := CurrentRemote(nil, "/repo")
	if !testutils.NoError(t, err, "unexpected error") {
		t.FailNow()
	}
	testutils.Equal(t, "team/fork", name, "remote name")
	testutils.Equal(t, "https://example.com/fork.git", url, "remote url")
}

func TestCurrentRemoteSlashNameRealGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			testutils.Assert(t, false, "git %v: %v: %s", args, err, out)
			t.FailNow()
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")
	run("init", "-q", "-b", "master")
	run("-c", "user.name=t", "-c", "user.email=t@e.x", "commit", "-q", "--allow-empty", "-m", "init")
	run("update-ref", "refs/remotes/team/fork/master", "HEAD")
	run("remote", "add", "team/fork", "https://example.com/fork.git")
	run("config", "branch.master.remote", "team/fork")
	run("config", "branch.master.merge", "refs/heads/master")

	// Run real git (execRaw needs a session, which a unit test lacks).
	withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) { return cmd.Output() })
	name, url, err := CurrentRemote(nil, dir)
	if !testutils.NoError(t, err, "unexpected error") {
		t.FailNow()
	}
	testutils.Equal(t, "team/fork", name, "remote name")
	testutils.Equal(t, "https://example.com/fork.git", url, "remote url")
}

func TestCommitterIdentity(t *testing.T) {
	t.Run("trims and returns name and email", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			if containsArg(cmd, "user.name") {
				return []byte(" Jane Doe \n"), nil
			}
			return []byte(" jane@example.com \n"), nil
		})
		name, email, err := CommitterIdentity(nil, "/repo")
		if !testutils.NoError(t, err, "unexpected error") {
			t.FailNow()
		}
		testutils.Equal(t, "Jane Doe", name, "name")
		testutils.Equal(t, "jane@example.com", email, "email")
	})

	t.Run("propagates name lookup error without querying email", func(t *testing.T) {
		calls := 0
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			calls++
			return nil, errors.New("no such config key")
		})
		_, _, err := CommitterIdentity(nil, "/repo")
		testutils.ErrorIs(t, err, Error, "expected error to wrap gitutils.Error, got")
		testutils.Equal(t, 1, calls, "expected only the name lookup to run")
	})

	t.Run("propagates email lookup error", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			if containsArg(cmd, "user.name") {
				return []byte("Jane Doe\n"), nil
			}
			return nil, errors.New("no such config key")
		})
		_, _, err := CommitterIdentity(nil, "/repo")
		testutils.ErrorIs(t, err, Error, "expected error to wrap gitutils.Error, got")
	})
}

func TestTagRefMatchesLocal(t *testing.T) {
	tests := []struct {
		name   string
		output string
		tag    string
		want   bool
	}{
		{"exact match", "v1.2.0\n", "v1.2.0", true},
		{"no match", "", "v1.2.0", false},
		{"prefix must not match", "v1.2.0\n", "v1.2", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutils.Equal(t, tt.want, tagRefMatches(tt.output, tt.tag),
				"tagRefMatches(%q, %q)", tt.output, tt.tag)
		})
	}
}

func TestTagRefMatchesRemote(t *testing.T) {
	tests := []struct {
		name   string
		output string
		tag    string
		want   bool
	}{
		{"exact ref match", "abc123\trefs/tags/v1.2.0\n", "v1.2.0", true},
		{"peeled annotated tag match", "abc123\trefs/tags/v1.2.0^{}\n", "v1.2.0", true},
		{
			"prefix must not match a longer tag",
			"abc123\trefs/tags/v1.2.0\n",
			"v1.2",
			false,
		},
		{"empty output", "", "v1.2.0", false},
		{"blank lines are skipped", "\n\nabc123\trefs/tags/v1.2.0\n", "v1.2.0", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutils.Equal(t, tt.want, tagRefMatches(tt.output, tt.tag),
				"tagRefMatches(%q, %q)", tt.output, tt.tag)
		})
	}
}

func TestRemoteTagExists(t *testing.T) {
	t.Run("true on match", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return []byte("abc123\trefs/tags/v1.2.0\n"), nil
		})
		testutils.Assert(t, RemoteTagExists(nil, "/repo", "origin", "v1.2.0"), "expected tag to be reported as existing")
	})

	t.Run("false on exec error", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return nil, errors.New("network error")
		})
		testutils.Assert(t, !RemoteTagExists(nil, "/repo", "origin", "v1.2.0"), "expected an exec error to be reported as tag not existing")
	})
}

func TestTagExists(t *testing.T) {
	t.Run("true on match", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return []byte("v1.2.0\n"), nil
		})
		testutils.Assert(t, TagExists(nil, "/repo", "v1.2.0"), "expected tag to be reported as existing")
	})

	t.Run("false when not found", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return []byte(""), nil
		})
		testutils.Assert(t, !TagExists(nil, "/repo", "v1.2.0"), "expected an empty listing to be reported as tag not existing")
	})

	t.Run("false on exec error", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return nil, errors.New("not a git repository")
		})
		testutils.Assert(t, !TagExists(nil, "/repo", "v1.2.0"), "expected an exec error to be reported as tag not existing")
	})
}

func TestCommit(t *testing.T) {
	t.Run("no-op when clean", func(t *testing.T) {
		calls := 0
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			calls++
			return []byte(""), nil // clean status
		})
		withFakeExecRun(t, func(cmd *exec.Cmd) error {
			testutils.Assert(t, false, "expected no commands to run when the tree is clean")
			t.FailNow()
			return nil
		})
		if !testutils.NoError(t, Commit(nil, "/repo", []string{"-A"}, "msg"), "unexpected error") {
			t.FailNow()
		}
		testutils.Equal(t, 1, calls, "expected exactly one dirty-check call")
	})

	t.Run("adds then commits when dirty", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return []byte(" M main.go\n"), nil
		})
		var ran []string
		withFakeExecRun(t, func(cmd *exec.Cmd) error {
			ran = append(ran, strings.Join(cmd.Args, " "))
			return nil
		})
		if !testutils.NoError(t, Commit(nil, "/repo", []string{"-A"}, "my message"), "unexpected error") {
			t.FailNow()
		}
		if !testutils.Len(t, ran, 2, "expected 2 commands to run: %v", ran) {
			t.FailNow()
		}
		testutils.Assert(t, strings.Contains(ran[0], "add -- -A"),
			"expected first command to be `git add -- -A`, got %q", ran[0])
		testutils.Assert(t, strings.Contains(ran[1], "commit -sm my message"),
			"expected second command to be the commit, got %q", ran[1])
	})

	t.Run("propagates add failure without committing", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return []byte(" M main.go\n"), nil
		})
		calls := 0
		withFakeExecRun(t, func(cmd *exec.Cmd) error {
			calls++
			return errors.New("add failed")
		})
		err := Commit(nil, "/repo", []string{"-A"}, "msg")
		testutils.ErrorIs(t, err, Error, "expected error to wrap gitutils.Error, got")
		testutils.Equal(t, 1, calls, "expected commit to not run after add fails")
	})

	t.Run("propagates commit failure", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			return []byte(" M main.go\n"), nil
		})
		calls := 0
		withFakeExecRun(t, func(cmd *exec.Cmd) error {
			calls++
			if calls == 1 {
				return nil // add succeeds
			}
			return errors.New("commit failed")
		})
		err := Commit(nil, "/repo", []string{"-A"}, "msg")
		testutils.ErrorIs(t, err, Error, "expected error to wrap gitutils.Error, got")
	})
}

func TestTag(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		var ran string
		withFakeExecRun(t, func(cmd *exec.Cmd) error {
			ran = strings.Join(cmd.Args, " ")
			return nil
		})
		if !testutils.NoError(t, Tag(nil, "/repo", "v1.2.0", "release message"), "unexpected error") {
			t.FailNow()
		}
		testutils.Assert(t, strings.HasSuffix(ran, "tag -s -m release message -- v1.2.0"),
			"unexpected command: %q", ran)
	})

	t.Run("propagates failure", func(t *testing.T) {
		withFakeExecRun(t, func(cmd *exec.Cmd) error {
			return errors.New("gpg signing failed")
		})
		err := Tag(nil, "/repo", "v1.2.0", "release message")
		testutils.ErrorIs(t, err, Error, "expected error to wrap gitutils.Error, got")
	})
}

func containsArg(cmd *exec.Cmd, arg string) bool {
	return slices.Contains(cmd.Args, arg)
}

func TestArgsEndOptions(t *testing.T) {
	t.Run("add", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) { return []byte(" M x\n"), nil })
		var added string
		withFakeExecRun(t, func(cmd *exec.Cmd) error {
			if cmd.Args[1] == "add" {
				added = strings.Join(cmd.Args[1:], " ")
			}
			return nil
		})
		if !testutils.NoError(t, Commit(nil, "/repo", []string{"-weird", "dir"}, "m")) {
			return
		}
		testutils.Equal(t, "add -- -weird dir", added)
	})

	t.Run("tag", func(t *testing.T) {
		var ran string
		withFakeExecRun(t, func(cmd *exec.Cmd) error {
			ran = strings.Join(cmd.Args[1:], " ")
			return nil
		})
		if !testutils.NoError(t, Tag(nil, "/repo", "-bogus", "msg")) {
			return
		}
		testutils.Equal(t, "tag -s -m msg -- -bogus", ran)
	})

	t.Run("ls-remote", func(t *testing.T) {
		var ran string
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			ran = strings.Join(cmd.Args[1:], " ")
			return nil, nil
		})
		_, err := CheckRemoteTagExists(nil, "/repo", "-origin", "-bogus")
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, "ls-remote --tags -- -origin -bogus", ran)
	})
}

func TestCheckTagExistsArgs(t *testing.T) {
	var ran string
	withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
		ran = strings.Join(cmd.Args[1:], " ")
		return nil, nil
	})
	ok, err := CheckTagExists(nil, "/repo", "-x")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, !ok, "-x should not exist")
	testutils.Equal(t, "tag -l -- -x", ran)
}

func TestCheckTagExistsRealGit(t *testing.T) {
	useRealGit(t)
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=n", "-c", "user.email=a@b", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			testutils.Assert(t, false, "git %v: %v: %s", args, err, out)
			t.FailNow()
		}
	}
	run("init", "-q")
	run("commit", "-q", "--allow-empty", "-m", "x")
	run("tag", "v1.0.0")

	ok, err := CheckTagExists(nil, dir, "-x")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, !ok, "-x should not exist")
	ok, err = CheckTagExists(nil, dir, "v1.0.0")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, ok, "v1.0.0 should exist")
}

func TestTagAndLsRemoteRealGit(t *testing.T) {
	useRealGit(t)
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=n", "-c", "user.email=a@b", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			testutils.Assert(t, false, "git %v: %v: %s", args, err, out)
			t.FailNow()
		}
	}
	run("init", "-q")
	run("commit", "-q", "--allow-empty", "-m", "x")
	run("tag", "-a", "-m", "m", "v1")

	ok, err := CheckRemoteTagExists(nil, dir, dir, "v1")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, ok, "expected v1 to be found via ls-remote")

	// An option-looking tag is a plain (invalid) tag name, not a git option.
	err = Tag(nil, dir, "--bogus", "m")
	if !testutils.Error(t, err) {
		return
	}
	testutils.Assert(t, !strings.Contains(err.Error(), "unknown option"), "tag treated as option: %v", err)
}

func TestCurrentBranchRealGit(t *testing.T) {
	realExec(t)
	t.Setenv("GIT_CEILING_DIRECTORIES", t.TempDir())

	t.Run("unborn branch", func(t *testing.T) {
		d := t.TempDir()
		gitIn(t, d, "init", "-q", "-b", "trunk", ".")
		got, err := CurrentBranch(nil, d)
		if !testutils.NoError(t, err, "unborn branch must resolve") {
			t.FailNow()
		}
		testutils.Equal(t, "trunk", got)
	})

	t.Run("detached HEAD", func(t *testing.T) {
		d := t.TempDir()
		gitIn(t, d, "init", "-q", "-b", "trunk", ".")
		gitIn(t, d, "-c", "user.name=a", "-c", "user.email=a@acme.test", "-c", "commit.gpgsign=false",
			"commit", "-q", "--allow-empty", "-m", "x")
		gitIn(t, d, "checkout", "-q", "--detach")
		got, err := CurrentBranch(nil, d)
		testutils.ErrorIs(t, err, Error, "expected error wrapping Error")
		testutils.Equal(t, "", got)
	})
}
