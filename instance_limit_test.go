// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package happy_test

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// With app.instance.max=1 and a running instance, an immediate command (the
// documented way to run status/control/hook commands beside a service) runs
// and can read app settings, addon settings and addon APIs, while a regular
// command is refused.
func TestInstanceMaxImmediateCommands(t *testing.T) {
	program := filepath.Join(t.TempDir(), "instancelimit")
	if out, err := exec.Command("go", "build", "-o", program, "./testdata/instancelimit").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	home := t.TempDir()
	env := append(os.Environ(), "HOME="+home,
		"XDG_CONFIG_HOME="+home+"/config", "XDG_CACHE_HOME="+home+"/cache",
		"XDG_STATE_HOME="+home+"/state", "XDG_DATA_HOME="+home+"/data")

	service := exec.Command(program)
	service.Env = env
	stderr, err := service.StderrPipe()
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.NoError(t, service.Start()) {
		return
	}
	timeout := time.AfterFunc(30*time.Second, func() { _ = service.Process.Kill() })
	defer timeout.Stop()
	defer func() {
		_ = service.Process.Signal(syscall.SIGTERM)
		_ = service.Wait()
	}()
	ready := make(chan struct{})
	go func() {
		lines := bufio.NewScanner(stderr)
		for lines.Scan() {
			if lines.Text() == "ready" {
				close(ready)
			}
		}
	}()
	select {
	case <-ready:
	case <-time.After(20 * time.Second):
		t.Fatal("instance did not become ready")
	}

	run := func(arg string) (string, error) {
		cmd := exec.Command(program, arg)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	out, err := run("status")
	testutils.NoError(t, err, "immediate command must run beside the instance: %s", out)
	testutils.Assert(t, strings.Contains(out, "status name=Instance limit greeting=hello api=api-ok"),
		"immediate command must read app and addon settings and the addon API, got %q", out)

	out, err = run("work")
	testutils.Error(t, err, "regular command must be refused at max=1")
	testutils.Assert(t, strings.Contains(out, "max instances reached") && !strings.Contains(out, "work done"),
		"expected refusal, got %q", out)
}
