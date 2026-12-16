// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

//go:build !windows

package exec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// alive reports whether pid is a running process; zombies awaiting reaping
// by init do not count.
func alive(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return false
	}
	if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil {
		if i := strings.LastIndexByte(string(b), ')'); i >= 0 && strings.HasPrefix(strings.TrimSpace(string(b)[i+1:]), "Z") {
			return false
		}
	}
	return true
}

func TestRunKillsCommandIgnoringTerm(t *testing.T) {
	started := time.Now()
	res, err := Run(t.Context(), Request{
		RepoDir: t.TempDir(),
		// The background sleep inherits the ignored SIGTERM and holds the
		// output pipe open; its pid is printed so the test can check it died.
		Command: []string{"sh", "-c", "trap '' TERM; sleep 30 & echo $!; wait"},
		Timeout: 300 * time.Millisecond,
	})
	elapsed := time.Since(started)
	if !testutils.ErrorIs(t, err, ErrTimeout) {
		return
	}
	if !testutils.Assert(t, elapsed <= 2*time.Second, "Run took %s, want well under 2s", elapsed) {
		return
	}
	pid, perr := strconv.Atoi(strings.TrimSpace(res.Output))
	if !testutils.NoError(t, perr, "grandchild pid not captured from %q", res.Output) {
		return
	}
	deadline := time.Now().Add(2 * time.Second)
	for alive(pid) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	stillAlive := alive(pid)
	if stillAlive {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	testutils.Assert(t, !stillAlive, "grandchild %d still running after timeout", pid)
}

func TestRunCancelKillsCommandIgnoringTerm(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	// Cancel once the grandchild has published its pid.
	go func() {
		for ctx.Err() == nil {
			if b, err := os.ReadFile(pidFile); err == nil && strings.HasSuffix(string(b), "\n") {
				cancel()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	_, err := Run(ctx, Request{
		RepoDir: dir,
		Command: []string{"sh", "-c", "trap '' TERM; sleep 30 & echo $! > pid; wait"},
		Timeout: time.Minute,
	})
	if !testutils.ErrorIs(t, err, context.Canceled) {
		return
	}
	testutils.Assert(t, !errors.Is(err, ErrTimeout), "cancellation reported as timeout")
	b, rerr := os.ReadFile(pidFile)
	if !testutils.NoError(t, rerr) {
		return
	}
	pid, perr := strconv.Atoi(strings.TrimSpace(string(b)))
	if !testutils.NoError(t, perr, "bad pid %q", b) {
		return
	}
	deadline := time.Now().Add(2 * time.Second)
	for alive(pid) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	stillAlive := alive(pid)
	if stillAlive {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	testutils.Assert(t, !stillAlive, "grandchild %d still running after cancel", pid)
}
