// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package mcp

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/sdk/addon"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

const okManifest = `version: "1"
namespace: good
description: A healthy repository.
tools:
  - name: build
    description: Build everything.
    exec:
      command: ["go", "build", "./..."]
`

// writeFile creates path with content, making parent directories.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if !testutils.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755)) {
		t.FailNow()
	}
	if !testutils.NoError(t, os.WriteFile(path, []byte(content), 0o600)) {
		t.FailNow()
	}
}

// newWorkspace creates a workspace marker and one git checkout per entry of
// repos, each holding the given files.
func newWorkspace(t *testing.T, repos map[string]map[string]string) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, wsfile.DefaultMarker), "version: \"1\"\n")
	for name, files := range repos {
		dir := filepath.Join(root, "src", name)
		writeFile(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
		for rel, content := range files {
			writeFile(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
		}
	}
	return root
}

// cleanEnv keeps the developer's own environment out of workspace resolution.
func cleanEnv(t *testing.T) {
	t.Helper()
	t.Setenv(wsfile.EnvRoot, "")
	t.Setenv(wsfile.EnvRootLegacy, "")
}

func newSession(t *testing.T, wd string) *session.Context {
	t.Helper()
	sess, _, cleanup, err := session.CreateTestSession(nil,
		options.NewOption("app.fs.path.wd", wd))
	if !testutils.NoError(t, err, "create session") {
		t.FailNow()
	}
	t.Cleanup(cleanup)
	return sess
}

// capture runs fn with os.Stdout redirected and returns what it printed.
func capture(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	func() {
		defer func() {
			os.Stdout = old
			_ = w.Close()
		}()
		fn()
	}()
	out := <-done
	_ = r.Close()
	return out
}

// execMCP drives `app mcp <sub> <args...>` through command.Compile and
// ExecDo, as the real CLI does, returning stdout and the command's error.
func execMCP(t *testing.T, sess *session.Context, sub string, args ...string) (string, error) {
	t.Helper()
	oldArgs := os.Args
	t.Cleanup(func() { os.Args = oldArgs })
	os.Args = append([]string{"app", "mcp", sub}, args...)

	root := command.New("app", command.Config{}).WithSubCommands(Command())
	cmd, _, err := command.Compile(root)
	if !testutils.NoError(t, err, "compile") {
		t.FailNow()
	}
	var execErr error
	out := capture(t, func() { _, execErr = cmd.ExecDo(sess) })
	return out, execErr
}

func TestCommandSubcommands(t *testing.T) {
	cmd := Command()
	testutils.Equal(t, "mcp", cmd.Name())

	oldArgs := os.Args
	t.Cleanup(func() { os.Args = oldArgs })
	os.Args = []string{"app", "mcp"}
	compiled, _, err := command.Compile(command.New("app", command.Config{}).WithSubCommands(cmd))
	if !testutils.NoError(t, err) {
		return
	}
	var names []string
	for _, sc := range compiled.SubCommands() {
		names = append(names, sc.Name)
	}
	testutils.Assert(t, len(names) == 3, "subcommands = %v", names)
	for _, want := range []string{"serve", "list", "doctor"} {
		found := false
		for _, n := range names {
			found = found || n == want
		}
		testutils.Assert(t, found, "missing subcommand %q in %v", want, names)
	}
}

func TestAddonRegistersCommand(t *testing.T) {
	mgr := addon.NewManager()
	if !testutils.NoError(t, mgr.Add(Addon())) {
		return
	}
	cmds := mgr.Commands()
	testutils.Assert(t, len(cmds) == 1 && cmds[0].Name() == "mcp", "commands = %v, want exactly [mcp]", cmds)
}

func TestListShowsRepositories(t *testing.T) {
	cleanEnv(t)
	root := newWorkspace(t, map[string]map[string]string{
		"good":  {".happy/mcp.yaml": okManifest},
		"plain": {"README.md": "x"},
	})
	sess := newSession(t, root)

	out, err := execMCP(t, sess, "list")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.ContainsString(t, out, "workspace: "+root)
	testutils.ContainsString(t, out, "REPOSITORY")
	testutils.ContainsString(t, out, "tool   good__build")
	testutils.ContainsString(t, out, "not onboarded")
	testutils.Assert(t, !strings.Contains(out, "No repository declares"), "unexpected empty notice:\n%s", out)
}

func TestListWithoutDeclarations(t *testing.T) {
	cleanEnv(t)
	root := newWorkspace(t, map[string]map[string]string{"plain": {"README.md": "x"}})

	out, err := execMCP(t, newSession(t, root), "list")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.ContainsString(t, out, "No repository declares tools or skills yet")
}

func TestDoctorHealthyWorkspace(t *testing.T) {
	cleanEnv(t)
	root := newWorkspace(t, map[string]map[string]string{"good": {".happy/mcp.yaml": okManifest}})

	out, err := execMCP(t, newSession(t, root), "doctor")
	testutils.NoError(t, err)
	testutils.ContainsString(t, out, "No manifest issues.")
	testutils.ContainsString(t, out, "1 of 1 repositories declare agent context.")
}

func TestDoctorBrokenManifestFails(t *testing.T) {
	cleanEnv(t)
	root := newWorkspace(t, map[string]map[string]string{
		"good": {".happy/mcp.yaml": okManifest},
		"bad":  {".happy/mcp.yaml": "version: [unclosed\n"},
	})

	out, err := execMCP(t, newSession(t, root), "doctor")
	if !testutils.Error(t, err, "doctor must fail on a broken manifest") {
		return
	}
	testutils.Assert(t, errors.Is(err, Error), "error %v does not wrap Error", err)
	testutils.ContainsString(t, out, "parsing manifest")
	testutils.ContainsString(t, out, "issue(s) found")

	// list reports the same repository as broken instead of failing.
	listOut, err := execMCP(t, newSession(t, root), "list")
	testutils.NoError(t, err)
	testutils.ContainsString(t, listOut, "1 issue(s)")
}

func TestWorkspaceFlagBeatsWorkingDirectory(t *testing.T) {
	cleanEnv(t)
	wdRoot := newWorkspace(t, map[string]map[string]string{"fromwd": {".happy/mcp.yaml": okManifest}})
	flagRoot := newWorkspace(t, map[string]map[string]string{"fromflag": {"README.md": "x"}})
	sess := newSession(t, wdRoot)

	out, err := execMCP(t, sess, "list", "--workspace", flagRoot)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.ContainsString(t, out, "workspace: "+flagRoot)
	testutils.ContainsString(t, out, "fromflag")
	testutils.Assert(t, !strings.Contains(out, "fromwd"), "wd workspace leaked into output:\n%s", out)
}

func TestEnvironmentBeatsWorkingDirectory(t *testing.T) {
	cleanEnv(t)
	wdRoot := newWorkspace(t, map[string]map[string]string{"fromwd": {"README.md": "x"}})
	envRoot := newWorkspace(t, map[string]map[string]string{"fromenv": {"README.md": "x"}})
	t.Setenv(wsfile.EnvRoot, envRoot)

	// The working directory sits inside workspace A; the environment names B.
	nested := filepath.Join(wdRoot, "src", "fromwd")
	out, err := execMCP(t, newSession(t, nested), "list")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.ContainsString(t, out, "workspace: "+envRoot)
	testutils.ContainsString(t, out, "fromenv")
	testutils.Assert(t, !strings.Contains(out, "fromwd"), "wd workspace used over env:\n%s", out)
}

func TestEnvironmentUsedWhenWorkingDirectoryHasNoWorkspace(t *testing.T) {
	cleanEnv(t)
	envRoot := newWorkspace(t, map[string]map[string]string{"fromenv": {"README.md": "x"}})
	t.Setenv(wsfile.EnvRoot, envRoot)

	out, err := execMCP(t, newSession(t, t.TempDir()), "list")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.ContainsString(t, out, "workspace: "+envRoot)
}

func TestInvalidWorkspaceErrors(t *testing.T) {
	cleanEnv(t)
	wdRoot := newWorkspace(t, nil)
	notWorkspace := t.TempDir()

	for _, sub := range []string{"list", "doctor", "serve"} {
		t.Run(sub, func(t *testing.T) {
			// The explicit flag wins even though wd holds a valid workspace.
			_, err := execMCP(t, newSession(t, wdRoot), sub, "--workspace", notWorkspace)
			if !testutils.Error(t, err) {
				return
			}
			testutils.Assert(t, errors.Is(err, wsfile.ErrNotFound), "error %v is not ErrNotFound", err)
		})
	}
}

func TestNoWorkspaceAnywhereErrors(t *testing.T) {
	cleanEnv(t)
	dir := t.TempDir()
	t.Chdir(dir)

	_, err := execMCP(t, newSession(t, dir), "list")
	testutils.Error(t, err, "want an error when no workspace can be found")
}

func TestServeEndsCleanlyWhenClientDisconnects(t *testing.T) {
	cleanEnv(t)
	root := newWorkspace(t, map[string]map[string]string{"good": {".happy/mcp.yaml": okManifest}})

	// A stdin that is already at EOF is a client that went away at once.
	r, w, err := os.Pipe()
	if !testutils.NoError(t, err) {
		return
	}
	_ = w.Close()
	oldIn := os.Stdin
	os.Stdin = r
	t.Cleanup(func() {
		os.Stdin = oldIn
		_ = r.Close()
	})

	out, err := execMCP(t, newSession(t, root), "serve")
	testutils.NoError(t, err, "disconnect is a normal end")
	testutils.Equal(t, "", out, "stdout carries the protocol and must stay clean")
}
