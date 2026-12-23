// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package devel_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/devel"
	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/addons/workspace"
	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/addon"
	"github.com/happy-sdk/happy/sdk/session"
)

// section is an extension of a binary.
type section struct {
	key  string
	Name settings.String `key:"name,save" default:"x"`
}

func (s *section) Key() string { return s.key }

func (s *section) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func newWorkspace(t *testing.T, exts ...wsfile.Extension) *workspace.Addon {
	t.Helper()
	ws, err := workspace.New(workspace.Config{
		Settings: workspace.Settings{
			Marker:      "acme-workspace.yaml",
			ProjectFile: "acme.yaml",
			MetaDir:     ".acme",
		},
		ProjectExtensions: exts,
	})
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return ws
}

func keys(ws *workspace.Addon) []string {
	var out []string
	for _, e := range ws.ProjectRegistry().Extensions() {
		out = append(out, e.Key())
	}
	return out
}

func openWith(t *testing.T, ws *workspace.Addon, content string) error {
	t.Helper()
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ws.ProjectFile()), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = project.Open(sess, dir, project.Options{
		Finder:     ws.Finder(),
		MetaDir:    ws.MetaDir(),
		Extensions: ws.ProjectRegistry().Extensions(),
	})
	return err
}

func TestAddonRegistersAllSectionsByDefault(t *testing.T) {
	ws := newWorkspace(t, &section{key: "acme"})
	a, err := devel.Addon(ws, devel.Config{})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NotNil(t, a)
	got := keys(ws)
	for _, k := range []string{"acme", "releaser", "changelog", "deps", "tests", "linter"} {
		testutils.Assert(t, slices.Contains(got, k), "section %q missing from %v", k, got)
	}
	testutils.NoError(t, openWith(t, ws, "version: \"1\"\nreleaser:\n  enabled: true\nacme:\n  name: y\n"))
	testutils.True(t, ws.Finder().Detector != nil, "devel sets the detector")
}

func TestAddonSwitchesOffSections(t *testing.T) {
	for name, tt := range map[string]struct {
		cnf  devel.Config
		gone []string
	}{
		"release": {devel.Config{NoRelease: true}, []string{"releaser", "changelog", "deps"}},
		"test":    {devel.Config{NoTest: true}, []string{"tests"}},
		"lint":    {devel.Config{NoLint: true}, []string{"linter"}},
	} {
		t.Run(name, func(t *testing.T) {
			ws := newWorkspace(t)
			_, err := devel.Addon(ws, tt.cnf)
			if !testutils.NoError(t, err) {
				return
			}
			got := keys(ws)
			for _, k := range tt.gone {
				testutils.Assert(t, !slices.Contains(got, k), "section %q must be absent", k)
				err := openWith(t, ws, "version: \"1\"\n"+k+":\n  enabled: true\n")
				if testutils.Error(t, err) {
					testutils.Assert(t, strings.Contains(err.Error(), k), "error %q must name %q", err, k)
				}
			}
		})
	}
}

func TestAddonCommandsFollowSwitches(t *testing.T) {
	for name, tt := range map[string]struct {
		cnf  devel.Config
		want []string
	}{
		"all":        {devel.Config{}, []string{"info", "lint", "release", "test"}},
		"no-test":    {devel.Config{NoTest: true}, []string{"info", "lint", "release"}},
		"no-lint":    {devel.Config{NoLint: true}, []string{"info", "release", "test"}},
		"no-release": {devel.Config{NoRelease: true}, []string{"info", "lint", "test"}},
		"none":       {devel.Config{NoTest: true, NoLint: true, NoRelease: true, NoInfo: true}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			a, err := devel.Addon(newWorkspace(t), tt.cnf)
			if !testutils.NoError(t, err) {
				return
			}
			m := addon.NewManager()
			if !testutils.NoError(t, m.Add(a)) {
				return
			}
			var got []string
			for _, c := range m.Commands() {
				got = append(got, c.Name())
			}
			slices.Sort(got)
			testutils.Equal(t, strings.Join(tt.want, ","), strings.Join(got, ","))
		})
	}
}

func TestAddonInfoSwitchHasNoSection(t *testing.T) {
	ws := newWorkspace(t)
	_, err := devel.Addon(ws, devel.Config{NoInfo: true})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 5, len(keys(ws)))
}

func TestAddonReportsConflictWithABinarySection(t *testing.T) {
	ws := newWorkspace(t, &section{key: "linter"})
	a, err := devel.Addon(ws, devel.Config{})
	if !testutils.Error(t, err) {
		return
	}
	testutils.Nil(t, a)
	testutils.Assert(t, strings.Contains(err.Error(), "linter"), "error %q must name the key", err)

	// With lint off there is no conflict.
	ws = newWorkspace(t, &section{key: "linter"})
	_, err = devel.Addon(ws, devel.Config{NoLint: true})
	testutils.NoError(t, err)
}

func TestAddonNeedsWorkspace(t *testing.T) {
	_, err := devel.Addon(nil, devel.Config{})
	testutils.Error(t, err)
}

func TestNewHasNoProjectBeforeDiscovery(t *testing.T) {
	d, err := devel.New(newWorkspace(t), devel.Config{})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, d.Addon() != nil, "no addon")
	testutils.Assert(t, d.WorkDirFlag() != nil, "no --wd flag")
	testutils.Assert(t, !d.Found(), "Found before discovery")
	_, err = d.Project()
	testutils.ErrorIs(t, err, pipeline.ErrOpeningProject)
	testutils.ErrorIs(t, d.DisableUnlessProject(), pipeline.Error)
}
