// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

//go:build !windows

package exec

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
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
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("got %v, want ErrTimeout", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("Run took %s, want well under 2s", elapsed)
	}
	pid, perr := strconv.Atoi(strings.TrimSpace(res.Output))
	if perr != nil {
		t.Fatalf("grandchild pid not captured from %q: %v", res.Output, perr)
	}
	deadline := time.Now().Add(2 * time.Second)
	for alive(pid) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if alive(pid) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Fatalf("grandchild %d still running after timeout", pid)
	}
}
