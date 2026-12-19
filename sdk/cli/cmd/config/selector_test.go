// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package config

import (
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestParseSelector(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want selector
	}{
		{"name", selector{Key: "name"}},
		{"git.remote.name", selector{Key: "git.remote.name"}},
		{"rules[acme/x]", selector{Key: "rules", ID: "acme/x", HasID: true}},
		{"deps.rules[acme/x].version", selector{Key: "deps.rules", ID: "acme/x", HasID: true, Field: "version"}},
		{"rules[a.b].opts.level", selector{Key: "rules", ID: "a.b", HasID: true, Field: "opts.level"}},
		{"names[a b]", selector{Key: "names", ID: "a b", HasID: true}},
	} {
		got, err := parseSelector(tt.in)
		if !testutils.NoError(t, err, tt.in) {
			continue
		}
		testutils.Equal(t, tt.want, got, tt.in)
		testutils.Equal(t, tt.in, got.String())
	}
}

func TestParseSelectorErrors(t *testing.T) {
	for _, tt := range []struct{ in, key string }{
		{"", ""},
		{"[a]", "[a]"},
		{"rules[", "rules"},
		{"rules[a", "rules"},
		{"rules[]", "rules"},
		{"rules[a]x", "rules"},
		{"rules[a].", "rules"},
		{"rules[a]..b", "rules"},
		{"rules[a].b.", "rules"},
		{"rules[a].b[c]", "rules"},
		{"rules]", "rules]"},
	} {
		_, err := parseSelector(tt.in)
		if !testutils.Error(t, err, tt.in) {
			continue
		}
		testutils.Assert(t, strings.Contains(err.Error(), tt.key), "%q: %v", tt.in, err)
		testutils.Assert(t, strings.Contains(err.Error(), "invalid selector"), "%q: %v", tt.in, err)
	}
}
