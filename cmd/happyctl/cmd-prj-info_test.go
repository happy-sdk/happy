// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"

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

func TestDisableReasons(t *testing.T) {
	s := &state{}
	if err := s.disableUnlessProject(); testutils.Error(t, err, "expected project-not-found reason") {
		testutils.ContainsString(t, err.Error(), "not inside a happy project")
	}
	s.markFound(t.TempDir())
	testutils.NoError(t, s.disableUnlessProject())
}

func TestCheckWorkDir(t *testing.T) {
	dir := t.TempDir()
	testutils.NoError(t, checkWorkDir(dir), "dir")
	if err := checkWorkDir(dir + "/nonexistent"); testutils.Error(t, err, "missing dir") {
		testutils.ContainsString(t, err.Error(), "--wd")
	}
	f := dir + "/file"
	if !testutils.NoError(t, os.WriteFile(f, nil, 0o600)) {
		t.FailNow()
	}
	if err := checkWorkDir(f); testutils.Error(t, err, "file") {
		testutils.ContainsString(t, err.Error(), "not a directory")
	}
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
