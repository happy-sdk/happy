// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gitutils

import (
	"errors"
	"os/exec"
	"testing"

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
	if err == nil {
		t.Fatal("expected error committing in a non-repository")
	}
	if !errors.Is(err, Error) {
		t.Errorf("expected error wrapping Error, got %v", err)
	}
}

func TestCheckHelpersReturnErrors(t *testing.T) {
	boom := errors.New("boom")
	withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) { return nil, boom })

	if _, err := CheckDirty(nil, "/r", "."); !errors.Is(err, Error) || !errors.Is(err, boom) {
		t.Errorf("CheckDirty: want error wrapping Error and cause, got %v", err)
	}
	if _, err := CheckTagExists(nil, "/r", "v1"); !errors.Is(err, Error) || !errors.Is(err, boom) {
		t.Errorf("CheckTagExists: got %v", err)
	}
	if _, err := CheckRemoteTagExists(nil, "/r", "origin", "v1"); !errors.Is(err, Error) || !errors.Is(err, boom) {
		t.Errorf("CheckRemoteTagExists: got %v", err)
	}
	// Legacy bool wrappers keep reporting false on error.
	if Dirty(nil, "/r", ".") || TagExists(nil, "/r", "v1") || RemoteTagExists(nil, "/r", "origin", "v1") {
		t.Error("bool wrappers must report false on error")
	}
}

func TestCheckHelpersSuccess(t *testing.T) {
	withFakeExecRaw(t, func(cmd *exec.Cmd) ([]byte, error) {
		if cmd.Args[1] == "status" {
			return []byte(" M a\n"), nil
		}
		return []byte("v1\n"), nil
	})
	if d, err := CheckDirty(nil, "/r", "."); err != nil || !d {
		t.Errorf("CheckDirty = %v, %v", d, err)
	}
	if ok, err := CheckTagExists(nil, "/r", "v1"); err != nil || !ok {
		t.Errorf("CheckTagExists = %v, %v", ok, err)
	}
	if ok, err := CheckTagExists(nil, "/r", "v2"); err != nil || ok {
		t.Errorf("CheckTagExists v2 = %v, %v", ok, err)
	}
}
