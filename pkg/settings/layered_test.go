// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package settings_test

import (
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
)

type layRule struct {
	Name    settings.String                `key:"name" id:"true" mutation:"mutable"`
	Version settings.String                `key:"version" default:"latest" mutation:"mutable"`
	Kind    settings.String                `key:"kind" default:"go" mutation:"mutable"`
	Tags    settings.List[settings.String] `key:"tags" merge:"union" mutation:"mutable"`
}

type laySettings struct {
	Mode    settings.String                `key:"mode,save" default:"fast" mutation:"mutable"`
	Retries settings.Int                   `key:"retries,save" default:"1" mutation:"mutable"`
	Rules   settings.List[layRule]         `key:"rules,save" mutation:"mutable"`
	Names   settings.List[settings.String] `key:"names,save" merge:"union" mutation:"mutable"`
	Paths   settings.List[settings.String] `key:"paths,save" mutation:"mutable"`
}

func (s laySettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func layProfile(t *testing.T, base, project map[string]any) *settings.Profile {
	t.Helper()
	b, err := settings.New(laySettings{
		Rules: settings.NewList(layRule{Name: "acme/a", Version: "1"}),
		Names: settings.NewList[settings.String]("n1"),
		Paths: settings.NewList[settings.String]("p1"),
	})
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	s := schemaOf(t, b)
	mk := func(m map[string]any) *settings.Preferences {
		p := settings.NewPreferences(version.Current())
		for k, v := range m {
			if !testutils.NoError(t, p.SetValue(k, v)) {
				t.FailNow()
			}
		}
		return p
	}
	p, err := s.LayeredProfile("proj",
		settings.Source{Name: "base", Preferences: mk(base)},
		settings.Source{Name: "project", Preferences: mk(project)})
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return p
}

func layBase() map[string]any {
	return map[string]any{
		"mode": "slow",
		"rules": []any{
			map[string]any{"name": "acme/a", "kind": "rust"},
			map[string]any{"name": "acme/b", "version": "2"},
		},
		"names": []any{"n2", "n1"},
		"paths": []any{"p2"},
	}
}

func layProject() map[string]any {
	return map[string]any{
		"retries": 5,
		"rules": []any{
			map[string]any{"name": "acme/b", "kind": "c", "tags": []any{"x"}},
			"acme/c",
		},
		"names": []any{"n3", "n2"},
		"paths": []any{"p3"},
	}
}

func TestLayered_ScalarProvenance(t *testing.T) {
	p := layProfile(t, layBase(), layProject())
	testutils.Equal(t, "slow", p.Get("mode").Value().String())
	testutils.Equal(t, "base", p.Get("mode").Source())
	testutils.Equal(t, "5", p.Get("retries").Value().String())
	testutils.Equal(t, "project", p.Get("retries").Source())

	b, err := settings.New(laySettings{})
	if !testutils.NoError(t, err) {
		return
	}
	s := schemaOf(t, b)
	d, err := s.LayeredProfile("x")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "default", d.Get("mode").Source())
}

func TestLayered_ListMergeByIdentityAndProvenance(t *testing.T) {
	p := layProfile(t, layBase(), layProject())
	rules := p.Get("rules")
	var ids []string
	for _, it := range rules.Items() {
		ids = append(ids, it.ID())
	}
	testutils.Equal(t, "acme/a,acme/b,acme/c", strings.Join(ids, ","))

	a, _ := rules.Item("acme/a")
	testutils.Equal(t, "default", a.Source())
	testutils.Equal(t, "default", a.FieldSource("version"))
	testutils.Equal(t, "base", a.FieldSource("kind"))
	v, _ := a.Field("version")
	testutils.Equal(t, "1", treeStr(v))
	k, _ := a.Field("kind")
	testutils.Equal(t, "rust", treeStr(k))

	b, _ := rules.Item("acme/b")
	testutils.Equal(t, "base", b.Source())
	testutils.Equal(t, "base", b.FieldSource("version"))
	testutils.Equal(t, "project", b.FieldSource("kind"))
	testutils.Equal(t, "project", b.FieldSource("tags"))
	v, _ = b.Field("version")
	testutils.Equal(t, "2", treeStr(v))
	k, _ = b.Field("kind")
	testutils.Equal(t, "c", treeStr(k))

	c, _ := rules.Item("acme/c")
	testutils.Equal(t, "project", c.Source())
	v, _ = c.Field("version")
	testutils.Equal(t, "latest", treeStr(v))
	testutils.Equal(t, "default", c.FieldSource("version"))
	testutils.Equal(t, "project", rules.Source())
}

func treeStr(t settings.Tree) string {
	s, _ := t.StringValue()
	return s
}

func TestLayered_PlainListsFollowMergeTag(t *testing.T) {
	p := layProfile(t, layBase(), layProject())
	// union: order of first appearance across default, base, project
	names := p.Get("names")
	var got []string
	for _, it := range names.Items() {
		got = append(got, it.ID())
	}
	testutils.Equal(t, "n1,n2,n3", strings.Join(got, ","))
	n1, _ := names.Item("n1")
	testutils.Equal(t, "default", n1.Source())
	n2, _ := names.Item("n2")
	testutils.Equal(t, "base", n2.Source())
	n3, _ := names.Item("n3")
	testutils.Equal(t, "project", n3.Source())

	// replace: the last source wins whole
	paths := p.Get("paths").Items()
	if !testutils.Len(t, paths, 1) {
		return
	}
	testutils.Equal(t, "p3", paths[0].ID())
	testutils.Equal(t, "project", paths[0].Source())
}

func TestLayered_NoRemovalByHigherSource(t *testing.T) {
	// a source that omits an item of a lower one does not remove it
	p := layProfile(t, layBase(), map[string]any{"rules": []any{"acme/c"}})
	for _, id := range []string{"acme/a", "acme/b", "acme/c"} {
		_, ok := p.Get("rules").Item(id)
		testutils.Assert(t, ok, "item %s", id)
	}
	// removing an item of a lower source on the profile is refused
	err := p.RemoveItem("rules", "acme/a")
	errHas(t, err, `rules[acme/a]`, `"default"`, "cannot be removed")
	err = p.RemoveItem("rules", "acme/b")
	errHas(t, err, `rules[acme/b]`, `"base"`)
	// an item of the writable source can be removed
	testutils.NoError(t, p.RemoveItem("rules", "acme/c"))
	_, ok := p.Get("rules").Item("acme/c")
	testutils.Assert(t, !ok)
}

func TestLayered_PreferencesExcludeBaseValues(t *testing.T) {
	p := layProfile(t, layBase(), layProject())
	prefs := p.Preferences()
	testutils.Equal(t, "names,paths,retries,rules", strings.Join(prefs.Keys(), ","))
	rules, _ := prefs.Value("rules")
	// acme/a has nothing from the project; acme/b only its own fields; acme/c whole
	testutils.Equal(t, 2, rules.Len())
	items := rules.Items()
	testutils.Equal(t, "acme/b", treeStr(mustGet(t, items[0], "name")))
	_, hasVersion := items[0].Get("version")
	testutils.Assert(t, !hasVersion, "base field of acme/b was copied")
	testutils.Equal(t, "c", treeStr(mustGet(t, items[0], "kind")))
	testutils.Equal(t, "acme/c", treeStr(mustGet(t, items[1], "name")))

	// a change on the profile belongs to the writable source and is saved
	testutils.NoError(t, p.Set("mode", "turbo"))
	testutils.Equal(t, "project", p.Get("mode").Source())
	testutils.NoError(t, p.SetItemField("rules", "acme/a", "version", "9"))
	a, _ := p.Get("rules").Item("acme/a")
	testutils.Equal(t, "project", a.FieldSource("version"))
	testutils.Equal(t, "base", a.FieldSource("kind"))
	testutils.Equal(t, "default", a.Source())
	prefs = p.Preferences()
	testutils.Equal(t, "turbo", func() string { v, _ := prefs.Value("mode"); return treeStr(v) }())
	rules, _ = prefs.Value("rules")
	testutils.Equal(t, 3, rules.Len())
	_, hasKind := rules.Items()[0].Get("kind")
	testutils.Assert(t, !hasKind, "base field kind was copied")

	// the saved values loaded over the same base give the same profile
	b, err := settings.New(laySettings{
		Rules: settings.NewList(layRule{Name: "acme/a", Version: "1"}),
		Names: settings.NewList[settings.String]("n1"),
		Paths: settings.NewList[settings.String]("p1"),
	})
	if !testutils.NoError(t, err) {
		return
	}
	base := settings.NewPreferences(version.Current())
	for k, v := range layBase() {
		testutils.NoError(t, base.SetValue(k, v))
	}
	qs := schemaOf(t, b)
	q, err := qs.LayeredProfile("proj",
		settings.Source{Name: "base", Preferences: base},
		settings.Source{Name: "project", Preferences: prefs})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, p.Get("rules").Tree().Equal(q.Get("rules").Tree()))
	testutils.Equal(t, "turbo", q.Get("mode").Value().String())
}

func mustGet(t *testing.T, tr settings.Tree, key string) settings.Tree {
	t.Helper()
	v, ok := tr.Get(key)
	testutils.Assert(t, ok, "missing %s", key)
	return v
}

func TestLayered_Errors(t *testing.T) {
	b, err := settings.New(laySettings{})
	if !testutils.NoError(t, err) {
		return
	}
	s := schemaOf(t, b)
	prefs := settings.NewPreferences(version.Current())
	_, err = s.LayeredProfile("x", settings.Source{Name: "", Preferences: prefs})
	errHas(t, err, "no name")
	_, err = s.LayeredProfile("x", settings.Source{Name: "default"})
	errHas(t, err, `"default"`, "reserved")
	_, err = s.LayeredProfile("x", settings.Source{Name: "a"}, settings.Source{Name: "a"})
	errHas(t, err, `"a"`)
	_, err = s.LayeredProfile("x", settings.Source{Name: "a", Preferences: settings.NewPreferences("v9.9.9")})
	errHas(t, err, `"a"`, "version")

	bad := settings.NewPreferences(version.Current())
	bad.Set("nope", "x")
	_, err = s.LayeredProfile("x", settings.Source{Name: "a", Preferences: bad})
	errHas(t, err, "nope")

	bad = settings.NewPreferences(version.Current())
	testutils.NoError(t, bad.SetValue("rules", []any{map[string]any{"name": "a", "bogus": "x"}}))
	_, err = s.LayeredProfile("x", settings.Source{Name: "a", Preferences: bad})
	errHas(t, err, "rules[a].bogus")

	bad = settings.NewPreferences(version.Current())
	testutils.NoError(t, bad.SetValue("rules", []any{"a", "a"}))
	_, err = s.LayeredProfile("x", settings.Source{Name: "a", Preferences: bad})
	errHas(t, err, "duplicate id")

	// a merged item that breaks a rule of the field is refused with the key
	over := settings.NewPreferences(version.Current())
	testutils.NoError(t, over.SetValue("retries", "many"))
	_, err = s.LayeredProfile("x", settings.Source{Name: "a", Preferences: over})
	errHas(t, err, "retries")
}

func TestLayered_OneSourceMatchesProfile(t *testing.T) {
	b, err := settings.New(laySettings{Rules: settings.NewList(layRule{Name: "acme/a"})})
	if !testutils.NoError(t, err) {
		return
	}
	s := schemaOf(t, b)
	prefs := settings.NewPreferences(version.Current())
	testutils.NoError(t, prefs.SetValue("rules", []any{"acme/z"}))
	p, err := s.Profile("p", prefs)
	if !testutils.NoError(t, err) {
		return
	}
	// one source replaces the default list, as before
	testutils.Equal(t, 1, len(p.Get("rules").Items()))
	testutils.Equal(t, "p", p.Get("rules").Source())
	l, err := s.LayeredProfile("p", settings.Source{Name: "file", Preferences: prefs})
	if !testutils.NoError(t, err) {
		return
	}
	// layered, the default is the first source and the item is added to it
	testutils.Equal(t, 2, len(l.Get("rules").Items()))
}

type layOpts struct {
	Level settings.String `key:"level" default:"low" mutation:"mutable"`
	Jobs  settings.Int    `key:"jobs" default:"1" mutation:"mutable"`
}

func (s layOpts) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

type layNested struct {
	Name settings.String                `key:"name" id:"true" mutation:"mutable"`
	Opts layOpts                        `key:"opts"`
	Subs settings.List[layRule]         `key:"subs" mutation:"mutable"`
	Tags settings.List[settings.String] `key:"tags" merge:"union" mutation:"mutable"`
}

type layNestedSettings struct {
	Items settings.List[layNested] `key:"items,save" mutation:"mutable"`
}

func (s layNestedSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func TestLayered_NestedFieldsMergePerField(t *testing.T) {
	b, err := settings.New(layNestedSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	s := schemaOf(t, b)
	base := settings.NewPreferences(version.Current())
	testutils.NoError(t, base.SetValue("items", []any{map[string]any{
		"name": "a",
		"opts": map[string]any{"level": "high"},
		"subs": []any{map[string]any{"name": "s1", "kind": "c"}},
		"tags": []any{"t1"},
	}}))
	// a list saved by format 1 is its JSON text
	top := settings.NewPreferences(version.Current())
	top.Set("items", `[{"name":"a","opts":{"jobs":4},"subs":[{"name":"s1","version":"2"},"s2"],"tags":["t2","t1"]}]`)
	p, err := s.LayeredProfile("p",
		settings.Source{Name: "base", Preferences: base},
		settings.Source{Name: "top", Preferences: top})
	if !testutils.NoError(t, err) {
		return
	}
	it, ok := p.Get("items").Item("a")
	if !testutils.Assert(t, ok) {
		return
	}
	opts := mustGet(t, it.Tree(), "opts")
	testutils.Equal(t, "high", treeStr(mustGet(t, opts, "level")))
	jobs, _ := mustGet(t, opts, "jobs").IntValue()
	testutils.Equal(t, int64(4), jobs)
	subs := mustGet(t, it.Tree(), "subs")
	testutils.Equal(t, 2, subs.Len())
	s1 := subs.Items()[0]
	testutils.Equal(t, "c", treeStr(mustGet(t, s1, "kind")))
	testutils.Equal(t, "2", treeStr(mustGet(t, s1, "version")))
	testutils.Equal(t, 2, mustGet(t, it.Tree(), "tags").Len())
	testutils.Equal(t, "base", it.Source())
	testutils.Equal(t, "top", it.FieldSource("opts"))
	testutils.Equal(t, "default", it.FieldSource("nothing"))

	// only the top source's parts are saved
	saved, _ := p.Preferences().Value("items")
	o := saved.Items()[0]
	testutils.Equal(t, 4, len(o.Fields()))
}

func TestLayered_MergeShapeErrors(t *testing.T) {
	b, err := settings.New(layNestedSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	s := schemaOf(t, b)
	base := settings.NewPreferences(version.Current())
	testutils.NoError(t, base.SetValue("items", []any{"a"}))
	cases := map[string]struct {
		val  any
		want string
	}{
		"not a list":     {"x", `key "items"`},
		"item not a map": {[]any{[]any{"x"}}, `key "items"`},
		"opts not a map": {[]any{map[string]any{"name": "a", "opts": "x"}}, `items[a].opts`},
		"subs not list":  {[]any{map[string]any{"name": "a", "subs": "x"}}, `items[a].subs`},
		"unknown nested": {[]any{map[string]any{"name": "a", "opts": map[string]any{"zzz": 1}}}, `items[a].opts.zzz`},
		"tag not plain":  {[]any{map[string]any{"name": "a", "tags": []any{[]any{"q"}}}}, `tags[0]`},
		"unknown new":    {[]any{map[string]any{"name": "b", "zzz": 1}}, `items[b].zzz`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			top := settings.NewPreferences(version.Current())
			if str, ok := tc.val.(string); ok {
				top.Set("items", str)
			} else {
				testutils.NoError(t, top.SetValue("items", tc.val))
			}
			_, err := s.LayeredProfile("p",
				settings.Source{Name: "base", Preferences: base},
				settings.Source{Name: "top", Preferences: top})
			errHas(t, err, tc.want)
		})
	}
}
