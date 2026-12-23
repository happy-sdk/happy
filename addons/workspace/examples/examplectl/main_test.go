// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/addons/workspace"
	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/session"
)

// run runs examplectl with args in dir, in a temporary home, and returns what
// it printed to stdout and its exit code. It uses the public API only.
func run(t *testing.T, dir string, args ...string) (string, int) {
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
	a, err := newApp()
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

func write(t *testing.T, path, body string) {
	t.Helper()
	if !testutils.NoError(t, os.WriteFile(path, []byte(body), 0o600)) {
		t.FailNow()
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestInitWritesMarkerWithExtensionKeys(t *testing.T) {
	root := t.TempDir()
	out, exit := run(t, root, "workspace", "init", "--yes", "--no-entrypoint")
	testutils.Equal(t, 0, exit, out)

	data, err := os.ReadFile(filepath.Join(root, ".acme-workspace.yaml"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.ContainsString(t, string(data), "team:")
	testutils.ContainsString(t, string(data), "channel: general")
	testutils.Assert(t, !exists(filepath.Join(root, workspace.DefaultMarker)), "default marker name must not be used")

	// The marker loads again, with the section.
	out, exit = run(t, root, "workspace", "info")
	testutils.Equal(t, 0, exit, out)
}

func TestInitRefusesNonEmptyDirectory(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "notes.txt"), "mine")
	out, exit := run(t, root, "workspace", "init", "--yes")
	testutils.Assert(t, exit != 0, "init must fail, output: %s", out)
	testutils.Assert(t, !exists(filepath.Join(root, ".acme-workspace.yaml")), "no marker may be written")
	entries, err := os.ReadDir(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Len(t, entries, 1)
}

func TestMarkerWithUnknownKeyIsRefused(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".acme-workspace.yaml"), "version: \"1\"\nmystery: 1\n")
	out, exit := run(t, root, "workspace", "info")
	testutils.Assert(t, exit != 0, "info must fail, output: %s", out)
}

func TestProjectFile(t *testing.T) {
	t.Run("known keys", func(t *testing.T) {
		dir := t.TempDir()
		write(t, filepath.Join(dir, ".acme.yaml"), "version: v1.0.0\nservice:\n  region: south\n")
		out, exit := run(t, dir, "show")
		testutils.Equal(t, 0, exit, out)
		testutils.ContainsString(t, out, "region:   south")
		testutils.ContainsString(t, out, "replicas: 1")
	})
	t.Run("unknown key", func(t *testing.T) {
		dir := t.TempDir()
		write(t, filepath.Join(dir, ".acme.yaml"), "version: v1.0.0\nmystery: 1\n")
		out, exit := run(t, dir, "show")
		testutils.Assert(t, exit != 0, "show must fail, output: %s", out)
	})
	t.Run("unknown key in the section", func(t *testing.T) {
		dir := t.TempDir()
		write(t, filepath.Join(dir, ".acme.yaml"), "version: v1.0.0\nservice:\n  mystery: 1\n")
		out, exit := run(t, dir, "show")
		testutils.Assert(t, exit != 0, "show must fail, output: %s", out)
	})
}

func TestFileOfAnotherNameIsNotRecognised(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, workspace.DefaultMarker), "version: \"1\"\n")
	write(t, filepath.Join(dir, workspace.DefaultProjectFile), "version: v1.0.0\n")
	out, exit := run(t, dir, "workspace", "info")
	testutils.Assert(t, exit != 0, "info must fail, output: %s", out)
	out, exit = run(t, dir, "show")
	testutils.Assert(t, exit != 0, "show must fail, output: %s", out)
}

// clash takes a key of happy's own.
type clash struct{ key string }

func (c *clash) Key() string                             { return c.key }
func (c *clash) Blueprint() (*settings.Blueprint, error) { return settings.New(c) }

func TestExtensionRedefiningAHappyKeyIsAnError(t *testing.T) {
	for name, cnf := range map[string]workspace.Config{
		"workspace file": {WorkspaceExtensions: []wsfile.Extension{&clash{key: "layout"}}},
		"project file":   {ProjectExtensions: []wsfile.Extension{&clash{key: "ignore"}}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := workspace.New(cnf)
			if testutils.Error(t, err) {
				key := "layout"
				if name == "project file" {
					key = "ignore"
				}
				testutils.ContainsString(t, err.Error(), `"`+key+`"`)
			}
		})
	}
}

func TestInitHelpListsFlags(t *testing.T) {
	out, exit := run(t, t.TempDir(), "workspace", "init", "--help")
	testutils.Equal(t, 0, exit, "exit code")
	testutils.ContainsString(t, out, "--yes")
	testutils.ContainsString(t, out, "--repos")
}
