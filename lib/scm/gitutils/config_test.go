// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gitutils

import (
	"errors"
	"os/exec"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestConfigBlueprint(t *testing.T) {
	c := &Config{}
	bp, err := c.Blueprint()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NotNil(t, bp, "expected a non-nil blueprint")
}

func TestLoadConfig(t *testing.T) {
	t.Run("happy path", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			switch {
			case containsArg(cmd, "user.name"):
				return []byte("Jane Doe\n"), nil
			case containsArg(cmd, "user.email"):
				return []byte("jane@example.com\n"), nil
			case containsArg(cmd, "--show-current"):
				return []byte("main\n"), nil
			case containsArg(cmd, "@{u}"):
				return []byte("origin/main\n"), nil
			case containsArg(cmd, "branch.main.remote"):
				return []byte("origin\n"), nil
			case containsArg(cmd, "remote.origin.url"):
				return []byte("git@github.com:happy-sdk/happy.git\n"), nil
			}
			testutils.Assert(t, false, "unexpected command: %v", cmd.Args)
			t.FailNow()
			return nil, nil
		})

		cnf, err := LoadConfig(nil, "/repo")
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, "Jane Doe", string(cnf.CommitterName), "committer name")
		testutils.Equal(t, "Jane Doe", string(cnf.AuthorName), "author name")
		testutils.Equal(t, "jane@example.com", string(cnf.CommitterEmail), "committer email")
		testutils.Equal(t, "jane@example.com", string(cnf.AuthorEmail), "author email")
		testutils.Equal(t, "main", string(cnf.Branch), "branch")
		testutils.Equal(t, "origin", string(cnf.RemoteName), "remote name")
		testutils.Equal(t, "git@github.com:happy-sdk/happy.git", string(cnf.RemoteURL), "remote url")
	})

	t.Run("degrades independently when identity is unavailable", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			switch {
			case containsArg(cmd, "user.name"), containsArg(cmd, "user.email"):
				return nil, errors.New("no such config key")
			case containsArg(cmd, "--show-current"):
				return []byte("main\n"), nil
			case containsArg(cmd, "@{u}"):
				return []byte("origin/main\n"), nil
			case containsArg(cmd, "branch.main.remote"):
				return []byte("origin\n"), nil
			case containsArg(cmd, "remote.origin.url"):
				return []byte("git@github.com:happy-sdk/happy.git\n"), nil
			}
			testutils.Assert(t, false, "unexpected command: %v", cmd.Args)
			t.FailNow()
			return nil, nil
		})

		cnf, err := LoadConfig(nil, "/repo")
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, "", string(cnf.CommitterName), "committer name")
		testutils.Equal(t, "", string(cnf.CommitterEmail), "committer email")
		testutils.Equal(t, "main", string(cnf.Branch), "branch should still be discovered")
	})

	t.Run("degrades independently when there is no remote", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			switch {
			case containsArg(cmd, "user.name"):
				return []byte("Jane Doe\n"), nil
			case containsArg(cmd, "user.email"):
				return []byte("jane@example.com\n"), nil
			case containsArg(cmd, "--show-current"):
				return []byte("main\n"), nil
			case containsArg(cmd, "@{u}"):
				return nil, errors.New("no upstream configured")
			}
			testutils.Assert(t, false, "unexpected command: %v", cmd.Args)
			t.FailNow()
			return nil, nil
		})

		cnf, err := LoadConfig(nil, "/repo")
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, "Jane Doe", string(cnf.CommitterName), "committer identity should still be discovered")
		testutils.Equal(t, "", string(cnf.RemoteName), "remote name")
		testutils.Equal(t, "", string(cnf.RemoteURL), "remote url")
	})

	for _, tc := range []struct {
		name, missing, wantName, wantEmail string
	}{
		{"keeps name when email is missing", "user.email", "Jane Doe", ""},
		{"keeps email when name is missing", "user.name", "", "jane@example.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
				switch {
				case containsArg(cmd, tc.missing):
					return nil, errors.New("no such config key")
				case containsArg(cmd, "user.name"):
					return []byte("Jane Doe\n"), nil
				case containsArg(cmd, "user.email"):
					return []byte("jane@example.com\n"), nil
				}
				return nil, errors.New("unavailable")
			})
			cnf, err := LoadConfig(nil, "/repo")
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, tc.wantName, string(cnf.CommitterName), "committer name")
			testutils.Equal(t, tc.wantName, string(cnf.AuthorName), "author name")
			testutils.Equal(t, tc.wantEmail, string(cnf.CommitterEmail), "committer email")
			testutils.Equal(t, tc.wantEmail, string(cnf.AuthorEmail), "author email")
		})
	}

	t.Run("no-op when git is not installed", func(t *testing.T) {
		withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
			testutils.Assert(t, false, "expected no exec calls when git isn't on PATH")
			t.FailNow()
			return nil, nil
		})
		t.Setenv("PATH", "")

		cnf, err := LoadConfig(nil, "/repo")
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Assert(t, cnf == (Config{}), "expected a zero-value Config, got %+v", cnf)
	})
}
