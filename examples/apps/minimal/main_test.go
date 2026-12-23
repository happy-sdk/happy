// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// TestHelp builds the example and checks that the built-in global flags work.
func TestHelp(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "minimal")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	if !testutils.NoError(t, err, string(out)) {
		return
	}

	home := t.TempDir()
	cmd := exec.Command(bin, "--help")
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"USERPROFILE="+home,
		"APPDATA="+filepath.Join(home, "appdata"),
		"LOCALAPPDATA="+filepath.Join(home, "localappdata"),
		"XDG_CONFIG_HOME="+filepath.Join(home, "config"),
		"XDG_CACHE_HOME="+filepath.Join(home, "cache"),
		"XDG_STATE_HOME="+filepath.Join(home, "state"),
		"XDG_DATA_HOME="+filepath.Join(home, "data"),
	)
	out, err = cmd.CombinedOutput()
	testutils.NoError(t, err, string(out))
	testutils.Assert(t, cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 0, "exit status %v", cmd.ProcessState)
	testutils.Assert(t, strings.Contains(strings.ToLower(string(out)), "minimal"), "output lacks app name: %s", out)
}
