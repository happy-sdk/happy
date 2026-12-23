// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package wsfile

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
)

type teamExt struct {
	Name     settings.String   `key:"name" default:"acme" mutation:"mutable"`
	Retries  settings.Int      `key:"retries" default:"3" mutation:"mutable"`
	Strict   settings.Bool     `key:"strict" mutation:"mutable"`
	Wait     settings.Duration `key:"wait" default:"2s" mutation:"mutable"`
	HTTPPort settings.String   `default:"80" mutation:"mutable"`
	key      string
}

func (e *teamExt) Key() string                             { return e.key }
func (e *teamExt) Blueprint() (*settings.Blueprint, error) { return settings.New(e) }

type badExt struct{}

func (badExt) Key() string                             { return "bad" }
func (badExt) Blueprint() (*settings.Blueprint, error) { return nil, errors.New("cannot build") }

func ext(key string) *teamExt { return &teamExt{key: key} }

var core = Reserved{"version", "ignore", "agent"}

func TestNewRegistryConflicts(t *testing.T) {
	var nilExt *teamExt
	tests := []struct {
		name string
		exts []Extension
		want string // must be in the error; empty: no error
	}{
		{"ok", []Extension{ext("acme"), ext("team-2")}, ""},
		{"core group", []Extension{ext("agent")}, `"agent"`},
		{"core plain setting", []Extension{ext("ignore")}, `"ignore"`},
		{"reserved version", []Extension{ext("version")}, `"version"`},
		{"empty key", []Extension{ext("")}, `key ""`},
		{"dot", []Extension{ext("a.b")}, `"a.b"`},
		{"bracket", []Extension{ext("a[0]")}, `"a[0]"`},
		{"slash", []Extension{ext("a/b")}, `"a/b"`},
		{"leading digit", []Extension{ext("1a")}, `"1a"`},
		{"space", []Extension{ext("a b")}, `"a b"`},
		{"duplicate", []Extension{ext("acme"), ext("acme")}, `"acme"`},
		{"nil interface", []Extension{nil}, "is nil"},
		{"nil pointer", []Extension{nilExt}, "is nil"},
		{"blueprint fails", []Extension{badExt{}}, `"bad"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := NewRegistry(core, tt.exts...)
			if tt.want == "" {
				testutils.NoError(t, err)
				testutils.NotNil(t, r)
				return
			}
			if !testutils.Error(t, err) {
				return
			}
			testutils.ErrorIs(t, err, ErrExtension)
			testutils.ContainsString(t, err.Error(), tt.want)
			testutils.Nil(t, r)
		})
	}
}

func TestNewRegistryReportsAllProblems(t *testing.T) {
	_, err := NewRegistry(core, ext("agent"), ext("ignore"))
	if !testutils.Error(t, err) {
		return
	}
	testutils.ContainsString(t, err.Error(), `"agent"`)
	testutils.ContainsString(t, err.Error(), `"ignore"`)
}

func TestRegistryOrderDoesNotMatter(t *testing.T) {
	a, err := NewRegistry(core, ext("zeta"), ext("alpha"), ext("mid"))
	if !testutils.NoError(t, err) {
		return
	}
	b, err := NewRegistry(Reserved{"agent", "ignore", "version", "ignore"}, ext("mid"), ext("zeta"), ext("alpha"))
	if !testutils.NoError(t, err) {
		return
	}
	want := []string{"agent", "alpha", "ignore", "mid", "version", "zeta"}
	testutils.Assert(t, slices.Equal(want, a.Keys()), "a: %v", a.Keys())
	testutils.Assert(t, slices.Equal(want, b.Keys()), "b: %v", b.Keys())
	for i, e := range a.Extensions() {
		testutils.Equal(t, e.Key(), b.Extensions()[i].Key())
	}
	testutils.True(t, a.Has("mid"))
	testutils.False(t, a.Has("agent"))

	// The same conflict is reported whatever the order.
	_, e1 := NewRegistry(core, ext("x"), ext("x"), ext("agent"))
	_, e2 := NewRegistry(core, ext("agent"), ext("x"), ext("x"))
	testutils.Assert(t, e1 != nil && e2 != nil, "both must fail")
	testutils.ContainsString(t, e1.Error(), `"x"`)
	testutils.ContainsString(t, e2.Error(), `"x"`)
}

func TestRegistryBlueprint(t *testing.T) {
	r, err := NewRegistry(core, ext("beta"), ext("alpha"))
	if !testutils.NoError(t, err) {
		return
	}
	bp, err := r.Blueprint()
	if !testutils.NoError(t, err) {
		return
	}
	schema, err := bp.Schema("wsfile", "v0.0.0")
	if !testutils.NoError(t, err) {
		return
	}
	prefs, err := schema.Decode(map[string]any{"alpha": map[string]any{"retries": 5}})
	if !testutils.NoError(t, err) {
		return
	}
	_, ok := prefs.Value("alpha.retries")
	testutils.True(t, ok)
	// A key of the core is not part of the extension blueprint.
	_, err = schema.Decode(map[string]any{"agent": map[string]any{"x": 1}})
	testutils.Error(t, err)
}

func TestSection(t *testing.T) {
	doc, err := ParseDocument([]byte("version: v1\nacme:\n  name: widgets\n  strict: true\n  http_port: \"8080\"\nother: 1\n"))
	if !testutils.NoError(t, err) {
		return
	}
	in := &teamExt{key: "acme"}
	got, err := Section(doc, in)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "widgets", got.Name.String())
	testutils.Equal(t, 3, int(got.Retries)) // default
	testutils.True(t, bool(got.Strict))
	testutils.Equal(t, 2*time.Second, time.Duration(got.Wait)) // default
	testutils.Equal(t, "8080", got.HTTPPort.String())          // snake_case key of HTTPPort
	testutils.Equal(t, "acme", got.Key())
}

func TestSectionAbsentGivesDefaults(t *testing.T) {
	got, err := Section(NewDocument(), &teamExt{key: "acme"})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "acme", got.Name.String())
	testutils.Equal(t, 3, int(got.Retries))
}

func TestSectionErrors(t *testing.T) {
	for name, src := range map[string]string{
		"unknown key": "acme:\n  nope: 1\n",
		"wrong type":  "acme:\n  retries: many\n",
	} {
		t.Run(name, func(t *testing.T) {
			doc, err := ParseDocument([]byte(src))
			if !testutils.NoError(t, err) {
				return
			}
			_, err = Section(doc, &teamExt{key: "acme"})
			if testutils.Error(t, err) {
				testutils.ContainsString(t, err.Error(), `"acme"`)
			}
		})
	}
	var nilExt *teamExt
	_, err := Section(NewDocument(), nilExt)
	testutils.Error(t, err)
}
