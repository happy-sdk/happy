// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

const runMainEnv = "HAPPYCTL_TEST_RUN_MAIN"

// TestMain lets tests run the real main() in a child process, without a terminal.
func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// runMain runs main() with args in dir and returns its combined output.
func runMain(t *testing.T, dir string, args ...string) string {
	t.Helper()
	exe, err := os.Executable()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), runMainEnv+"=1")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	_ = cmd.Run() // a non-zero exit is asserted through the output
	return ansi.ReplaceAllString(out.String(), "")
}

func TestMainRegistersCommandsAndFlags(t *testing.T) {
	out := runMain(t, t.TempDir(), "--help")
	for _, name := range []string{
		"projects", "config", "info", "lint", "release", "test", // happyctl
		"l10n", "mcp", "workspace", // addons
	} {
		re := regexp.MustCompile(`(?m)^\s+` + name + `\s{2,}\S`)
		testutils.Assert(t, re.MatchString(out), "command %q not registered, help:\n%s", name, out)
	}
	testutils.ContainsString(t, out, "--wd")
	testutils.ContainsString(t, out, "Working directory")
}

func TestMainRejectsInvalidWd(t *testing.T) {
	out := runMain(t, t.TempDir(), "--wd=/nonexistent/happyctl-test", "config", "ls")
	testutils.ContainsString(t, out, "invalid --wd")
}

func TestConfigDisableKeysExist(t *testing.T) {
	bp, err := appSettings().Blueprint()
	if !testutils.NoError(t, err) {
		return
	}
	// Keys that are options, not settings.
	options := map[string]bool{"app.firstrun": true, "app.is_devel": true, "app.main.exec.x": true}
	keys := configCommandConfig().DisableKeys
	testutils.Assert(t, len(keys) > 0, "no disabled keys")
	seen := map[string]bool{}
	for _, key := range keys {
		testutils.Assert(t, !seen[key], "duplicate key %s", key)
		seen[key] = true
		if options[key] {
			continue
		}
		_, err := bp.GetSpec(key)
		testutils.NoError(t, err, "disabled key %q is not a setting", key)
	}
	for key := range options {
		testutils.Assert(t, seen[key], "option %s not disabled", key)
	}
}

func TestNewAppDoesNotRun(t *testing.T) {
	testutils.Assert(t, newApp() != nil, "newApp returned nil")
}

// isolateUserDirs points every user config, cache and home directory at a
// temporary directory, on all supported operating systems.
func isolateUserDirs(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{
		"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME",
		"USERPROFILE", "APPDATA", "LOCALAPPDATA",
	} {
		t.Setenv(name, home)
	}
}

func TestMainProjectsLsRunsAPI(t *testing.T) {
	isolateUserDirs(t)
	out := runMain(t, t.TempDir(), "projects", "ls")
	testutils.ContainsString(t, out, "no projects found")
}

// happyctl turns a directory of existing checkouts into a workspace, so
// workspace init must accept a non-empty directory.
func TestMainWorkspaceInitAcceptsNonEmptyDir(t *testing.T) {
	isolateUserDirs(t)
	dir := t.TempDir()
	existing := filepath.Join(dir, "f")
	if !testutils.NoError(t, os.WriteFile(existing, []byte("keep"), 0o600)) {
		return
	}
	out := runMain(t, dir, "workspace", "init", "--yes", "--no-entrypoint")
	_, err := os.Stat(filepath.Join(dir, ".happy-workspace.yaml"))
	testutils.NoError(t, err, "marker not written, output:\n%s", out)
	data, err := os.ReadFile(existing)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "keep", string(data))
}
