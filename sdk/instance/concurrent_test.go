// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package instance

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/session"
)

func newSessID(t *testing.T, dir, id string, max uint) *session.Context {
	t.Helper()
	s := &testSettings{}
	if max > 0 {
		s.Max = settings.Uint(max)
	}
	sess, _, cleanup, err := session.CreateTestSession(s,
		options.NewOption("app.fs.path.pids", dir),
		options.NewOption("app.instance.id", id),
		options.NewOption("app.pid", fmt.Sprint(os.Getpid())),
	)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)
	return sess
}

// Concurrent New calls must never exceed app.instance.max.
func TestConcurrentNewEnforcesLimit(t *testing.T) {
	const workers = 16
	const max = 3
	dir := t.TempDir()

	sessions := make([]*session.Context, workers)
	for i := range sessions {
		sessions[i] = newSessID(t, dir, fmt.Sprintf("id%02d", i), max)
	}

	var (
		start sync.WaitGroup
		done  sync.WaitGroup
		ok    atomic.Int32
		mu    sync.Mutex
		insts []*Instance
	)
	start.Add(1)
	for _, sess := range sessions {
		done.Add(1)
		go func() {
			defer done.Done()
			start.Wait()
			inst, err := New(sess)
			if err != nil {
				return
			}
			ok.Add(1)
			mu.Lock()
			insts = append(insts, inst)
			mu.Unlock()
		}()
	}
	start.Done()
	done.Wait()

	testutils.Equal(t, int32(max), ok.Load(), "instances created")
	files, err := filepath.Glob(filepath.Join(dir, "instance-*.pid"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, max, len(files), "pid files on disk")

	for _, inst := range insts {
		testutils.NoError(t, inst.Dispose())
	}
	files, _ = filepath.Glob(filepath.Join(dir, "instance-*.pid"))
	testutils.Equal(t, 0, len(files), "pid files after release")
}
