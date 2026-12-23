// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package l10n

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/addons/workspace"
	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestLoadL10nFileConfigRefusesUnknownKey(t *testing.T) {
	dir := t.TempDir()
	writeHappyYAML(t, dir, "l10n:\n  layot: unified\n")
	_, err := loadL10nFileConfig(dir)
	if testutils.Error(t, err) {
		testutils.ContainsString(t, err.Error(), "layot")
	}
}

func TestLoadL10nFileConfigCustomProjectFile(t *testing.T) {
	dir := t.TempDir()
	const name = ".acme.yaml"
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("l10n:\n  layout: unified\n  filename: all.json\n"), 0o600)) {
		return
	}
	cnf, err := loadL10nFileConfigFrom(dir, name)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, string(layoutUnified), cnf.Layout)
	testutils.Equal(t, "all.json", cnf.Filename)

	// The default name is not read for a binary that chose another one.
	cnf, err = loadL10nFileConfig(dir)
	if testutils.NoError(t, err) {
		testutils.Equal(t, string(layoutPerLang), cnf.Layout)
	}

	// The error names the file the binary chose.
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("l10n:\n  layot: unified\n"), 0o600)) {
		return
	}
	_, err = loadL10nFileConfigFrom(dir, name)
	if testutils.Error(t, err) {
		testutils.ContainsString(t, err.Error(), name)
		testutils.ContainsString(t, err.Error(), "layot")
	}
}

func TestRegisterAddsSection(t *testing.T) {
	w, err := workspace.New(workspace.Config{Settings: workspace.Settings{ProjectFile: ".acme.yaml"}})
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.NoError(t, Register(w)) {
		return
	}
	testutils.Assert(t, w.ProjectRegistry().Has("l10n"), "l10n section registered")
	// A second registration conflicts and names the key.
	if err := Register(w); testutils.Error(t, err) {
		testutils.ContainsString(t, err.Error(), "l10n")
	}
	// The same section passed in the Config is accepted as well.
	_, err = workspace.New(workspace.Config{ProjectExtensions: []wsfile.Extension{ProjectSection{}}})
	testutils.NoError(t, err)
}

func TestProjectExtension(t *testing.T) {
	ext := ProjectExtension()
	testutils.Equal(t, "l10n", ext.Key())
	_, err := workspace.New(workspace.Config{ProjectExtensions: []wsfile.Extension{ext}})
	testutils.NoError(t, err)
}
