// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package project

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
)

// configProfile builds the project config schema the same way loadConfig does,
// minus the git lookup, and applies prefs as if they had been read from a
// .happy.yaml.
func configProfile(t *testing.T, prefs map[string]string) (*settings.Profile, error) {
	t.Helper()

	bp, err := (&Config{}).Blueprint()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	schema, err := bp.Schema("project", ConfigVersion)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}

	pref := settings.NewPreferences(ConfigVersion)
	for k, v := range prefs {
		pref.Set(k, v)
	}
	return schema.Profile("test", pref)
}

func TestAgentConfigDefaults(t *testing.T) {
	profile, err := configProfile(t, nil)
	testutils.NoError(t, err)

	testutils.Equal(t, true, profile.Get("agent.enabled").Value().Bool(),
		"agent support is on by default; the files are the opt-in signal")
	testutils.Equal(t, ".happy/AGENTS.md", profile.Get("agent.instructions").String())
	testutils.Equal(t, ".happy/skills", profile.Get("agent.skills").String())
	testutils.Equal(t, ".happy/mcp.yaml", profile.Get("agent.mcp").String())
}

// The schema is strict: before agent: existed, a .happy.yaml declaring it
// failed to load with "preferences provided key(agent.…) not found", which
// breaks every happyctl command in that repository rather than being ignored.
func TestAgentConfigAcceptsManifestKeys(t *testing.T) {
	profile, err := configProfile(t, map[string]string{
		"agent.enabled":      "true",
		"agent.instructions": ".happy/AGENTS.md",
		"agent.skills":       "docs/skills",
		"agent.mcp":          "docs/mcp.yaml",
	})
	testutils.NoError(t, err)

	testutils.Equal(t, "docs/skills", profile.Get("agent.skills").String(),
		"an explicitly set path must override the default")
	testutils.Equal(t, "docs/mcp.yaml", profile.Get("agent.mcp").String())
}

func TestAgentConfigCanBeDisabled(t *testing.T) {
	profile, err := configProfile(t, map[string]string{"agent.enabled": "false"})
	testutils.NoError(t, err)

	testutils.Equal(t, false, profile.Get("agent.enabled").Value().Bool(),
		"a repository shipping the files must still be able to withhold them")
}

// Guards the property that made this section a toggle-and-paths schema: an
// unknown key is a hard error, not a warning, so structured definitions can
// never be inlined into .happy.yaml.
func TestConfigRejectsUnknownKey(t *testing.T) {
	_, err := configProfile(t, map[string]string{"agent.mcp.tools": "[]"})
	testutils.Error(t, err, "an unknown key must fail the whole profile")
}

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

// addons/l10n reads l10n.layout and l10n.filename from the same .happy.yaml;
// the strict project schema must know them or every happyctl command fails
// with "preferences provided key(l10n.layout) not found".
func TestL10nConfigAcceptsAddonKeys(t *testing.T) {
	profile, err := configProfile(t, map[string]string{
		"l10n.layout":   "per-lang",
		"l10n.filename": "{lang}.json",
	})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "per-lang", profile.Get("l10n.layout").String())
	testutils.Equal(t, "{lang}.json", profile.Get("l10n.filename").String())
}
