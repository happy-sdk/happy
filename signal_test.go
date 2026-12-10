// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package happy_test

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A real program: under go test happy does not call os.Exit, so a test binary
// cannot show the exit code.
func TestStopBySignal(t *testing.T) {
	program := filepath.Join(t.TempDir(), "signalled")
	if out, err := exec.Command("go", "build", "-o", program, "./testdata/signalled").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for mode, want := range map[string]struct {
		code int
		hook string
	}{
		"waiting": {0, "hook: success"},
		"busy":    {1, "hook: failure"},
	} {
		for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
			t.Run(mode+" "+sig.String(), func(t *testing.T) {
				home := t.TempDir()
				cmd := exec.Command(program)
				cmd.Env = append(os.Environ(), "SIGNALLED_APP="+mode, "HOME="+home,
					"XDG_CONFIG_HOME="+home+"/config", "XDG_CACHE_HOME="+home+"/cache",
					"XDG_STATE_HOME="+home+"/state", "XDG_DATA_HOME="+home+"/data")
				stderr, err := cmd.StderrPipe()
				if err != nil {
					t.Fatal(err)
				}
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				timeout := time.AfterFunc(20*time.Second, func() { _ = cmd.Process.Kill() })
				defer timeout.Stop()

				var hooks []string
				for lines := bufio.NewScanner(stderr); lines.Scan(); {
					switch line := lines.Text(); {
					case line == "ready":
						if err := cmd.Process.Signal(sig); err != nil {
							t.Error(err)
						}
					case strings.HasPrefix(line, "hook: "):
						hooks = append(hooks, line)
					}
				}
				var exit *exec.ExitError
				code := 0
				if err := cmd.Wait(); errors.As(err, &exit) {
					code = exit.ExitCode()
				} else if err != nil {
					t.Fatal(err)
				}
				if got := strings.Join(hooks, ", "); code != want.code || got != want.hook {
					t.Errorf("exit %d, hooks %q; want exit %d, %q", code, got, want.code, want.hook)
				}
			})
		}
	}
}
