// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package config

import (
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
)

type layRule struct {
	Name    settings.String `key:"name" id:"true"`
	Version settings.String `key:"version" default:"latest"`
}

type laySettings struct {
	Rules settings.List[layRule] `key:"rules,save" mutation:"mutable"`
}

func (s laySettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

// layered builds a profile of two sources: base defines acme/a and acme/b,
// project overrides the version of acme/a.
func layered(t *testing.T, project bool) settings.Setting {
	t.Helper()
	b, err := laySettings{}.Blueprint()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	schema, err := b.Schema("acme.test/mod", version.Current())
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	base := settings.NewPreferences(version.Current())
	if !testutils.NoError(t, base.SetValue("rules", []any{
		map[string]any{"name": "acme/a", "version": "1"},
		map[string]any{"name": "acme/b"},
	})) {
		t.FailNow()
	}
	srcs := []settings.Source{{Name: "base", Preferences: base}}
	if project {
		over := settings.NewPreferences(version.Current())
		if !testutils.NoError(t, over.SetValue("rules", []any{map[string]any{"name": "acme/a", "version": "2"}})) {
			t.FailNow()
		}
		srcs = append(srcs, settings.Source{Name: "project", Preferences: over})
	}
	p, err := schema.LayeredProfile("p", srcs...)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return p.Get("rules")
}

func TestRenderSourcesOnlyWhenMoreThanOne(t *testing.T) {
	r := newRenderer(false)
	out, err := r.selected(layered(t, false), selector{Key: "rules"})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, !strings.Contains(out, "base"), out)

	r = newRenderer(false)
	out, err = r.selected(layered(t, true), selector{Key: "rules"})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.Contains(out, "base (version: project)"), out)

	r = newRenderer(false)
	out, err = r.selected(layered(t, true), selector{Key: "rules", ID: "acme/a", HasID: true})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.Contains(out, "version: 2  [project]"), out)
	testutils.Assert(t, strings.Contains(out, "name: acme/a  [base]"), out)

	r = newRenderer(false)
	out, err = r.selected(layered(t, true), selector{Key: "rules", ID: "acme/a", HasID: true, Field: "version"})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "2  [project]", out)
}
