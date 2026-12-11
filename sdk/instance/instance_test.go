// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package instance

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/session"
)

type testSettings struct {
	Max settings.Uint `key:"app.instance.max" default:"0"`
}

func (s *testSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func newSess(t *testing.T, dir string, max uint) *session.Context {
	t.Helper()
	s := &testSettings{}
	if max > 0 {
		s.Max = settings.Uint(max)
	}
	sess, _, cleanup, err := session.CreateTestSession(s,
		options.NewOption("app.fs.path.pids", dir),
		options.NewOption("app.instance.id", "abc"),
		options.NewOption("app.pid", "1"),
	)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)
	return sess
}

func TestNewRemovesInvalidPidFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"instance-garbage.pid": "garbage",
		"instance-empty.pid":   "",
		"instance-space.pid":   "  \n",
		"instance-dead.pid":    "2147483646",
		"instance-trunc.pid":   "12x",
	}
	for n, c := range files {
		if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, n), []byte(c), 0644)) {
			t.FailNow()
		}
	}
	other := filepath.Join(dir, "other.txt")
	_ = os.WriteFile(other, []byte("x"), 0644)

	inst, err := New(newSess(t, dir, 1))
	if !testutils.NoError(t, err, "New") {
		t.FailNow()
	}
	for n := range files {
		_, err := os.Stat(filepath.Join(dir, n))
		testutils.Assert(t, os.IsNotExist(err), "%s should be removed, stat err=%v", n, err)
	}
	_, err = os.Stat(other)
	testutils.NoError(t, err, "unrelated file must stay")
	_, err = os.Stat(inst.pidfile)
	testutils.NoError(t, err, "own pid file missing")
	if !testutils.NoError(t, inst.Dispose()) {
		t.FailNow()
	}
	_, err = os.Stat(inst.pidfile)
	testutils.Assert(t, os.IsNotExist(err), "Dispose should remove pid file, err=%v", err)
}

func TestLivePidCountsTowardMax(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "instance-live.pid")
	if !testutils.NoError(t, os.WriteFile(live, []byte(fmt.Sprint(os.Getpid())), 0644)) {
		t.FailNow()
	}
	if _, err := New(newSess(t, dir, 1)); !testutils.Error(t, err, "expected max instances error") {
		t.FailNow()
	}
	_, err := os.Stat(live)
	testutils.NoError(t, err, "live pid file must be kept")
	inst, err := New(newSess(t, dir, 2))
	if !testutils.NoError(t, err, "New with max 2") {
		t.FailNow()
	}
	_ = inst.Dispose()
}

func TestNewIDUnique(t *testing.T) {
	seen := make(map[ID]struct{})
	for i := 0; i < 1000; i++ {
		id := NewID()
		if !testutils.Equal(t, 8, len(id), "unexpected id length %q", id) {
			t.FailNow()
		}
		_, ok := seen[id]
		if !testutils.Assert(t, !ok, "duplicate id %s at call %d", id, i) {
			t.FailNow()
		}
		seen[id] = struct{}{}
	}
}

// A service sandboxed without a writable state directory (or a short command
// run beside it) must still start when instances are not limited.
func TestNewWithoutUsablePidsDir(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing", "pids")
	inst, err := New(newSess(t, missing, 0))
	if !testutils.NoError(t, err, "missing pids dir, no limit") {
		return
	}
	testutils.NoError(t, inst.Dispose())

	readonly := t.TempDir()
	if !testutils.NoError(t, os.Chmod(readonly, 0o500)) {
		return
	}
	t.Cleanup(func() { _ = os.Chmod(readonly, 0o700) })
	if os.Geteuid() != 0 {
		inst, err = New(newSess(t, readonly, 0))
		if !testutils.NoError(t, err, "read-only pids dir, no limit") {
			return
		}
		testutils.NoError(t, inst.Dispose())
	}

	// The limit can not be enforced without pid files: refuse instead of
	// silently ignoring it.
	_, err = New(newSess(t, missing, 1))
	testutils.Error(t, err, "missing pids dir with a limit")
}
