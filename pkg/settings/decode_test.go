// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package settings_test

import (
	"errors"
	"math"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
)

// The trees below are built by hand in the shapes the decoders give for
// map[string]any, and no parser is imported here. Assumed shapes:
//
//   - encoding/json: objects are map[string]any, arrays []any, every number
//     is float64, strings and bools are string and bool.
//   - go.yaml.in/yaml/v4: objects are map[string]any, sequences []any, integers
//     are int (uint64 above MaxInt64), floats float64.
//
// The shapes of the yaml library are checked against it where files are read.

type decodeRemote struct {
	Name settings.String `key:"name" default:"origin" mutation:"mutable"`
	Port settings.Int    `key:"port" default:"22" mutation:"mutable"`
}

func (s decodeRemote) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

type decodeGit struct {
	Remote decodeRemote
	Push   settings.Bool `key:"push" mutation:"mutable"`
}

func (s decodeGit) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

type decodeSettings struct {
	Rules   settings.List[rule]            `key:"rules" desc:"dependency rules" mutation:"mutable"`
	Names   settings.List[settings.String] `key:"names" mutation:"mutable"`
	Ignore  settings.StringSlice           `key:"ignore" mutation:"mutable"`
	Name    settings.String                `key:"name" default:"acme" mutation:"mutable"`
	Jobs    settings.Uint                  `key:"jobs" default:"1" mutation:"mutable"`
	Timeout settings.Duration              `key:"timeout" default:"1s" mutation:"mutable"`
	Git     decodeGit
}

func (s decodeSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func decodeSchema(t *testing.T) settings.Schema {
	t.Helper()
	b, err := decodeSettings{}.Blueprint()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return schemaOf(t, b)
}

func decodeProfile(t *testing.T, tree map[string]any) *settings.Profile {
	t.Helper()
	s := decodeSchema(t)
	prefs, err := s.Decode(tree)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	p, err := s.Profile("test", prefs)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return p
}

func TestDecode_ListOfObjectsWithDefaultsAndValidation(t *testing.T) {
	p := decodeProfile(t, map[string]any{
		"rules": []any{
			map[string]any{"name": "acme/x", "version": "v1", "retries": 5, "tags": []any{"a", "b"}},
			map[string]any{"name": "acme/y", "pinned": true},
		},
	})
	rules := p.Get("rules")
	items := rules.Items()
	if !testutils.Len(t, items, 2) {
		return
	}
	get := func(it settings.Item, field string) string {
		f, _ := it.Field(field)
		s, _ := f.StringValue()
		if s == "" {
			if i, ok := f.IntValue(); ok {
				return string(rune('0' + i))
			}
		}
		return s
	}
	testutils.Equal(t, "acme/x", items[0].ID())
	testutils.Equal(t, "v1", get(items[0], "version"))
	testutils.Equal(t, "5", get(items[0], "retries"))
	testutils.Equal(t, "acme/y", items[1].ID())
	testutils.Equal(t, "latest", get(items[1], "version")) // default
	testutils.Equal(t, "3", get(items[1], "retries"))      // default
	pinned, _ := items[1].Field("pinned")
	b, _ := pinned.BoolValue()
	testutils.Assert(t, b)
}

func TestDecode_ListValidationErrors(t *testing.T) {
	s := decodeSchema(t)
	cases := map[string]struct {
		tree map[string]any
		want string
	}{
		"missing id": {
			map[string]any{"rules": []any{map[string]any{"version": "v1"}}},
			"name",
		},
		"wrong field type": {
			map[string]any{"rules": []any{map[string]any{"name": "a", "version": []any{"x"}}}},
			`key "rules[a].version": want string, got list`,
		},
		"unknown field": {
			map[string]any{"rules": []any{map[string]any{"name": "a", "bogus": "x"}}},
			`rules[a].bogus`,
		},
		"duplicate id": {
			map[string]any{"rules": []any{map[string]any{"name": "a"}, "a"}},
			"duplicate id",
		},
		"not a list": {
			map[string]any{"rules": "a"},
			`key "rules": want list, got string`,
		},
		"bad int": {
			map[string]any{"rules": []any{map[string]any{"name": "a", "retries": "many"}}},
			"retries",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := s.Decode(tc.tree)
			if !testutils.ErrorIs(t, err, settings.ErrProfile) {
				return
			}
			testutils.ContainsString(t, err.Error(), tc.want)
		})
	}
}

func TestDecode_ItemShorthand(t *testing.T) {
	p := decodeProfile(t, map[string]any{
		"rules": []any{"acme/x", map[string]any{"name": "acme/y"}},
		"names": []any{"b", "a", "b"},
	})
	items := p.Get("rules").Items()
	if !testutils.Len(t, items, 2) {
		return
	}
	testutils.Equal(t, "acme/x", items[0].ID())
	f, _ := items[0].Field("version")
	v, _ := f.StringValue()
	testutils.Equal(t, "latest", v)
	// a scalar list keeps its values, duplicates are the merge tag's concern
	testutils.Equal(t, 3, len(p.Get("names").Items()))

	// a scalar anywhere else is still a type error
	s := decodeSchema(t)
	_, err := s.Decode(map[string]any{"git": "x"})
	testutils.ErrorIs(t, err, settings.ErrProfile)
	_, err = s.Decode(map[string]any{"rules": []any{map[string]any{"name": "a", "tags": "x"}}})
	if testutils.ErrorIs(t, err, settings.ErrProfile) {
		testutils.ContainsString(t, err.Error(), `want list, got string`)
	}
}

func TestDecode_ShorthandDuplicateID(t *testing.T) {
	s := decodeSchema(t)
	_, err := s.Decode(map[string]any{
		"rules": []any{"a", map[string]any{"name": "a", "version": "v2"}},
	})
	if testutils.ErrorIs(t, err, settings.ErrProfile) {
		testutils.ContainsString(t, err.Error(), "duplicate id")
	}
}

func TestDecode_UnknownKey(t *testing.T) {
	s := decodeSchema(t)
	_, err := s.Decode(map[string]any{"git": map[string]any{"remote": map[string]any{"nam": "x"}}})
	if !testutils.ErrorIs(t, err, settings.ErrProfile) {
		return
	}
	testutils.Equal(t, `settings: profile: unknown key "git.remote.nam" (known: name, port)`, err.Error())

	_, err = s.Decode(map[string]any{"nope": 1})
	if testutils.ErrorIs(t, err, settings.ErrProfile) {
		testutils.ContainsString(t, err.Error(), `unknown key "nope" (known: git, ignore, jobs, name, names, rules, timeout)`)
	}
}

func TestDecode_WrongType(t *testing.T) {
	s := decodeSchema(t)
	cases := map[string]struct {
		tree map[string]any
		want string
	}{
		"list for string":  {map[string]any{"name": []any{"a"}}, `key "name": want string, got list`},
		"bool for str":     {map[string]any{"name": true}, `key "name": want string, got bool`},
		"number for str":   {map[string]any{"name": 1.10}, `key "name": want string, got float64 (quote the value, for example "1.10")`},
		"int for str":      {map[string]any{"name": 2}, `key "name": want string, got int (quote the value, for example "1.10")`},
		"map for int":      {map[string]any{"git": map[string]any{"remote": map[string]any{"port": map[string]any{}}}}, `key "git.remote.port": want int, got map`},
		"string for int":   {map[string]any{"git.remote.port": "22"}, `key "git.remote.port": want int, got string`},
		"int for bool":     {map[string]any{"git": map[string]any{"push": 1}}, `key "git.push": want bool, got int`},
		"negative uint":    {map[string]any{"jobs": -1}, `key "jobs": want uint, got int`},
		"scalar for group": {map[string]any{"git": "x"}, `key "git": want map, got string`},
		"scalar for slice": {map[string]any{"ignore": "x"}, `key "ignore": want list, got string`},
		"slice element":    {map[string]any{"ignore": []any{"a", []any{"b"}}}, `key "ignore[1]": want string, got list`},
		"slice number":     {map[string]any{"ignore": []any{"a", 2}}, `key "ignore[1]": want string, got int`},
		"bad duration":     {map[string]any{"timeout": "soon"}, `key "timeout"`},
		"float for uint":   {map[string]any{"jobs": 1.5}, `key "jobs": want uint, got float64`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := s.Decode(tc.tree)
			if !testutils.ErrorIs(t, err, settings.ErrProfile) {
				return
			}
			testutils.ContainsString(t, err.Error(), tc.want)
		})
	}
}

func TestDecode_NullAndKeys(t *testing.T) {
	s := decodeSchema(t)

	_, err := s.Decode(map[string]any{"name": nil})
	if testutils.ErrorIs(t, err, settings.ErrProfile) {
		testutils.ContainsString(t, err.Error(), `key "name": null is not allowed`)
	}
	_, err = s.Decode(map[string]any{"rules": []any{map[string]any{"name": "a", "version": nil}}})
	if testutils.ErrorIs(t, err, settings.ErrProfile) {
		testutils.ContainsString(t, err.Error(), `key "rules[0].version": null is not allowed`)
	}
	_, err = s.Decode(map[string]any{"git": map[any]any{1: "x"}})
	if testutils.ErrorIs(t, err, settings.ErrProfile) {
		testutils.ContainsString(t, err.Error(), `key "git": map key 1 has type int, want string`)
	}
	_, err = s.Decode(map[string]any{
		"git":             map[string]any{"push": true},
		"git.push":        false,
		"git.remote.name": "x",
	})
	if testutils.ErrorIs(t, err, settings.ErrProfile) {
		testutils.ContainsString(t, err.Error(), `key "git.push": given twice`)
	}
}

func TestDecode_NestedDottedAndMapAnyAny(t *testing.T) {
	p := decodeProfile(t, map[string]any{
		"git":             map[any]any{"remote": map[any]any{"name": "up"}},
		"git.remote.port": 2222,
	})
	testutils.Equal(t, "up", p.Get("git.remote.name").Value().String())
	testutils.Equal(t, "2222", p.Get("git.remote.port").Value().String())
}

func TestDecode_NumberShapes(t *testing.T) {
	// yaml/v4 gives int, json gives float64 for the same document.
	for name, jobs := range map[string]any{
		"int": 4, "int8": int8(4), "int64": int64(4), "uint": uint(4),
		"uint64": uint64(4), "json float64": float64(4), "float32": float32(4),
	} {
		t.Run(name, func(t *testing.T) {
			p := decodeProfile(t, map[string]any{"jobs": jobs, "git": map[string]any{"remote": map[string]any{"port": jobs}}})
			testutils.Equal(t, "4", p.Get("jobs").Value().String())
			testutils.Equal(t, "4", p.Get("git.remote.port").Value().String())
		})
	}
	s := decodeSchema(t)
	_, err := s.Decode(map[string]any{"jobs": math.NaN()})
	testutils.ErrorIs(t, err, settings.ErrProfile)
}

func TestDecode_EveryFlatKeyStillDecodes(t *testing.T) {
	s := decodeSchema(t)
	flat := map[string]any{
		"name": "x", "jobs": 2, "timeout": "5m", "ignore": []any{"a", "b"},
		"git.push": true, "git.remote.name": "up", "git.remote.port": 1,
	}
	prefs, err := s.Decode(flat)
	if !testutils.NoError(t, err) {
		return
	}
	// the same values through the string path
	want := settings.NewPreferences(version.Current())
	want.Set("name", "x")
	want.Set("jobs", "2")
	want.Set("timeout", "5m")
	want.Set("ignore", "a\x1fb")
	want.Set("git.push", "true")
	want.Set("git.remote.name", "up")
	want.Set("git.remote.port", "1")
	testutils.Equal(t, len(want.Keys()), len(prefs.Keys()))
	for _, k := range want.Keys() {
		a, _ := want.Value(k)
		b, ok := prefs.Value(k)
		testutils.Assert(t, ok)
		testutils.Assert(t, a.Equal(b))
	}
	p1, err := s.Profile("a", prefs)
	if !testutils.NoError(t, err) {
		return
	}
	p2, err := s.Profile("b", want)
	if !testutils.NoError(t, err) {
		return
	}
	for st := range p1.All() {
		testutils.Equal(t, p2.Get(st.Key()).String(), st.String())
	}
}

func TestDecode_ValidatorsApply(t *testing.T) {
	b, err := decodeSettings{}.Blueprint()
	if !testutils.NoError(t, err) {
		return
	}
	b.AddValidator("name", "no x", func(s settings.Setting) error {
		if s.Value().String() == "x" {
			return errors.New("x not allowed")
		}
		return nil
	})
	s := schemaOf(t, b)
	_, err = s.Decode(map[string]any{"name": "x"})
	if testutils.ErrorIs(t, err, settings.ErrProfile) {
		testutils.ContainsString(t, err.Error(), "x not allowed")
	}
}

func TestDecode_EmptyAndVersion(t *testing.T) {
	s := decodeSchema(t)
	prefs, err := s.Decode(nil)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Len(t, prefs.Keys(), 0)
	p, err := s.Profile("p", prefs)
	if testutils.NoError(t, err) {
		testutils.Equal(t, p.Version(), prefs.SchemaVersion())
	}
}

func TestDecode_Migrated(t *testing.T) {
	bp, err := settings.New(nestedBPRootExt{})
	if !testutils.NoError(t, err) {
		return
	}
	s := schemaOf(t, bp)
	prefs, err := s.Decode(map[string]any{"grp": map[string]any{"old": "m"}})
	if !testutils.NoError(t, err) {
		return
	}
	p, err := s.Profile("p", prefs)
	if testutils.NoError(t, err) {
		testutils.Equal(t, "m", p.Get("grp.new").Value().String())
	}
}

type nestedBPGroupExt struct {
	New settings.String `key:"new" default:"d" mutation:"mutable"`
}

func (s nestedBPGroupExt) Blueprint() (*settings.Blueprint, error) {
	b, err := settings.New(s)
	if err != nil {
		return nil, err
	}
	return b, b.Migrate("old", "new")
}

type nestedBPRootExt struct {
	Grp nestedBPGroupExt
}

func (s nestedBPRootExt) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func TestDecode_NumberForStringHint(t *testing.T) {
	s := decodeSchema(t)
	_, err := s.Decode(map[string]any{"name": 1.10})
	if !testutils.Error(t, err) {
		return
	}
	testutils.Equal(t, `settings: profile: key "name": want string, got float64 (quote the value, for example "1.10")`, err.Error())
}
