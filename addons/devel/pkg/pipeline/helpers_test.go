// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package pipeline

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/session"
)

func writeConfig(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ConfigFileName), []byte("version: \"1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// testProject builds a Project from parts, without opening a directory.
func testProject(cnf *settings.Profile, dir, dist string) *Project {
	return &Project{Project: project.New(project.DirInfo{Path: dir}, cnf), dist: dist}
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

func testSession(t *testing.T) *session.Context {
	t.Helper()
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)
	return sess
}

// configProfile builds the project configuration schema with the defaults
// and applies prefs as if they had been read from the project file.
func configProfile(t *testing.T, prefs map[string]string) (*settings.Profile, error) {
	t.Helper()

	bp, err := (&project.Config{}).Blueprint()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	for _, ext := range ProjectExtensions("") {
		if !testutils.NoError(t, bp.Extend(ext.Key(), ext)) {
			t.FailNow()
		}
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
