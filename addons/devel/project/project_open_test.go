// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/session"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func testSession(t *testing.T) *session.Context {
	t.Helper()
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)
	return sess
}

func TestOpenNoProject(t *testing.T) {
	sess := testSession(t)
	prj, err := Open(sess, t.TempDir())
	testutils.Assert(t, err != nil, "expected an error")
	testutils.Assert(t, prj == nil, "expected no project")
}

func TestOpenBrokenConfig(t *testing.T) {
	sess := testSession(t)
	for name, content := range map[string]string{
		"invalid yaml":     "version: [unclosed\n",
		"unknown key":      "version: \"v1.0.0\"\nsettings:\n  no.such.key: 1\n",
		"wrong top-level":  "- a\n- b\n",
		"unsupported ver.": "version: \"v9.9.9\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, ConfigFileName), content)
			prj, err := Open(sess, dir)
			testutils.Assert(t, err != nil, "expected an error for %q", content)
			testutils.Assert(t, prj == nil, "expected no project")
		})
	}
}

func TestOpenValidConfig(t *testing.T) {
	sess := testSession(t)
	dir := t.TempDir()
	writeConfig(t, dir)

	prj, err := Open(sess, dir)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, prj.Config() != nil, "Config must be loaded")
	testutils.Equal(t, filepath.Join(dir, prj.Config().Get("releaser.dist").String()), prj.Dist())
	testutils.Equal(t, dir, prj.Dir().Path)
	testutils.Assert(t, prj.Dir().HasConfigFile, "config file must be detected")
	testutils.Equal(t, true, prj.Config().Get("agent.enabled").Value().Bool())
}

func TestOpenWithoutConfigFileUsesDefaults(t *testing.T) {
	sess := testSession(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module github.com/happy-sdk/happy\n\ngo 1.24\n")

	prj, err := Open(sess, dir)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, !prj.Dir().HasConfigFile, "no config file expected")
	testutils.Assert(t, prj.Config() != nil, "defaults must be loaded")
}

func TestOpenGitRepository(t *testing.T) {
	sess := testSession(t)
	dir := t.TempDir()
	gitInit(t, dir)
	writeConfig(t, dir)

	prj, err := Open(sess, dir)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, prj.Dir().HasGit, "git repository must be detected")
	testutils.Assert(t, prj.Config() != nil, "Config must be loaded")
}

func TestGoModulesCaches(t *testing.T) {
	sess := testSession(t)
	dir := t.TempDir()
	writeConfig(t, dir)
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/x\n\ngo 1.24\n")
	writeFile(t, filepath.Join(dir, "a", "go.mod"), "module example.com/x/a\n\ngo 1.24\n")

	prj, err := Open(sess, dir)
	if !testutils.NoError(t, err) {
		return
	}
	first, err := prj.GoModules(sess)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 2, len(first))

	// A module added after the first call must not appear: the result is cached.
	writeFile(t, filepath.Join(dir, "b", "go.mod"), "module example.com/x/b\n\ngo 1.24\n")
	second, err := prj.GoModules(sess)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 2, len(second))
	testutils.Assert(t, &first[0] == &second[0], "expected the same slice on the second call")
}

func TestGoModulesError(t *testing.T) {
	sess := testSession(t)
	dir := t.TempDir()
	writeConfig(t, dir)
	writeFile(t, filepath.Join(dir, "a", "go.mod"), "not a go.mod\n")

	prj, err := Open(sess, dir)
	if !testutils.NoError(t, err) {
		return
	}
	mods, err := prj.GoModules(sess)
	testutils.Assert(t, err != nil, "expected an error")
	testutils.Assert(t, mods == nil, "expected no modules")
}

func TestOpenBrokenConfigNamesTheKey(t *testing.T) {
	sess := testSession(t)
	for name, tt := range map[string]struct{ content, key string }{
		"unknown key":        {"version: \"v1.0.0\"\nagent:\n  nope: x\n", "agent.nope"},
		"unknown top key":    {"version: \"v1.0.0\"\nno_such: 1\n", "no_such"},
		"wrong type":         {"version: \"v1.0.0\"\ndeps:\n  go:\n    latest:\n      - a: b\n", "deps.go.latest"},
		"version is missing": {"tests:\n  enabled: true\n", "version"},
		"version not string": {"version: [1]\n", "version"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, ConfigFileName), tt.content)
			_, err := Open(sess, dir)
			if !testutils.Error(t, err) {
				return
			}
			testutils.Assert(t, strings.Contains(err.Error(), tt.key), "error %q must name %q", err, tt.key)
		})
	}
}

func TestOpenRepositoryProjectFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", ".happy.yaml"))
	if !testutils.NoError(t, err) {
		return
	}
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".happy.yaml"), string(data))

	prj, err := Open(testSession(t), dir)
	if !testutils.NoError(t, err) {
		return
	}
	cnf := prj.Config()
	if !testutils.Assert(t, cnf != nil, "Config must be loaded") {
		return
	}

	testutils.Equal(t, "pkg/logging/internal/bench", strings.Join(cnf.Get("ignore").Value().Fields(), ","))
	testutils.Equal(t, strings.Join([]string{
		"charm.land/bubbles/v2",
		"charm.land/bubbletea/v2",
		"charm.land/lipgloss/v2",
		"github.com/fsnotify/fsnotify",
		"codeberg.org/go-pdf/fpdf",
		"github.com/go-git/go-git/v6",
	}, ","), strings.Join(cnf.Get("deps.go.latest").Value().Fields(), ","))
	testutils.Equal(t, "The Happy Authors", cnf.Get("git.author.name").String())
	testutils.Equal(t, "hello@happy-sdk.dev", cnf.Get("git.author.email").String())
	testutils.Equal(t, "main", cnf.Get("git.branch").String())
	testutils.Equal(t, ".happy/build", cnf.Get("releaser.dist").String())
}

func TestOpenConfigVersion(t *testing.T) {
	sess := testSession(t)
	for name, tt := range map[string]struct {
		content string
		ok      bool
	}{
		"short form":      {"version: \"1\"\n", true},
		"full":            {"version: \"v1.0.0\"\n", true},
		"unquoted number": {"version: 1\n", false},
		"newer patch":     {"version: \"v1.0.1\"\n", false},
		"newer major":     {"version: \"v2.0.0\"\n", false},
		"missing version": {"tests:\n  enabled: true\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, ConfigFileName), tt.content)
			_, err := Open(sess, dir)
			if tt.ok {
				testutils.NoError(t, err)
				return
			}
			if !testutils.Error(t, err) {
				return
			}
			testutils.Assert(t, strings.Contains(err.Error(), "version"), "error %q must name version", err)
		})
	}
}
