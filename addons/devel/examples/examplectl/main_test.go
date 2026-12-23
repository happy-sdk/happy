// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/happy-sdk/happy/addons/devel"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/session"
)

// run runs examplectl built with cnf and args in dir, in a temporary home, and
// returns what it printed to stdout and its exit code. It uses the public API
// of both addons only. Nothing it runs releases, lints or tests anything.
func run(t *testing.T, cnf devel.Config, dir string, args ...string) (string, int) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("HAPPY_SDK_WORKSPACE", "")
	t.Setenv("HAPPY_WORKSPACE", "")
	t.Chdir(dir)

	prev := os.Args
	os.Args = append([]string{"examplectl"}, args...)
	t.Cleanup(func() { os.Args = prev })

	// The application reads the arguments when it is created.
	a, err := newApp(cnf)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	exit := 0
	a.WithExitAction(func(_ *session.Context, code int) error {
		exit = code
		return nil
	})

	r, w, err := os.Pipe()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	old := os.Stdout
	os.Stdout = w
	func() {
		defer func() { os.Stdout = old }()
		a.Run()
	}()
	_ = w.Close()
	return <-done, exit
}

func writeProjectFile(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, ".acme.yaml"), []byte(body), 0o600)) {
		t.FailNow()
	}
	return dir
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// hasCommand reports whether the help output lists a command by name. A
// command that is disabled, because there is no project, is listed too.
func hasCommand(out, name string) bool {
	out = ansi.ReplaceAllString(out, "")
	return regexp.MustCompile(`(?m)^\s+` + name + `\s`).MatchString(out)
}

func TestHelpShowsTheCommandsOfBothAddons(t *testing.T) {
	out, exit := run(t, devel.Config{}, t.TempDir(), "--help")
	testutils.Equal(t, 0, exit, out)
	for _, name := range []string{"workspace", "projects", "info", "lint", "release", "test"} {
		testutils.Assert(t, hasCommand(out, name), "command %q missing from the help:\n%s", name, out)
	}
}

func TestReleaseSwitchedOff(t *testing.T) {
	cnf := devel.Config{NoRelease: true}
	out, exit := run(t, cnf, t.TempDir(), "--help")
	testutils.Equal(t, 0, exit, out)
	testutils.Assert(t, !hasCommand(out, "release"), "release must not be listed:\n%s", out)
	for _, name := range []string{"info", "lint", "test"} {
		testutils.Assert(t, hasCommand(out, name), "command %q missing from the help:\n%s", name, out)
	}

	// The section goes with the command: the key is refused, and named.
	dir := writeProjectFile(t, "version: v1.0.0\nreleaser:\n  enabled: true\n")
	out, exit = run(t, cnf, dir, "info")
	testutils.Assert(t, exit != 0, "info must fail, output: %s", out)
	testutils.ContainsString(t, out, "releaser")
}

func TestProjectFileAcceptsTheKeysOfTheFeatures(t *testing.T) {
	dir := writeProjectFile(t, `version: v1.0.0
releaser:
  enabled: true
  bump:
    kind: minor
    strategy: hundred
tests:
  enabled: true
linter:
  enabled: true
changelog:
  disabled: true
deps:
  go:
    latest:
      - example.com/acme/lib
`)
	out, exit := run(t, devel.Config{}, dir, "info")
	testutils.Equal(t, 0, exit, out)
}

func TestProjectFileRefusesUnknownKeys(t *testing.T) {
	dir := writeProjectFile(t, "version: v1.0.0\nmystery: 1\n")
	out, exit := run(t, devel.Config{}, dir, "info")
	testutils.Assert(t, exit != 0, "info must fail, output: %s", out)
	testutils.ContainsString(t, out, "mystery")
}
