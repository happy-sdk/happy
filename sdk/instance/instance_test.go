// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package instance

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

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
	if err != nil {
		t.Fatal(err)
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
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0644); err != nil {
			t.Fatal(err)
		}
	}
	other := filepath.Join(dir, "other.txt")
	_ = os.WriteFile(other, []byte("x"), 0644)

	inst, err := New(newSess(t, dir, 1))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for n := range files {
		if _, err := os.Stat(filepath.Join(dir, n)); !os.IsNotExist(err) {
			t.Errorf("%s should be removed, stat err=%v", n, err)
		}
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("unrelated file must stay: %v", err)
	}
	if _, err := os.Stat(inst.pidfile); err != nil {
		t.Errorf("own pid file missing: %v", err)
	}
	if err := inst.Dispose(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(inst.pidfile); !os.IsNotExist(err) {
		t.Errorf("Dispose should remove pid file, err=%v", err)
	}
}

func TestLivePidCountsTowardMax(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "instance-live.pid")
	if err := os.WriteFile(live, []byte(fmt.Sprint(os.Getpid())), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := New(newSess(t, dir, 1)); err == nil {
		t.Fatal("expected max instances error")
	}
	if _, err := os.Stat(live); err != nil {
		t.Errorf("live pid file must be kept: %v", err)
	}
	inst, err := New(newSess(t, dir, 2))
	if err != nil {
		t.Fatalf("New with max 2: %v", err)
	}
	_ = inst.Dispose()
}

func TestNewIDUnique(t *testing.T) {
	seen := make(map[ID]struct{})
	for i := 0; i < 1000; i++ {
		id := NewID()
		if len(id) != 8 {
			t.Fatalf("unexpected id length %q", id)
		}
		if _, ok := seen[id]; ok {
			t.Fatalf("duplicate id %s at call %d", id, i)
		}
		seen[id] = struct{}{}
	}
}
