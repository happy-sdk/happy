// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"bytes"
	"os"
	"os/exec"
	"regexp"
	"testing"

	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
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
	testutils.Assert(t, newApp(&state{}) != nil, "newApp returned nil")
}

func TestCommandGates(t *testing.T) {
	s := &state{}
	for name, err := range map[string]error{
		"info":    s.disableInfo(nil),
		"lint":    s.checkLint(nil),
		"release": s.checkRelease(nil),
		"test":    s.checkTest(nil),
	} {
		testutils.ErrorIs(t, err, pipeline.Error, name)
	}

	ok := openedState(t, "linter:\n  enabled: true\nreleaser:\n  enabled: true\n")
	withGo(t, true)
	testutils.NoError(t, ok.disableInfo(nil), "info")
	testutils.NoError(t, ok.checkLint(nil), "lint")
	testutils.NoError(t, ok.checkRelease(nil), "release")
	testutils.NoError(t, ok.checkTest(nil), "test")

	off := openedState(t, "linter:\n  enabled: false\nreleaser:\n  enabled: false\n")
	testutils.ErrorIs(t, off.checkLint(nil), pipeline.Error, "lint disabled")
	testutils.ErrorIs(t, off.checkRelease(nil), pipeline.Error, "release disabled")
}

func TestRunInfoWithoutProject(t *testing.T) {
	testutils.ErrorIs(t, (&state{}).runInfo(nil, releaseArgs(t)), pipeline.ErrOpeningProject)
}

func TestMainProjectsLsRunsAPI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_CACHE_HOME", home)
	out := runMain(t, t.TempDir(), "projects", "ls")
	testutils.ContainsString(t, out, "no projects found")
}
