// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package main

import (
	"flag"
	"fmt"
	"github.com/happy-sdk/happy/addons/devel"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/workspace"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/session"
	"runtime"
)

var updateValues = flag.Bool("update-values", false, "rewrite testdata/config-values.golden")

func testSession(t *testing.T) *session.Context {
	t.Helper()
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)
	return sess
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// fakeGolangCILint puts an executable named golangci-lint alone on PATH and
// returns the directory it is in.
func fakeGolangCILint(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	name := "golangci-lint"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755)) {
		t.FailNow()
	}
	t.Setenv("PATH", dir)
	return dir
}

// configFixtures are the project files whose loaded values are pinned: every
// configuration shape the tests of this package write, plus one file with the
// nested groups and lists the repository uses.
var configFixtures = map[string]string{
	"minimal":       "version: \"1\"\n",
	"tests-enabled": "version: \"1\"\ntests:\n  enabled: true\n",
	"linter":        "version: \"1\"\nignore:\n  - skipme\n  - other\nlinter:\n  enabled: true\n  golangci-lint:\n    enabled: true\n    path: /bin/lint\n",
	"agent":         "version: \"1\"\nagent:\n  enabled: true\n",
	"l10n":          "version: \"1\"\nl10n:\n  layout: flat\n  filename: messages\n",
	"dotted":        "version: \"1\"\nreleaser.dist: out\ntests.enabled: false\n",
}

func TestConfigFilesLoadToRecordedValues(t *testing.T) {
	files := map[string]string{}
	for name, content := range configFixtures {
		files[name] = content
	}
	repoFile, err := os.ReadFile(filepath.Join("..", "..", workspace.DefaultProjectFile))
	if !testutils.NoError(t, err) {
		return
	}
	files["repository"] = string(repoFile)

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sortStrings(names)

	// golangci-lint is found on PATH, or under the CI workspace: neither may decide what is recorded
	// (the rest of PATH stays: whether go is found decides tests.enabled)
	path := os.Getenv("PATH")
	bin := fakeGolangCILint(t)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+path)
	_ = os.Unsetenv("GITHUB_WORKSPACE")
	t.Setenv("GITHUB_WORKSPACE", "")
	_ = os.Unsetenv("GITHUB_WORKSPACE")

	sess := testSession(t)
	opts := repoOptions(t)
	var out strings.Builder
	for _, name := range names {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, workspace.DefaultProjectFile), files[name])
		prj, err := project.Open(sess, dir, opts)
		if !testutils.NoError(t, err, name) {
			return
		}
		fmt.Fprintf(&out, "== %s\n", name)
		for s := range prj.Config().All() {
			fmt.Fprintf(&out, "%s=%q\n", s.Key(), strings.TrimSuffix(strings.ReplaceAll(strings.ReplaceAll(s.String(), bin, "<bin>"), `\`, "/"), ".exe"))
		}
	}

	golden := filepath.Join("testdata", "config-values.golden")
	if *updateValues {
		writeFile(t, golden, out.String())
	}
	want, err := os.ReadFile(golden)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, string(want), out.String())
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func TestOpenRepositoryProjectFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", workspace.DefaultProjectFile))
	if !testutils.NoError(t, err) {
		return
	}
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".happy.yaml"), string(data))

	prj, err := project.Open(testSession(t), dir, repoOptions(t))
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

func repoOptions(t *testing.T) project.Options {
	t.Helper()
	ws, err := workspace.New(workspaceConfig())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := devel.Addon(ws, devel.Config{}); err != nil {
		t.Fatal(err)
	}
	return project.Options{Finder: ws.Finder(), MetaDir: ws.MetaDir(), Extensions: ws.ProjectRegistry().Extensions()}
}
