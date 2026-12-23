// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package workspace_test

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/addons/workspace"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/session"
)

// runBinary runs a binary made of the workspace addon built from cnf with
// args, in a temporary home, and returns what it printed to stdout and its
// exit code.
func runBinary(t *testing.T, cnf workspace.Config, args ...string) (string, int) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	t.Setenv("XDG_CACHE_HOME", home+"/cache")
	t.Setenv("XDG_STATE_HOME", home+"/state")
	t.Setenv("XDG_DATA_HOME", home+"/data")
	t.Setenv("HAPPY_SDK_WORKSPACE", "")
	t.Setenv("HAPPY_WORKSPACE", "")

	wa, err := workspace.New(cnf)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	prev := os.Args
	os.Args = append([]string{"examplectl"}, args...)
	t.Cleanup(func() { os.Args = prev })

	exit := 0
	m := happy.New(&happy.Settings{Name: "Examplectl", Slug: "examplectl"})
	m.WithAddons(wa.Addon())
	m.WithExitAction(func(_ *session.Context, code int) error {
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
		m.Run()
	}()
	_ = w.Close()
	return <-done, exit
}

func markerExists(t *testing.T, root, name string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(root, name))
	return err == nil
}

func TestWorkspaceCommandOnByDefault(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	out, exit := runBinary(t, workspace.Config{}, "workspace", "init", "--yes", root)
	testutils.Equal(t, 0, exit, out)
	testutils.Assert(t, markerExists(t, root, workspace.DefaultMarker), "marker not written")
}

func TestWorkspaceCommandDisabled(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	_, _ = runBinary(t, workspace.Config{DisableWorkspaceCommand: true}, "workspace", "init", "--yes", root)
	testutils.Assert(t, !markerExists(t, root, workspace.DefaultMarker), "marker must not be written")
}

func TestTopLevelInitOffByDefault(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	_, _ = runBinary(t, workspace.Config{}, "init", "--yes", root)
	testutils.Assert(t, !markerExists(t, root, workspace.DefaultMarker), "marker must not be written")
}

func TestTopLevelInitMatchesWorkspaceInit(t *testing.T) {
	cnf := workspace.Config{
		Settings:       workspace.Settings{Marker: ".acme-workspace.yaml"},
		InitAtTopLevel: true,
	}
	flags := []string{"--yes", "--org", "acme", "--remote", "git@example.com:acme/{repo}.git", "--repos", "one,two", "--no-entrypoint"}

	top := filepath.Join(t.TempDir(), "ws")
	out, exit := runBinary(t, cnf, append(append([]string{"init"}, flags...), top)...)
	testutils.Equal(t, 0, exit, out)

	sub := filepath.Join(t.TempDir(), "ws")
	out, exit = runBinary(t, cnf, append(append([]string{"workspace", "init"}, flags...), sub)...)
	testutils.Equal(t, 0, exit, out)

	a, err := os.ReadFile(filepath.Join(top, ".acme-workspace.yaml"))
	if !testutils.NoError(t, err) {
		return
	}
	b, err := os.ReadFile(filepath.Join(sub, ".acme-workspace.yaml"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, string(b), string(a))
	testutils.Assert(t, !markerExists(t, top, workspace.DefaultMarker), "default marker name must not be used")
}

func TestProjectsListUsesTheProjectFileName(t *testing.T) {
	cnf := workspace.Config{Settings: workspace.Settings{ProjectFile: ".acme.yaml"}}

	// A directory with only the default file name is not a project.
	other := t.TempDir()
	if !testutils.NoError(t, os.WriteFile(filepath.Join(other, workspace.DefaultProjectFile), []byte("version: v1.0.0\n"), 0o600)) {
		return
	}
	t.Chdir(other)
	out, exit := runBinary(t, cnf, "projects", "ls", "--fresh")
	testutils.Equal(t, 0, exit, out)
	testutils.ContainsString(t, out, "no projects found")

	mine := t.TempDir()
	if !testutils.NoError(t, os.WriteFile(filepath.Join(mine, ".acme.yaml"), []byte("version: v1.0.0\n"), 0o600)) {
		return
	}
	t.Chdir(mine)
	out, exit = runBinary(t, cnf, "projects", "ls", "--fresh")
	testutils.Equal(t, 0, exit, out)
	testutils.ContainsString(t, out, filepath.Base(mine))
}

func TestProjectsCommandDisabled(t *testing.T) {
	t.Chdir(t.TempDir())
	out, _ := runBinary(t, workspace.Config{DisableProjectsCommand: true}, "projects", "ls")
	testutils.Assert(t, !strings.Contains(out, "no projects found"), "the command must not run: %s", out)

	t.Chdir(t.TempDir())
	out, exit := runBinary(t, workspace.Config{}, "projects", "ls")
	testutils.Equal(t, 0, exit, out)
	testutils.ContainsString(t, out, "no projects found")
}

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestInitEmptyDirWritesMarker(t *testing.T) {
	root := t.TempDir()
	out, exit := runBinary(t, workspace.Config{}, "workspace", "init", "--yes", root)
	testutils.Equal(t, 0, exit, out)
	testutils.Assert(t, markerExists(t, root, workspace.DefaultMarker), "marker not written")
}

func TestInitRefusesNonEmptyDir(t *testing.T) {
	root := t.TempDir()
	// A hidden entry counts as content.
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); !testutils.NoError(t, err) {
		t.FailNow()
	}
	before := listDir(t, root)
	out, exit := runBinary(t, workspace.Config{}, "workspace", "init", "--yes", root)
	testutils.Assert(t, exit != 0, "exit must be non-zero: %s", out)
	testutils.Assert(t, slices.Equal(before, listDir(t, root)), "directory changed: %v", listDir(t, root))
	testutils.Assert(t, !markerExists(t, root, workspace.DefaultMarker), "marker must not be written")
}

func TestInitAllowNonEmpty(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o600); !testutils.NoError(t, err) {
		t.FailNow()
	}
	out, exit := runBinary(t, workspace.Config{AllowNonEmptyInit: true}, "workspace", "init", "--yes", root)
	testutils.Equal(t, 0, exit, out)
	testutils.Assert(t, markerExists(t, root, workspace.DefaultMarker), "marker not written")
}
