// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package instance

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestNewNilSession(t *testing.T) {
	inst, err := New(nil)
	testutils.ErrorIs(t, err, Error)
	testutils.Assert(t, inst == nil, "instance must be nil")
}

func TestNewMissingPidsDirWithLimit(t *testing.T) {
	_, err := New(newSess(t, filepath.Join(t.TempDir(), "nope"), 1))
	if !testutils.ErrorIs(t, err, Error) {
		return
	}
	testutils.Assert(t, strings.Contains(err.Error(), "not found"), "got %v", err)
}

func TestNewPidsDirIsAFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	if !testutils.NoError(t, os.WriteFile(f, nil, 0o644)) {
		return
	}
	_, err := New(newSess(t, f, 0))
	if !testutils.ErrorIs(t, err, Error) {
		return
	}
	testutils.Assert(t, strings.Contains(err.Error(), "read pids"), "got %v", err)
}

func TestNewMaxReachedKeepsOtherInstances(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "instance-live.pid")
	if !testutils.NoError(t, os.WriteFile(live, []byte(strconv.Itoa(os.Getpid())), 0o644)) {
		return
	}
	inst, err := New(newSess(t, dir, 1))
	testutils.ErrorIs(t, err, Error)
	testutils.Assert(t, inst == nil, "no instance when limit reached")
	if err != nil {
		testutils.Assert(t, strings.Contains(err.Error(), "max instances"), "got %v", err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "instance-*.pid"))
	testutils.Equal(t, 1, len(files), "no pid file for the refused instance")
}

func TestNewIgnoresDirectoriesAndForeignFiles(t *testing.T) {
	dir := t.TempDir()
	if !testutils.NoError(t, os.Mkdir(filepath.Join(dir, "instance-dir.pid"), 0o755)) {
		return
	}
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, "notes.pid"), []byte("x"), 0o644)) {
		return
	}
	inst, err := New(newSess(t, dir, 1))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, inst.Dispose())
}

func TestPidFileHoldsPid(t *testing.T) {
	dir := t.TempDir()
	inst, err := New(newSess(t, dir, 1))
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { testutils.NoError(t, inst.Dispose()) }()
	data, err := os.ReadFile(filepath.Join(dir, "instance-abc.pid"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "1", string(data))
	testutils.Equal(t, "abc", inst.id.String())
}

// pid 1 exists but belongs to another user for an unprivileged process; it
// must count as running, not be removed as stale.
func TestForeignProcessPidIsKept(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("signalling pid 1 succeeds as root")
	}
	dir := t.TempDir()
	foreign := filepath.Join(dir, "instance-init.pid")
	if !testutils.NoError(t, os.WriteFile(foreign, []byte("1"), 0o644)) {
		return
	}
	_, err := New(newSess(t, dir, 1))
	testutils.Error(t, err, "foreign live pid counts toward the limit")
	_, statErr := os.Stat(foreign)
	testutils.NoError(t, statErr, "foreign pid file must stay")
}

func TestUnreadablePidFileFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permissions are not enforced for root")
	}
	dir := t.TempDir()
	f := filepath.Join(dir, "instance-locked.pid")
	if !testutils.NoError(t, os.WriteFile(f, []byte("1"), 0o000)) {
		return
	}
	_, err := New(newSess(t, dir, 1))
	testutils.ErrorIs(t, err, Error)
}

func TestWriteFailureWithLimitIsAnError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permissions are not enforced for root")
	}
	dir := t.TempDir()
	if !testutils.NoError(t, os.Chmod(dir, 0o500)) {
		return
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	_, err := New(newSess(t, dir, 2))
	if !testutils.ErrorIs(t, err, Error) {
		return
	}
	testutils.Assert(t, strings.Contains(err.Error(), "PID file"), "got %v", err)
}

func TestDisposeIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	inst, err := New(newSess(t, dir, 1))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, inst.Dispose())
	testutils.NoError(t, inst.Dispose(), "second Dispose")
	// The slot is free again.
	again, err := New(newSess(t, dir, 1))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, again.Dispose())
}

func TestDisposeUntrackedInstance(t *testing.T) {
	inst, err := New(newSess(t, filepath.Join(t.TempDir(), "missing"), 0))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "", inst.pidfile)
	testutils.NoError(t, inst.Dispose())
}

func TestDisposeCannotRemove(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permissions are not enforced for root")
	}
	dir := t.TempDir()
	inst, err := New(newSess(t, dir, 1))
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.NoError(t, os.Chmod(dir, 0o500)) {
		return
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	testutils.Error(t, inst.Dispose(), "pid file in read-only dir")
}

func TestTruncate(t *testing.T) {
	testutils.Equal(t, "abc", truncate("abc", 3))
	testutils.Equal(t, "ab", truncate("abc", 2))
	testutils.Equal(t, "äö", truncate("äöü", 2), "cuts on runes, not bytes")
}

func TestInvalidPidContentIsTruncatedInLogAndRemoved(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "instance-long.pid")
	if !testutils.NoError(t, os.WriteFile(f, []byte(strings.Repeat("x", 100)), 0o644)) {
		return
	}
	inst, err := New(newSess(t, dir, 1))
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { testutils.NoError(t, inst.Dispose()) }()
	_, statErr := os.Stat(f)
	testutils.Assert(t, os.IsNotExist(statErr), "invalid pid file stays: %v", statErr)
}

func TestRemoveStale(t *testing.T) {
	testutils.NoError(t, removeStale(filepath.Join(t.TempDir(), "gone")), "missing file")

	dir := t.TempDir()
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, "child"), nil, 0o644)) {
		return
	}
	testutils.Error(t, removeStale(dir), "non-empty directory can not be removed")
}
