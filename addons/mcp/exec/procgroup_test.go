// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

//go:build !windows

package exec

import (
	"context"
	"errors"
	"os"
	osexec "os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// alive reports whether pid is a running process; zombies awaiting reaping
// by their parent do not count. A process that is being reaped, or that
// disappears between the signal probe and the stat read, is gone, not running.
func alive(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return false
	}
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	i := strings.LastIndexByte(string(b), ')')
	if err != nil || i < 0 {
		// No usable /proc entry: the process was reaped just now (the
		// kernel drops the /proc entry slightly before the pid stops
		// answering signals), or this system has no /proc at all.
		_, perr := os.Stat("/proc/self")
		return perr != nil
	}
	// Z is a zombie awaiting its parent; X is the instant while it is reaped.
	state := strings.TrimSpace(string(b)[i+1:])
	return !strings.HasPrefix(state, "Z") && !strings.HasPrefix(state, "X")
}

// hasProc reports whether the system exposes process state under /proc.
func hasProc() bool {
	_, err := os.Stat("/proc/self")
	return err == nil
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

// A process that was reported gone must never be reported running again. The
// zombie's /proc entry vanishes when its parent reaps it, between the signal
// probe and the stat read.
func TestAliveNeverRevivesWhileReaping(t *testing.T) {
	for i := 0; i < 1000; i++ {
		cmd := osexec.Command("sleep", "30")
		if !testutils.NoError(t, cmd.Start()) {
			return
		}
		pid := cmd.Process.Pid
		_ = cmd.Process.Kill()
		done := make(chan struct{})
		reap := func() {
			go func() { _ = cmd.Wait(); close(done) }()
		}
		// Without /proc a zombie cannot be told from a running process, so
		// it only reads as gone once reaped: reap right away.
		if !hasProc() {
			reap()
		}
		deadline := time.Now().Add(10 * time.Second)
		for alive(pid) {
			if !testutils.Assert(t, time.Now().Before(deadline), "pid %d still running 10s after Kill (iteration %d)", pid, i) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				if hasProc() {
					reap()
				}
				<-done
				return
			}
			runtime.Gosched()
		}
		if hasProc() {
			reap()
		}
		for reaped := false; !reaped; {
			select {
			case <-done:
				reaped = true
			default:
			}
			if !testutils.Assert(t, !alive(pid), "pid %d reported running after it was reported gone (iteration %d)", pid, i) {
				<-done
				return
			}
		}
	}
}
