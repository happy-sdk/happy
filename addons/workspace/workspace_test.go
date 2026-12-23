// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package workspace_test

import (
	"bytes"
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/addons/workspace"
	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/session"
)

// section is a test extension; its key is the value of key.
type section struct {
	key  string
	Name settings.String `key:"name" default:"x"`
}

func (s *section) Key() string { return s.key }
func (s *section) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

func TestDefaults(t *testing.T) {
	a, err := workspace.New(workspace.Config{})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, ".happy-workspace.yaml", a.Marker())
	testutils.Equal(t, ".happy.yaml", a.ProjectFile())
	testutils.Equal(t, ".happy", a.MetaDir())
	testutils.Equal(t, ".happy-workspace.yaml", workspace.DefaultMarker)
	testutils.Equal(t, ".happy.yaml", workspace.DefaultProjectFile)
	testutils.Equal(t, ".happy", workspace.DefaultMetaDir)
	testutils.Equal(t, a.Marker(), a.Format().Marker)
}

func TestCustomNames(t *testing.T) {
	a, err := workspace.New(workspace.Config{Settings: workspace.Settings{
		Marker:      ".acme-workspace.yaml",
		ProjectFile: ".acme.yaml",
		MetaDir:     ".acme",
	}})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, ".acme-workspace.yaml", a.Marker())
	testutils.Equal(t, ".acme.yaml", a.ProjectFile())
	testutils.Equal(t, ".acme", a.MetaDir())
	testutils.Equal(t, ".acme-workspace.yaml", a.Format().Marker)
}

func TestInvalidNames(t *testing.T) {
	for name, s := range map[string]workspace.Settings{
		"marker path":      {Marker: "sub/marker.yaml"},
		"marker backslash": {Marker: `sub\marker.yaml`},
		"marker dotdot":    {Marker: ".."},
		"project file":     {ProjectFile: "../x.yaml"},
		"meta dir":         {MetaDir: "a/b"},
		"blank":            {MetaDir: "  "},
		"same file":        {Marker: "x.yaml", ProjectFile: "x.yaml"},
		"dir is file":      {MetaDir: ".happy.yaml"},
	} {
		t.Run(name, func(t *testing.T) {
			a, err := workspace.New(workspace.Config{Settings: s})
			testutils.ErrorIs(t, err, workspace.ErrConfig)
			testutils.Nil(t, a)
		})
	}
}

func TestExtensionRedefinesCoreKey(t *testing.T) {
	_, err := workspace.New(workspace.Config{WorkspaceExtensions: []wsfile.Extension{&section{key: "layout"}}})
	testutils.ErrorIs(t, err, wsfile.ErrExtension)
	testutils.ContainsString(t, err.Error(), `"layout"`)

	_, err = workspace.New(workspace.Config{ProjectExtensions: []wsfile.Extension{&section{key: "git"}}})
	testutils.ErrorIs(t, err, wsfile.ErrExtension)
	testutils.ContainsString(t, err.Error(), `"git"`)
}

func TestDuplicateKeys(t *testing.T) {
	_, err := workspace.New(workspace.Config{ProjectExtensions: []wsfile.Extension{
		&section{key: "acme"}, &section{key: "acme"},
	}})
	testutils.ErrorIs(t, err, wsfile.ErrExtension)
	testutils.ContainsString(t, err.Error(), `"acme"`)

	// the same key in the two files is not a conflict
	_, err = workspace.New(workspace.Config{
		WorkspaceExtensions: []wsfile.Extension{&section{key: "acme"}},
		ProjectExtensions:   []wsfile.Extension{&section{key: "acme"}},
	})
	testutils.NoError(t, err)
}

func TestExtendProject(t *testing.T) {
	a, err := workspace.New(workspace.Config{ProjectExtensions: []wsfile.Extension{&section{key: "acme"}}})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, a.ExtendProject(&section{key: "other"}))
	testutils.Assert(t, a.ProjectRegistry().Has("other"), "registry has key")

	err = a.ExtendProject(&section{key: "acme"})
	testutils.ErrorIs(t, err, wsfile.ErrExtension)
	testutils.ContainsString(t, err.Error(), `"acme"`)
	err = a.ExtendProject(&section{key: "ignore"})
	testutils.ErrorIs(t, err, wsfile.ErrExtension)
	testutils.ContainsString(t, err.Error(), `"ignore"`)
	testutils.Equal(t, 2, len(a.ProjectRegistry().Extensions()))
}

// A saved preference with the key of a name does not change the name: the
// names come from the code of the binary.
func TestNamesAreNotSaved(t *testing.T) {
	names := map[string]string{
		"marker":       ".acme-workspace.yaml",
		"project_file": ".acme.yaml",
		"meta_dir":     ".acme",
	}
	bp, err := (&workspace.Settings{
		Marker:      ".acme-workspace.yaml",
		ProjectFile: ".acme.yaml",
		MetaDir:     ".acme",
	}).Blueprint()
	if !testutils.NoError(t, err) {
		return
	}
	schema, err := bp.Schema("workspace", version.Version("v1.0.0"))
	if !testutils.NoError(t, err) {
		return
	}
	prof, err := schema.Profile("test", nil)
	if !testutils.NoError(t, err) {
		return
	}
	for key, want := range names {
		testutils.Equal(t, want, prof.Get(key).String(), "value of "+key)
		// The profile refuses to change a name.
		testutils.Assert(t, prof.Set(key, "evil.yaml") != nil, "Set must refuse "+key)
		testutils.Equal(t, want, prof.Get(key).String(), "value of "+key+" after Set")
		_, saved := prof.Preferences().Value(key)
		testutils.Assert(t, !saved, key+" must not be saved")
	}

	// A saved preference with the key of a name is ignored.
	prefs := prof.Preferences()
	for key := range names {
		prefs.Set(key, "evil.yaml")
	}
	prof, err = schema.Profile("test", prefs)
	if !testutils.NoError(t, err) {
		return
	}
	for key, want := range names {
		testutils.Equal(t, want, prof.Get(key).String(), "value of "+key+" with a preference")
	}
}

func TestAPI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	t.Setenv("XDG_CACHE_HOME", home+"/cache")
	t.Setenv("XDG_STATE_HOME", home+"/state")
	t.Setenv("XDG_DATA_HOME", home+"/data")

	wa, err := workspace.New(workspace.Config{Settings: workspace.Settings{ProjectFile: ".acme.yaml"}})
	if !testutils.NoError(t, err) {
		return
	}
	var (
		got    *workspace.API
		gotErr error
	)
	app := happy.New(&happy.Settings{Name: "T", Slug: "ws-test"})
	cnf := logging.DefaultConfig()
	cnf.NoTimestamp = true
	app.WithLogger(logging.New(cnf, logging.NewJSONAdapter(new(bytes.Buffer))))
	app.WithAddon(wa.Addon())
	app.Do(func(sess *session.Context, args action.Args) error {
		got, gotErr = happy.API[*workspace.API](sess)
		return nil
	})
	app.Run()
	if !testutils.NoError(t, gotErr) || !testutils.NotNil(t, got) {
		return
	}
	testutils.Equal(t, ".happy-workspace.yaml", got.Marker())
	testutils.Equal(t, ".acme.yaml", got.ProjectFile())
	testutils.Equal(t, ".happy", got.MetaDir())
	testutils.Equal(t, ".happy-workspace.yaml", got.Format().Marker)
}

func TestSetProjectDetector(t *testing.T) {
	ws, err := workspace.New(workspace.Config{})
	if !testutils.NoError(t, err) {
		return
	}
	d := func(string) (version.Version, bool, error) { return "", false, nil }
	testutils.NoError(t, ws.SetProjectDetector(d))
	testutils.True(t, ws.Finder().Detector != nil, "detector set")
	testutils.Error(t, ws.SetProjectDetector(d))
}
