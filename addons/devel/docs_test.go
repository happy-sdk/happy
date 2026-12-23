// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package devel_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
)

// TestReadmeKeyReference checks that the key reference of the README names
// the keys of the schemas, and with the type and owner of each.
func TestReadmeKeyReference(t *testing.T) {
	cnf := &project.Config{}
	bp, err := cnf.Blueprint()
	if !testutils.NoError(t, err) {
		return
	}
	owner := map[string]string{}
	for _, ext := range pipeline.ProjectExtensions("") {
		st, ok := ext.(settings.Settings)
		if !testutils.Assert(t, ok, "extension %q is not settings", ext.Key()) {
			return
		}
		if !testutils.NoError(t, bp.Extend(ext.Key(), st)) {
			return
		}
		owner[ext.Key()] = "devel"
	}
	schema, err := bp.Schema("docs", "v1.0.0")
	if !testutils.NoError(t, err) {
		return
	}
	profile, err := schema.Profile("docs", nil)
	if !testutils.NoError(t, err) {
		return
	}
	want := map[string]string{} // key -> "type|owner"
	for s := range profile.All() {
		top, _, _ := strings.Cut(s.Key(), ".")
		o := owner[top]
		if o == "" {
			o = "workspace"
		}
		typ := s.Kind().String()
		if typ == "slice" {
			typ = "list of strings"
		}
		want[s.Key()] = typ + "|" + o
	}

	data, err := os.ReadFile("README.md")
	if !testutils.NoError(t, err) {
		return
	}
	text := string(data)
	_, rest, ok := strings.Cut(text, "<!-- keys:begin -->")
	table, _, ok2 := strings.Cut(rest, "<!-- keys:end -->")
	if !testutils.Assert(t, ok && ok2, "README has no key table markers") {
		return
	}
	row := regexp.MustCompile("^\\| `([^`]+)` \\| ([^|]+) \\| ([^|]+) \\| (\\w+) \\|$")
	got := map[string]string{}
	for _, line := range strings.Split(table, "\n") {
		m := row.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		if m[4] == "l10n" {
			continue // owned by addons/l10n, which this module does not import
		}
		typ, _, _ := strings.Cut(m[2], ",")
		got[m[1]] = typ + "|" + m[4]
	}
	var keys []string
	for k := range want {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		g, ok := got[k]
		if !testutils.Assert(t, ok, "README has no row for key %q", k) {
			continue
		}
		testutils.Equal(t, want[k], g, k)
		delete(got, k)
	}
	for k := range got {
		t.Errorf("README row %q is not a key of the schema", k)
	}
}
