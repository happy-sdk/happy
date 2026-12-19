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

type rule struct {
	Name    settings.String                `key:"name" id:"true" desc:"rule name" required:"true"`
	Version settings.String                `key:"version" default:"latest" desc:"rule version"`
	Pinned  settings.Bool                  `key:"pinned"`
	Retries settings.Int                   `key:"retries" default:"3" mutation:"once"`
	Token   settings.String                `key:"token" secret:"true"`
	Tags    settings.List[settings.String] `key:"tags" merge:"union"`
}

type rulesSettings struct {
	Rules settings.List[rule] `key:"rules" desc:"dependency rules" mutation:"mutable"`
	Name  settings.String     `key:"name" default:"acme"`
}

func (s rulesSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func schemaOf(t *testing.T, b *settings.Blueprint) settings.Schema {
	t.Helper()
	s, err := b.Schema("acme.test/mod", version.Current())
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return s
}

func TestList_DeclaredWithTags(t *testing.T) {
	b, err := settings.New(rulesSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	spec, err := b.GetSpec("rules")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, settings.KindList, spec.Kind)
	testutils.Equal(t, settings.SettingMutable, spec.Mutability)
	if !testutils.NotNil(t, spec.Item) {
		return
	}
	testutils.Assert(t, !spec.Item.IsScalar())
	id, ok := spec.Item.IDField()
	testutils.Assert(t, ok)
	testutils.Equal(t, "name", id.Key)
	testutils.Assert(t, id.Required)
	fields := spec.Item.Fields()
	testutils.Len(t, fields, 6)
	testutils.Equal(t, "latest", fields[1].Default)
	testutils.Equal(t, "rule version", fields[1].Desc)
	testutils.Equal(t, settings.KindBool, fields[2].Kind)
	testutils.Equal(t, settings.SettingOnce, fields[3].Mutability)
	testutils.Assert(t, fields[4].Secret)
	testutils.Equal(t, settings.KindList, fields[5].Kind)
	testutils.Equal(t, settings.MergeUnion, fields[5].Merge)
	testutils.Assert(t, fields[5].Item.IsScalar())
	testutils.Equal(t, "", spec.Default)
}

func TestList_SchemaCarriesOneSpec(t *testing.T) {
	def := settings.NewList(rule{Name: "acme/x", Version: "v1"}, rule{Name: "acme/y", Pinned: true})
	b, err := settings.New(rulesSettings{Rules: def})
	if !testutils.NoError(t, err) {
		return
	}
	spec, err := b.GetSpec("rules")
	if !testutils.NoError(t, err) {
		return
	}
	want := `[{"name":"acme/x","version":"v1","pinned":false,"retries":3,"token":"","tags":[]},` +
		`{"name":"acme/y","version":"latest","pinned":true,"retries":3,"token":"","tags":[]}]`
	testutils.Equal(t, want, spec.Default)

	s := schemaOf(t, b)
	p, err := s.Profile("p", nil)
	if !testutils.NoError(t, err) {
		return
	}
	n := 0
	for st := range p.All() {
		n++
		if st.Key() == "rules" {
			testutils.Equal(t, settings.KindList, st.Kind())
			testutils.Equal(t, want, st.String())
		} else {
			testutils.Equal(t, "name", st.Key())
		}
	}
	testutils.Equal(t, 2, n)
}

func TestList_RoundTrip(t *testing.T) {
	l := settings.NewList(rule{Name: "acme/x", Tags: settings.NewList[settings.String]("a", "b")})
	data, err := l.MarshalSetting()
	if !testutils.NoError(t, err) {
		return
	}
	var back settings.List[rule]
	if !testutils.NoError(t, back.UnmarshalSetting(data)) {
		return
	}
	testutils.Equal(t, l.String(), back.String())
	items := back.Items()
	if !testutils.Len(t, items, 1) {
		return
	}
	testutils.Equal(t, "acme/x", string(items[0].Name))
	testutils.Equal(t, 2, items[0].Tags.Len())
	testutils.NoError(t, back.UnmarshalSetting(nil))
	testutils.Equal(t, 0, back.Len())
	testutils.Error(t, back.UnmarshalSetting([]byte(`[{"name":"a"},{"name":"a"}]`)))
	testutils.Error(t, back.UnmarshalSetting([]byte(`{`)))
}

type rootWithList struct {
	Rules settings.List[rule] `key:"rules"`
}

func (s rootWithList) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func TestList_Extend(t *testing.T) {
	b, err := settings.New(rulesSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.NoError(t, b.Extend("grp", rootWithList{})) {
		return
	}
	s := schemaOf(t, b)
	p, err := s.Profile("p", nil)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, p.Has("rules"))
	testutils.Assert(t, p.Has("grp.rules"))
	testutils.Assert(t, !p.Has("grp.rules[0]"))
	testutils.Equal(t, settings.KindList, p.Get("grp.rules").Kind())

	// root extension: same key collides and leaves the blueprint unchanged
	err = b.Extend("", rootWithList{})
	if !testutils.Error(t, err) {
		return
	}
	testutils.Assert(t, strings.Contains(err.Error(), "rules"), err.Error())

	r, err := settings.New(rulesSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, r.Extend("", extraList{}))
	_, err = r.GetSpec("deps")
	testutils.NoError(t, err)
}

type extraList struct {
	Deps settings.List[settings.String] `key:"deps" merge:"union"`
}

func (s extraList) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func TestList_ScalarItems(t *testing.T) {
	b, err := settings.New(extraList{Deps: settings.NewList[settings.String]("a", "b")})
	if !testutils.NoError(t, err) {
		return
	}
	spec, _ := b.GetSpec("deps")
	testutils.Assert(t, spec.Item.IsScalar())
	testutils.Equal(t, settings.KindString, spec.Item.Kind())
	testutils.Equal(t, settings.MergeUnion, spec.Merge)
	testutils.Equal(t, `["a","b"]`, spec.Default)
	_, hasID := spec.Item.IDField()
	testutils.Assert(t, !hasID)
}

type sliceMerge struct {
	A settings.StringSlice `key:"a" merge:"union"`
	B settings.StringSlice `key:"b"`
}

func (s sliceMerge) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func TestMergeTag_StringSlice(t *testing.T) {
	b, err := settings.New(sliceMerge{})
	if !testutils.NoError(t, err) {
		return
	}
	a, _ := b.GetSpec("a")
	bb, _ := b.GetSpec("b")
	testutils.Equal(t, settings.MergeUnion, a.Merge)
	testutils.Equal(t, settings.MergeReplace, bb.Merge)
	testutils.Equal(t, "union", a.Merge.String())
	testutils.Equal(t, "replace", bb.Merge.String())
}

func TestSetDefault_List(t *testing.T) {
	b, err := settings.New(rulesSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	good := settings.NewList(rule{Name: "acme/z"})
	if !testutils.NoError(t, b.SetDefault("rules", &good)) {
		return
	}
	spec, _ := b.GetSpec("rules")
	testutils.Equal(t, good.String(), spec.Default)

	type otherItem struct {
		ID settings.String `id:"true"`
	}
	err = b.SetDefault("rules", ptr(settings.NewList(otherItem{ID: "x"})))
	if testutils.Error(t, err) {
		testutils.Assert(t, strings.Contains(err.Error(), `"rules"`), err.Error())
	}
	err = b.SetDefault("rules", ptr(settings.NewList(rule{})))
	testutils.Error(t, err) // empty id
	err = b.SetDefault("rules", ptr(settings.NewList(rule{Name: "a"}, rule{Name: "a"})))
	testutils.Error(t, err) // duplicate id
	testutils.Error(t, b.SetDefaultFromString("rules", `[{"name":"a","bogus":"x"}]`))
	testutils.Error(t, b.SetDefaultFromString("rules", `[{"name":"a","retries":"x"}]`))
	testutils.Error(t, b.SetDefaultFromString("rules", `{}`))
	testutils.NoError(t, b.SetDefaultFromString("rules", `[{"name":"a","retries":5}]`))
}

type noID struct {
	Name settings.String `key:"name"`
}
type twoIDs struct {
	A settings.String `key:"a" id:"true"`
	B settings.String `key:"b" id:"true"`
}
type listID struct {
	A settings.List[settings.String] `key:"a" id:"true"`
}
type badDefault struct {
	Name settings.String `key:"name" id:"true"`
	N    settings.Int    `key:"n" default:"x"`
}
type node struct {
	Name     settings.String     `key:"name" id:"true"`
	Children settings.List[node] `key:"children"`
}
type viaA struct {
	Name settings.String     `key:"name" id:"true"`
	B    settings.List[viaB] `key:"b"`
}
type viaB struct {
	Name settings.String     `key:"name" id:"true"`
	A    settings.List[viaA] `key:"a"`
}
type okNested struct {
	Name  settings.String     `key:"name" id:"true"`
	Rules settings.List[rule] `key:"rules"`
}
type mergeOnObjects struct {
	L settings.List[rule] `key:"l" merge:"union"`
}
type mergeBogus struct {
	L settings.List[settings.String] `key:"l" merge:"sum"`
}
type mergeOnString struct {
	S settings.String `key:"s" merge:"union"`
}
type tagDefault struct {
	L settings.List[settings.String] `key:"l" default:"a"`
}
type itemMergeOnObjects struct {
	Name settings.String     `key:"name" id:"true"`
	L    settings.List[rule] `key:"l" merge:"union"`
}
type intList struct {
	L settings.List[int] `key:"l"`
}

type holder[T any] struct {
	L settings.List[T] `key:"things"`
}

func (h holder[T]) Blueprint() (*settings.Blueprint, error) { return settings.New(h) }

func TestList_MalformedDeclarations(t *testing.T) {
	cases := []struct {
		name string
		s    settings.Settings
		want []string
	}{
		{"no identity", holder[noID]{}, []string{`"things"`, "no identity field"}},
		{"two identities", holder[twoIDs]{}, []string{`"things"`, "two identity fields", `"b"`}},
		{"non-scalar identity", holder[listID]{}, []string{`"things"`, "identity field", "scalar"}},
		{"bad item default", holder[badDefault]{}, []string{`"things"`, "default"}},
		{"self nesting", holder[node]{}, []string{`"things"`, "children", "its own type"}},
		{"nesting through another", holder[viaA]{}, []string{`"things"`, "its own type"}},
		{"merge on objects", mergeOnObjects{}, []string{`"l"`, "merge"}},
		{"bogus merge", mergeBogus{}, []string{`"l"`, "merge"}},
		{"merge on string", mergeOnString{}, []string{`"s"`, "merge"}},
		{"default tag on list", tagDefault{}, []string{`"l"`, "default"}},
		{"merge on nested object list", holder[itemMergeOnObjects]{}, []string{`"things"`, "merge"}},
		{"item not struct", intList{}, []string{`"l"`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := settings.New(tc.s)
			if !testutils.Error(t, err) {
				return
			}
			for _, w := range tc.want {
				testutils.Assert(t, strings.Contains(err.Error(), w), "want %q in %q", w, err.Error())
			}
		})
	}
	_, err := settings.New(holder[okNested]{})
	testutils.NoError(t, err)
}

func TestItemSchema_Validate(t *testing.T) {
	b, _ := settings.New(rulesSettings{})
	spec, _ := b.GetSpec("rules")
	cases := []struct {
		in   string
		want string // "" valid
	}{
		{`[{"name":"a"},{"name":"b","tags":["x"]}]`, ""},
		{`{}`, `key "list": want list, got map`},
		{`["a"]`, `key "list[0]": want map, got string`},
		{`[{"version":"x"}]`, `no id field "name"`},
		{`[{"name":""}]`, `must not be empty`},
		{`[{"name":"a"},{"name":"a"}]`, `duplicate id`},
		{`[{"name":"a","pinned":"maybe"}]`, `list[a].pinned`},
		{`[{"name":"a","tags":[1,{}]}]`, `list[a].tags[1]`},
		{`[{"name":"a","tags":"x"}]`, `want list`},
	}
	for _, tc := range cases {
		var tr settings.Tree
		if !testutils.NoError(t, tr.UnmarshalJSON([]byte(tc.in))) {
			continue
		}
		err := spec.Item.Validate(tr)
		if tc.want == "" {
			testutils.NoError(t, err, tc.in)
			continue
		}
		if testutils.Error(t, err, tc.in) {
			testutils.Assert(t, strings.Contains(err.Error(), tc.want), "want %q in %q", tc.want, err.Error())
		}
	}
}

func TestSpec_ListNeedsItemSchema(t *testing.T) {
	var b settings.Blueprint
	err := b.AddSpec(settings.SettingSpec{Key: "x", Kind: settings.KindList, Mutability: settings.SettingImmutable})
	testutils.Error(t, err)
}

type groupInItem struct {
	Remote settings.String `key:"remote" default:"origin"`
}

func (groupInItem) Blueprint() (*settings.Blueprint, error) { return nil, nil }

type withGroup struct {
	Name settings.String `key:"name" id:"true"`
	Git  groupInItem     `key:"git"`
}

func TestList_GroupInItem(t *testing.T) {
	b, err := settings.New(holder[withGroup]{L: settings.NewList(withGroup{Name: "a"})})
	if !testutils.NoError(t, err) {
		return
	}
	spec, _ := b.GetSpec("things")
	testutils.Equal(t, `[{"name":"a","git":{"remote":"origin"}}]`, spec.Default)
	var back settings.List[withGroup]
	testutils.NoError(t, back.UnmarshalSetting([]byte(spec.Default)))
	testutils.Equal(t, "origin", string(back.Items()[0].Git.Remote))
}

func ptr[T any](v T) *T { return &v }

func (s mergeOnObjects) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }
func (s mergeBogus) Blueprint() (*settings.Blueprint, error)     { return settings.New(s) }
func (s mergeOnString) Blueprint() (*settings.Blueprint, error)  { return settings.New(s) }
func (s tagDefault) Blueprint() (*settings.Blueprint, error)     { return settings.New(s) }
func (s intList) Blueprint() (*settings.Blueprint, error)        { return settings.New(s) }

type fullItem struct {
	ID      settings.String         `key:"id" id:"true"`
	Count   settings.Uint           `key:"count"`
	Wait    settings.Duration       `key:"wait" default:"5s"`
	Sub     settings.List[okNested] `key:"sub"`
	Git     groupInItem             `key:"git"`
	Pointer *settings.String        `key:"ptr"`
}

type fullItemOK struct {
	ID    settings.String         `key:"id" id:"true"`
	Count settings.Uint           `key:"count"`
	Wait  settings.Duration       `key:"wait" default:"5s"`
	Sub   settings.List[okNested] `key:"sub"`
}

func TestList_AllScalarKindsAndNesting(t *testing.T) {
	inner := okNested{Name: "n", Rules: settings.NewList(rule{Name: "r"})}
	def := settings.NewList(fullItemOK{ID: "a", Count: 2, Sub: settings.NewList(inner)})
	b, err := settings.New(holder[fullItemOK]{L: def})
	if !testutils.NoError(t, err) {
		return
	}
	spec, _ := b.GetSpec("things")
	testutils.Assert(t, strings.Contains(spec.Default, `"wait":"5s"`), spec.Default)
	testutils.Assert(t, strings.Contains(spec.Default, `"count":2`), spec.Default)
	var back settings.List[fullItemOK]
	if !testutils.NoError(t, back.UnmarshalSetting([]byte(spec.Default))) {
		return
	}
	it := back.Items()[0]
	testutils.Equal(t, uint(2), uint(it.Count))
	testutils.Equal(t, "r", string(it.Sub.Items()[0].Rules.Items()[0].Name))
	data, err := back.MarshalSetting()
	testutils.NoError(t, err)
	testutils.Equal(t, spec.Default, string(data))

	_, err = settings.New(holder[fullItem]{})
	if testutils.Error(t, err) {
		testutils.Assert(t, strings.Contains(err.Error(), "things.ptr"), err.Error())
	}
}

type listOfLists struct {
	L settings.List[settings.List[settings.String]] `key:"l"`
}

func (s listOfLists) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

type structNoID struct {
	L settings.List[struct{ A settings.String }] `key:"l"`
}

func (s structNoID) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func TestList_RefusedItemTypes(t *testing.T) {
	_, err := settings.New(listOfLists{})
	if testutils.Error(t, err) {
		testutils.Assert(t, strings.Contains(err.Error(), "list of lists"), err.Error())
	}
	_, err = settings.New(structNoID{})
	testutils.Error(t, err)
}

func TestMergeMode_Bogus(t *testing.T) {
	testutils.Equal(t, "replace", settings.MergeMode(7).String())
}

func TestList_Blueprint_AsSettingsValue(t *testing.T) {
	var l settings.List[settings.String]
	testutils.Equal(t, settings.KindList, l.SettingKind())
	testutils.Equal(t, "", l.String())
	l = settings.NewList[settings.String]("x")
	data, _ := l.MarshalSetting()
	testutils.Equal(t, `["x"]`, string(data))
	testutils.Equal(t, `["x"]`, l.String())
	var l2 settings.List[settings.Bool]
	testutils.NoError(t, l2.UnmarshalSetting([]byte(`[true,false]`)))
	testutils.Equal(t, 2, l2.Len())
	var l3 settings.List[settings.Int]
	testutils.NoError(t, l3.UnmarshalSetting([]byte(`[1,-2]`)))
	testutils.Error(t, l3.UnmarshalSetting([]byte(`["x"]`)))
}

// plainValue is a settings value without SettingKind: it is a string.
type plainValue string

func (p plainValue) String() string                   { return string(p) }
func (p plainValue) MarshalSetting() ([]byte, error)  { return []byte(p), nil }
func (p *plainValue) UnmarshalSetting(b []byte) error { *p = plainValue(b); return nil }

func TestList_ItemKinds(t *testing.T) {
	b, err := settings.New(holder[plainValue]{L: settings.NewList[plainValue]("p")})
	if !testutils.NoError(t, err) {
		return
	}
	spec, _ := b.GetSpec("things")
	testutils.Equal(t, settings.KindString, spec.Item.Kind())
	testutils.Equal(t, `["p"]`, spec.Default)

	b, err = settings.New(rulesSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	spec, _ = b.GetSpec("rules")
	testutils.Equal(t, settings.KindObject, spec.Item.Kind())

	var l settings.List[rule]
	data, err := l.MarshalSetting()
	testutils.NoError(t, err)
	testutils.Equal(t, 0, len(data))
}

func TestList_ErrorsOnMalformedItemType(t *testing.T) {
	l := settings.NewList(noID{Name: "a"})
	_, err := l.Tree()
	testutils.Error(t, err)
	testutils.Equal(t, "", l.String())
	_, err = l.MarshalSetting()
	testutils.Error(t, err)
	testutils.Error(t, l.UnmarshalSetting([]byte(`[{"name":"a"}]`)))
}

func TestList_ScalarRoundTripsOfEveryKind(t *testing.T) {
	var u settings.List[settings.Uint]
	testutils.NoError(t, u.UnmarshalSetting([]byte(`[1,18446744073709551615]`)))
	testutils.Equal(t, `[1,18446744073709551615]`, u.String())
	testutils.Error(t, u.UnmarshalSetting([]byte(`[-1]`)))
	testutils.Error(t, u.UnmarshalSetting([]byte(`[true]`)))
	var d settings.List[settings.Duration]
	testutils.NoError(t, d.UnmarshalSetting([]byte(`["1s"]`)))
	testutils.Equal(t, `["1s"]`, d.String())
	testutils.Error(t, d.UnmarshalSetting([]byte(`["soon"]`)))
	testutils.Error(t, d.UnmarshalSetting([]byte(`[1.5]`)))
	var b settings.List[settings.Bool]
	testutils.Equal(t, 0, b.Len())
	testutils.NoError(t, b.UnmarshalSetting([]byte(`["true"]`)))
	testutils.Equal(t, `[true]`, b.String())
	testutils.Error(t, b.UnmarshalSetting([]byte(`["maybe"]`)))
}

func TestList_NestedValidationErrors(t *testing.T) {
	var l settings.List[okNested]
	testutils.Error(t, l.UnmarshalSetting([]byte(`[{"name":"a","rules":[{"name":""}]}]`)))
	testutils.Error(t, l.UnmarshalSetting([]byte(`[{"name":"a","rules":[{"name":"x","tags":[true,[1]]}]}]`)))
	var g settings.List[withGroup]
	testutils.Error(t, g.UnmarshalSetting([]byte(`[{"name":"a","git":[]}]`)))
	testutils.Error(t, g.UnmarshalSetting([]byte(`[{"name":"a","git":{"remote":{}}}]`)))
	testutils.NoError(t, g.UnmarshalSetting([]byte(`[{"name":"a","git":{}}]`)))
}

func TestSettingItemSchema(t *testing.T) {
	schema := schemaOf(t, mustBlueprint(t, rulesSettings{}))
	p, err := schema.Profile("p", nil)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Nil(t, p.Get("name").ItemSchema())
	is := p.Get("rules").ItemSchema()
	if !testutils.NotNil(t, is) {
		return
	}
	id, ok := is.IDField()
	testutils.Assert(t, ok)
	testutils.Equal(t, "name", id.Key)
	var desc string
	for _, f := range is.Fields() {
		if f.Key == "version" {
			desc = f.Desc
		}
	}
	testutils.Equal(t, "rule version", desc)
}

func mustBlueprint(t *testing.T, s settings.Settings) *settings.Blueprint {
	t.Helper()
	b, err := s.Blueprint()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return b
}
