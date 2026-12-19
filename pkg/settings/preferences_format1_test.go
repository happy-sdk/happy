// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package settings_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
)

type format1Rule struct {
	Name    settings.String `key:"name" id:"true"`
	Version settings.String `key:"version" default:"latest" mutation:"mutable"`
}

// format1Settings is the schema of testdata/preferences.format1.gob.
type format1Settings struct {
	Name      settings.String                `key:"name,save" default:"anon" mutation:"mutable"`
	Count     settings.Int                   `key:"count,save" default:"1" mutation:"mutable"`
	Enabled   settings.Bool                  `key:"enabled,save" mutation:"mutable"`
	Tags      settings.StringSlice           `key:"tags,save" mutation:"mutable"`
	Plain     settings.StringSlice           `key:"plain,save" mutation:"mutable"`
	Rules     settings.List[format1Rule]     `key:"rules,save" mutation:"mutable"`
	Names     settings.List[settings.String] `key:"names,save" mutation:"mutable"`
	Note      settings.String                `key:"group.note,save" mutation:"mutable"`
	Untouched settings.String                `key:"untouched" default:"dflt"`
}

func (format1Settings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(format1Settings{})
}

func format1Schema(t *testing.T) settings.Schema {
	t.Helper()
	b, err := settings.New(format1Settings{})
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	s, err := b.Schema("acme.test/format1", version.Version("v1.2.3"))
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return s
}

// The file was written by the format 1 encoder (gob []string of key=value
// entries plus a version entry). It must keep loading unchanged.
func TestPreferencesFormat1File(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "preferences.format1.gob"))
	if !testutils.NoError(t, err) {
		return
	}

	var prefs settings.Preferences
	if !testutils.NoError(t, prefs.GobDecode(data)) {
		return
	}
	testutils.Equal(t, version.Version("v1.2.3"), prefs.SchemaVersion())

	s := format1Schema(t)
	p, err := s.Profile("p", &prefs)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "bob", p.Get("name").Value().String())
	testutils.Equal(t, "42", p.Get("count").Value().String())
	testutils.Equal(t, "true", p.Get("enabled").Value().String())
	testutils.Equal(t, "a\x1fb c\x1f=d", p.Get("tags").Value().String())
	testutils.Equal(t, "dflt", p.Get("untouched").Value().String())
	testutils.Equal(t, "line one = 1", p.Get("group.note").Value().String())
	testutils.Assert(t, p.Get("name").IsSet(), "name must be set")

	rules := p.Get("rules").Items()
	if testutils.Equal(t, 2, len(rules)) {
		testutils.Equal(t, "acme/x", rules[0].ID())
		testutils.Equal(t, "acme/y", rules[1].ID())
	}
	names := p.Get("names").Items()
	if testutils.Equal(t, 2, len(names)) {
		testutils.Equal(t, "n1", names[0].ID())
		testutils.Equal(t, "n2", names[1].ID())
	}
}
