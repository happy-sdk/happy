// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package pipeline

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// happyctl release --skip-lint/--skip-tests override these at runtime on a
// config that already set them from .happy.yaml; without mutation:"mutable"
// Set failed with "setting can only be set once".
func TestLinterAndTestsEnabledMutableAfterLoad(t *testing.T) {
	for _, key := range []string{"linter.enabled", "tests.enabled"} {
		t.Run(key, func(t *testing.T) {
			profile, err := configProfile(t, map[string]string{key: "true"})
			testutils.NoError(t, err)
			testutils.Equal(t, true, profile.Get(key).Value().Bool())

			testutils.NoError(t, profile.Set(key, false))
			testutils.Equal(t, false, profile.Get(key).Value().Bool())
		})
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

func TestLinterEnabledWhenGolangCILintOnPath(t *testing.T) {
	fakeGolangCILint(t)
	t.Setenv("GITHUB_WORKSPACE", "")
	_ = os.Unsetenv("GITHUB_WORKSPACE")

	profile, err := configProfile(t, nil)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, true, profile.Get("linter.golangci-lint.enabled").Value().Bool())
	testutils.Equal(t, true, profile.Get("linter.enabled").Value().Bool(),
		"detecting golangci-lint must enable the linter")
}

func TestLinterExplicitDisableWinsOverDetection(t *testing.T) {
	fakeGolangCILint(t)

	profile, err := configProfile(t, map[string]string{"linter.enabled": "false"})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, false, profile.Get("linter.enabled").Value().Bool())
}

func TestLinterDisabledWithoutGolangCILint(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("GITHUB_WORKSPACE", "")
	_ = os.Unsetenv("GITHUB_WORKSPACE")

	profile, err := configProfile(t, nil)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, false, profile.Get("linter.enabled").Value().Bool())
}

func TestProjectExtensionsAreAcceptedByTheRegistry(t *testing.T) {
	reg, err := wsfile.NewRegistry(wsfile.Reserved(project.CoreKeys), ProjectExtensions("")...)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "agent,changelog,deps,git,ignore,linter,releaser,tests,version", strings.Join(reg.Keys(), ","))
}

func TestOpenAcceptsTheSectionsOfDevelOnceRegistered(t *testing.T) {
	sess := testSession(t)
	const content = "version: \"1\"\nreleaser:\n  enabled: true\nlinter:\n  enabled: false\ntests:\n  enabled: false\nchangelog:\n  disabled: true\ndeps:\n  go:\n    latest:\n      - example.com/dep\n"

	t.Run("registered", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, ConfigFileName), content)
		prj, err := Open(sess, dir)
		if !testutils.NoError(t, err) {
			return
		}
		cnf := prj.Config()
		testutils.Equal(t, true, cnf.Get("releaser.enabled").Value().Bool())
		testutils.Equal(t, true, cnf.Get("changelog.disabled").Value().Bool())
		testutils.Equal(t, "example.com/dep", cnf.Get("deps.go.latest").String())
		testutils.Equal(t, ".happy/build", cnf.Get("releaser.dist").String())
	})

	t.Run("not registered", func(t *testing.T) {
		for _, key := range []string{"releaser", "linter", "tests", "changelog", "deps"} {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, ConfigFileName), "version: \"1\"\n"+key+":\n  enabled: true\n")
			_, err := Open(sess, dir, project.Options{Finder: DefaultFinder(), Extensions: []wsfile.Extension{}})
			if testutils.Error(t, err, key) {
				testutils.Assert(t, strings.Contains(err.Error(), key), "error %q must name %q", err, key)
			}
		}
	})

	t.Run("meta directory", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir)
		prj, err := Open(sess, dir, project.Options{Finder: DefaultFinder(), MetaDir: ".acme"})
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, ".acme/build", prj.Config().Get("releaser.dist").String())
	})
}

func TestOpenDepsOfWrongTypeNamesTheKey(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ConfigFileName), "version: \"1\"\ndeps:\n  go:\n    latest:\n      - a: b\n")
	_, err := Open(testSession(t), dir)
	if testutils.Error(t, err) {
		testutils.ContainsString(t, err.Error(), "deps.go.latest")
	}
}
