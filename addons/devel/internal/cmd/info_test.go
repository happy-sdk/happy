// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/vars"
	"github.com/happy-sdk/happy/pkg/version"
)

func TestConfigRowSlice(t *testing.T) {
	// Slice values are stored joined by \x1f, as settings do.
	val := sliceVar(t, "k", "a", "b")
	def := sliceVar(t, "d", "x", "y")
	row := configRow("config.k", val, val.Kind(), true, def)
	if !testutils.Equal(t, 5, len(row), "expected 5 columns") {
		return
	}
	testutils.Equal(t, "a b", row[1], "value")
	testutils.Equal(t, "x y", row[4], "default")
	for _, c := range row {
		testutils.Assert(t, !strings.Contains(c, "\x1f"), "column %q contains \\x1f", c)
	}
}

func TestTruncateRunes(t *testing.T) {
	in := "ééééééééééééé"
	for _, n := range []int{0, 1, 2, 3, 4, 5, 12, 13, 14} {
		got := truncate(in, n)
		testutils.Assert(t, utf8.ValidString(got), "truncate(%d) = %q invalid UTF-8", n, got)
		testutils.Assert(t, utf8.RuneCountInString(got) <= n || n >= 13, "truncate(%d) = %q too long", n, got)
	}
	testutils.Equal(t, "ééééééééé...", truncate(in, 12))
}

func sliceVar(t *testing.T, name string, items ...string) vars.Variable {
	t.Helper()
	v, err := vars.ParseValueAs(strings.Join(items, "\x1f"), vars.KindSlice)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	variable, err := vars.New(name, v, false)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return variable
}

type infoRule struct {
	Name    settings.String `key:"name" id:"true" mutation:"mutable"`
	Version settings.String `key:"version" default:"latest" mutation:"mutable"`
}

type infoSettings struct {
	Mode  settings.String         `key:"mode,save" default:"fast" mutation:"mutable"`
	Rules settings.List[infoRule] `key:"rules,save" mutation:"mutable"`
}

func (s infoSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func infoProfile(t *testing.T, layers ...map[string]any) *settings.Profile {
	t.Helper()
	b, err := settings.New(infoSettings{Rules: settings.NewList(infoRule{Name: "acme/base", Version: "1"})})
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	schema, err := b.Schema("acme.test/info", version.Current())
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	var sources []settings.Source
	for i, m := range layers {
		p := settings.NewPreferences(version.Current())
		for k, v := range m {
			if !testutils.NoError(t, p.SetValue(k, v)) {
				t.FailNow()
			}
		}
		sources = append(sources, settings.Source{Name: []string{"workspace", "project"}[i], Preferences: p})
	}
	prof, err := schema.LayeredProfile("info", sources...)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return prof
}

func TestSettingRowsListOfObjects(t *testing.T) {
	prof := infoProfile(t,
		map[string]any{"rules": []any{map[string]any{"name": "acme/core", "version": "v1.0.0"}}},
		map[string]any{"mode": "slow", "rules": []any{map[string]any{"name": "acme/extra"}}})
	rows := settingRows("config.", prof)
	byKey := map[string][]string{}
	for _, r := range rows {
		testutils.Equal(t, 6, len(r), "columns of %v", r)
		byKey[r[0]] = r
	}
	testutils.Equal(t, "project", byKey["config.mode"][5])
	testutils.Equal(t, "slow", byKey["config.mode"][1])
	list := byKey["config.rules"]
	if !testutils.Assert(t, list != nil, "list row missing: %v", rows) {
		return
	}
	testutils.Equal(t, "1 items", list[4], "default is summarised, not cut JSON")
	core := byKey["config.rules[acme/core]"]
	if testutils.Assert(t, core != nil, "core row missing: %v", rows) {
		testutils.Equal(t, "name=acme/core version=v1.0.0", core[1])
		testutils.Equal(t, "workspace", core[5])
	}
	extra := byKey["config.rules[acme/extra]"]
	if testutils.Assert(t, extra != nil, "extra row missing: %v", rows) {
		testutils.Equal(t, "project", extra[5])
	}
}

func TestSettingRowsScalarsKeepOrderAndDefaultSource(t *testing.T) {
	prof := infoProfile(t)
	rows := settingRows("config.", prof)
	if !testutils.Assert(t, len(rows) >= 2, "rows: %v", rows) {
		return
	}
	testutils.Equal(t, "config.mode", rows[0][0])
	testutils.Equal(t, "fast", rows[0][1])
	testutils.Equal(t, "default", rows[0][5])
}

// fakeSource is a Source with a project opened from a temp directory, or none.
type fakeSource struct {
	prj    *pipeline.Project
	reason error
}

func (f fakeSource) Project() (*pipeline.Project, error) {
	if f.prj == nil {
		return nil, pipeline.ErrOpeningProject
	}
	return f.prj, nil
}

func (f fakeSource) DisableUnlessProject() error { return f.reason }

func openedSource(t *testing.T, extra string) fakeSource {
	t.Helper()
	dir := t.TempDir()
	body := "version: \"1\"\n" + extra
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, pipeline.ConfigFileName), []byte(body), 0o600)) {
		t.FailNow()
	}
	prj, err := pipeline.Open(nil, dir, project.Options{})
	if !testutils.NoError(t, err, "open") {
		t.FailNow()
	}
	return fakeSource{prj: prj}
}

func TestInfoCommand(t *testing.T) {
	testutils.Equal(t, "info", Info(fakeSource{}).Name())
}

func TestDoInfoWithoutProject(t *testing.T) {
	var buf bytes.Buffer
	testutils.ErrorIs(t, doInfo(fakeSource{}, &buf), pipeline.ErrOpeningProject)
	testutils.Equal(t, 0, buf.Len(), "info must print nothing")
}

func TestDoInfoPrints(t *testing.T) {
	s := openedSource(t, "linter:\n  enabled: true\n")
	prj, _ := s.Project()
	var buf bytes.Buffer
	if !testutils.NoError(t, doInfo(s, &buf)) {
		return
	}
	testutils.ContainsString(t, buf.String(), prj.Dir().Path)
	testutils.ContainsString(t, buf.String(), "config.linter.enabled")
}

func TestInfoTable(t *testing.T) {
	s := openedSource(t, "linter:\n  enabled: true\n")
	prj, err := s.Project()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	out, err := infoTable(prj)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	for _, want := range []string{"dir.path", prj.Dir().Path, "dir.has_config_file", "config.linter.enabled", "Schema version"} {
		testutils.ContainsString(t, out, want, "output missing %q", want)
	}
}
