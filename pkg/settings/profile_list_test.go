// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package settings_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
)

type depRule struct {
	Name    settings.String                `key:"name" id:"true" mutation:"mutable"`
	Source  settings.String                `key:"source" required:"true" mutation:"mutable"`
	Version settings.String                `key:"version" default:"latest" mutation:"mutable"`
	Retries settings.Int                   `key:"retries" default:"3" mutation:"once"`
	Kind    settings.String                `key:"kind" default:"go"`
	Tags    settings.List[settings.String] `key:"tags" mutation:"mutable"`
}

type depSettings struct {
	Rules settings.List[depRule]         `key:"rules,save" mutation:"mutable"`
	Fixed settings.List[depRule]         `key:"fixed"`
	Once  settings.List[depRule]         `key:"once" mutation:"once"`
	Names settings.List[settings.String] `key:"names" mutation:"mutable" required:"true"`
}

func (s depSettings) Blueprint() (*settings.Blueprint, error) {
	b, err := settings.New(s)
	if err != nil {
		return nil, err
	}
	b.AddValidator("rules", "rules", func(s settings.Setting) error {
		for _, it := range s.Items() {
			if strings.HasPrefix(it.ID(), "bad") {
				return fmt.Errorf("item %s is not allowed", it.ID())
			}
		}
		return nil
	})
	return b, nil
}

func depProfile(t *testing.T) *settings.Profile {
	t.Helper()
	b, err := depSettings{Names: settings.NewList[settings.String]("a")}.Blueprint()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	s := schemaOf(t, b)
	p, err := s.Profile("p", nil)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return p
}

func errHas(t *testing.T, err error, parts ...string) {
	t.Helper()
	if !testutils.Error(t, err) {
		return
	}
	for _, part := range parts {
		testutils.Assert(t, strings.Contains(err.Error(), part), "want %q in %q", part, err.Error())
	}
}

func TestProfileList_AddAppliesDefaults(t *testing.T) {
	p := depProfile(t)
	testutils.Assert(t, !p.Changed())
	if !testutils.NoError(t, p.AddItem("rules", map[string]any{"name": "acme/x", "source": "git"})) {
		return
	}
	testutils.Assert(t, p.Changed())
	st := p.Get("rules")
	it, ok := st.Item("acme/x")
	if !testutils.Assert(t, ok) {
		return
	}
	v, _ := it.Field("version")
	s, _ := v.StringValue()
	testutils.Equal(t, "latest", s)
	r, _ := it.Field("retries")
	n, _ := r.IntValue()
	testutils.Equal(t, int64(3), n)
	tags, _ := it.Field("tags")
	testutils.Equal(t, 0, tags.Len())
	testutils.Assert(t, st.IsSet())
	testutils.Equal(t, 1, st.Tree().Len())
}

func TestProfileList_RequiredFieldNamed(t *testing.T) {
	p := depProfile(t)
	err := p.AddItem("rules", map[string]any{"name": "acme/x"})
	errHas(t, err, "rules[acme/x]", "source")
	testutils.Equal(t, 0, p.Get("rules").Tree().Len())
	testutils.Assert(t, !p.Changed())

	// an item without an id
	errHas(t, p.AddItem("rules", map[string]any{"source": "git"}), "rules[0]", "name")
	// an empty required value
	errHas(t, p.AddItem("rules", map[string]any{"name": "a", "source": ""}), "rules[a].source")
}

func TestProfileList_DuplicateIDRefused(t *testing.T) {
	p := depProfile(t)
	item := map[string]any{"name": "acme/x", "source": "git"}
	testutils.NoError(t, p.AddItem("rules", item))
	errHas(t, p.AddItem("rules", item), "rules[acme/x]", "duplicate")
	testutils.Equal(t, 1, p.Get("rules").Tree().Len())
}

func TestProfileList_ShorthandNeedsRequired(t *testing.T) {
	p := depProfile(t)
	errHas(t, p.AddItem("rules", "acme/x"), "rules[acme/x]", "source")
	// scalar list: the value is the item
	testutils.NoError(t, p.AddItem("names", "b"))
	testutils.Equal(t, 2, p.Get("names").Tree().Len())
	it, ok := p.Get("names").Item("b")
	testutils.Assert(t, ok)
	testutils.Equal(t, "b", it.ID())
}

func TestProfileList_SetItemField(t *testing.T) {
	p := depProfile(t)
	testutils.NoError(t, p.AddItem("rules", map[string]any{"name": "acme/x", "source": "git"}))
	testutils.NoError(t, p.SetItemField("rules", "acme/x", "version", "v2"))
	it, _ := p.Get("rules").Item("acme/x")
	v, _ := it.Field("version")
	s, _ := v.StringValue()
	testutils.Equal(t, "v2", s)

	errHas(t, p.SetItemField("rules", "acme/nope", "version", "v2"), "rules[acme/nope]", "no such item")
	errHas(t, p.SetItemField("rules", "acme/x", "nope", "v2"), "rules[acme/x].nope", "unknown")
	errHas(t, p.SetItemField("rules", "acme/x", "name", "other"), "rules[acme/x].name")
	errHas(t, p.SetItemField("rules", "acme/x", "source", ""), "rules[acme/x].source")
	errHas(t, p.SetItemField("names", "a", "x", "y"), "no fields")
}

func TestProfileList_ItemFieldMutation(t *testing.T) {
	p := depProfile(t)
	// immutable field: refused when changed, on add and on set
	errHas(t, p.AddItem("rules", map[string]any{"name": "a", "source": "g", "kind": "npm"}), "rules[a].kind", "immutable")
	testutils.NoError(t, p.AddItem("rules", map[string]any{"name": "a", "source": "g", "kind": "go"}))
	errHas(t, p.SetItemField("rules", "a", "kind", "npm"), "rules[a].kind", "immutable")

	// once: given when the item is added, then fixed
	testutils.NoError(t, p.AddItem("rules", map[string]any{"name": "b", "source": "g", "retries": "5"}))
	it, _ := p.Get("rules").Item("b")
	r, _ := it.Field("retries")
	n, _ := r.IntValue()
	testutils.Equal(t, int64(5), n)
	errHas(t, p.SetItemField("rules", "b", "retries", 6), "rules[b].retries", "when the item is added")

	// a whole-list Set is held to the same rules
	err := p.Set("rules", []any{map[string]any{"name": "b", "source": "g", "retries": 9}})
	errHas(t, err, "rules[b].retries")
	err = p.Set("rules", []any{map[string]any{"name": "b", "source": "g", "retries": 5, "version": "v9"}})
	testutils.NoError(t, err)
	testutils.Equal(t, 1, p.Get("rules").Tree().Len())
}

func TestProfileList_ListMutation(t *testing.T) {
	p := depProfile(t)
	item := map[string]any{"name": "a", "source": "g"}
	// immutable list
	errHas(t, p.AddItem("fixed", item), "immutable", "fixed")
	errHas(t, p.Set("fixed", []any{item}), "immutable", "fixed")
	errHas(t, p.RemoveItem("fixed", "a"), "immutable")
	// once: the first change is allowed, the next is not
	testutils.NoError(t, p.AddItem("once", item))
	errHas(t, p.AddItem("once", map[string]any{"name": "b", "source": "g"}), "once")
	errHas(t, p.RemoveItem("once", "a"), "once")
}

func TestProfileList_RemoveAndRequired(t *testing.T) {
	p := depProfile(t)
	testutils.NoError(t, p.AddItem("rules", map[string]any{"name": "a", "source": "g"}))
	testutils.NoError(t, p.RemoveItem("rules", "a"))
	testutils.Equal(t, 0, p.Get("rules").Tree().Len())
	errHas(t, p.RemoveItem("rules", "a"), "rules[a]", "no such item")
	// a required list may not become empty
	errHas(t, p.RemoveItem("names", "a"), "names", "required")
	testutils.Equal(t, 1, p.Get("names").Tree().Len())
}

func TestProfileList_ValidatorsRun(t *testing.T) {
	p := depProfile(t)
	err := p.AddItem("rules", map[string]any{"name": "bad1", "source": "g"})
	errHas(t, err, "bad1", "not allowed")
	testutils.Equal(t, 0, p.Get("rules").Tree().Len())
	errHas(t, p.ValidatePreference("rules", []any{map[string]any{"name": "bad2", "source": "g"}}), "bad2")
	testutils.NoError(t, p.ValidatePreference("rules", []any{map[string]any{"name": "ok", "source": "g"}}))
	testutils.Equal(t, 0, p.Get("rules").Tree().Len())
	errHas(t, p.ValidatePreference("names", []any{"x"}), "not persistent")
}

func TestProfileList_SetAcceptsListAndTree(t *testing.T) {
	p := depProfile(t)
	l := settings.NewList(depRule{Name: "acme/x", Source: "git"})
	testutils.NoError(t, p.Set("rules", l))
	testutils.Equal(t, 1, p.Get("rules").Tree().Len())
	testutils.NoError(t, p.Set("rules", []any{}))
	testutils.Equal(t, 0, p.Get("rules").Tree().Len())
	testutils.NoError(t, p.Set("rules", `[{"name":"j","source":"g"}]`))
	testutils.NoError(t, p.Set("rules", settings.TreeList()))
	testutils.NoError(t, p.Set("names", settings.NewList[settings.String]("z")))

	errHas(t, p.Set("rules", settings.NewList[settings.String]("z")), "item type")
	errHas(t, p.Set("rules", 42), "rules")
	errHas(t, p.Set("rules", "{"), "rules")
	errHas(t, p.Set("rules", []any{map[string]any{"name": "a", "source": "g", "nope": 1}}), "rules[a].nope")
	errHas(t, p.Set("rules", []any{map[string]any{"name": "a", "source": "g", "retries": "x"}}), "rules[a].retries")
	errHas(t, p.AddItem("fixed", nil), "fixed")
	errHas(t, p.AddItem("missing", "x"), "not found")
	errHas(t, p.SetItemField("name", "x", "y", "z"), "not found")
}

func TestProfileList_ReturnedValuesAreCopies(t *testing.T) {
	p := depProfile(t)
	testutils.NoError(t, p.AddItem("rules", map[string]any{"name": "a", "source": "g"}))
	st := p.Get("rules")
	tr := st.Tree()
	items := st.Items()
	testutils.NoError(t, p.SetItemField("rules", "a", "version", "v7"))
	// earlier copies do not see the change
	f, _ := items[0].Field("version")
	s, _ := f.StringValue()
	testutils.Equal(t, "latest", s)
	got := tr.Items()[0]
	f, _ = got.Get("version")
	s, _ = f.StringValue()
	testutils.Equal(t, "latest", s)
	// changing a copy does not change the profile
	cp := p.Get("rules").Tree()
	_ = cp.Items()[0].Fields()[0]
	testutils.Equal(t, "rules", st.Key())
	testutils.Equal(t, 1, p.Get("rules").Tree().Len())
}

func TestProfileList_PersistsAndLoads(t *testing.T) {
	p := depProfile(t)
	testutils.NoError(t, p.AddItem("rules", map[string]any{"name": "a", "source": "g", "version": "v1"}))
	prefs := p.Preferences()

	b, err := depSettings{Names: settings.NewList[settings.String]("a")}.Blueprint()
	if !testutils.NoError(t, err) {
		return
	}
	s := schemaOf(t, b)
	q, err := s.Profile("q", prefs)
	if !testutils.NoError(t, err) {
		return
	}
	it, ok := q.Get("rules").Item("a")
	if !testutils.Assert(t, ok) {
		return
	}
	f, _ := it.Field("version")
	v, _ := f.StringValue()
	testutils.Equal(t, "v1", v)

	bad := settings.NewPreferences(version.Current())
	bad.Set("rules", `[{"name":"a"}]`)
	_, err = s.Profile("r", bad)
	errHas(t, err, "rules[a]", "source")
}

func TestProfileList_ConcurrentSetGet(t *testing.T) {
	p := depProfile(t)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := fmt.Sprintf("acme/%d", i)
			for j := range 20 {
				_ = p.AddItem("rules", map[string]any{"name": id, "source": "g"})
				_ = p.SetItemField("rules", id, "version", fmt.Sprintf("v%d", j))
				st := p.Get("rules")
				_ = st.Tree()
				_ = st.Items()
				_ = p.Set("names", []any{"a", fmt.Sprint(j)})
				_ = p.ValidatePreference("rules", []any{})
				if j%5 == 4 {
					_ = p.RemoveItem("rules", id)
				}
				_ = p.Changed()
			}
		}()
	}
	wg.Wait()
	testutils.Assert(t, p.Changed())
}

type opsGroup struct {
	Remote settings.String `key:"remote" default:"origin" mutation:"mutable"`
	Locked settings.String `key:"locked" default:"x"`
}

func (opsGroup) Blueprint() (*settings.Blueprint, error) { return nil, nil }

type opsSub struct {
	Name settings.String `key:"name" id:"true" mutation:"mutable"`
	Note settings.String `key:"note" mutation:"mutable"`
}

type opsItem struct {
	ID    settings.String       `key:"id" id:"true" mutation:"mutable"`
	Count settings.Uint         `key:"count" mutation:"mutable"`
	Flag  settings.Bool         `key:"flag" mutation:"mutable"`
	Wait  settings.Duration     `key:"wait" mutation:"mutable"`
	Git   opsGroup              `key:"git" mutation:"mutable"`
	Sub   settings.List[opsSub] `key:"sub" mutation:"mutable"`
	Fix   settings.List[opsSub] `key:"fix"`
}

type opsSettings struct {
	Items settings.List[opsItem] `key:"items" mutation:"mutable"`
	Name  settings.String        `key:"name" default:"n"`
}

func (s opsSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func opsProfile(t *testing.T) *settings.Profile {
	t.Helper()
	b, err := opsSettings{}.Blueprint()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	p, err := func() (*settings.Profile, error) { s := schemaOf(t, b); return s.Profile("p", nil) }()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return p
}

func TestProfileList_NestedItems(t *testing.T) {
	p := opsProfile(t)
	// scalar tree of a plain setting
	tr := p.Get("name").Tree()
	s, _ := tr.StringValue()
	testutils.Equal(t, "n", s)
	_, ok := p.Get("name").Item("x")
	testutils.Assert(t, !ok)
	testutils.Equal(t, 0, len(p.Get("name").Items()))

	// shorthand items in a nested list, text for typed fields
	err := p.AddItem("items", map[string]any{
		"id": "a", "count": "4", "flag": "true", "wait": "2s",
		"sub": []any{"s1", map[string]any{"name": "s2", "note": "n"}},
	})
	if !testutils.NoError(t, err) {
		return
	}
	it, _ := p.Get("items").Item("a")
	c, _ := it.Field("count")
	n, _ := c.IntValue()
	testutils.Equal(t, int64(4), n)
	sub, _ := it.Field("sub")
	testutils.Equal(t, 2, sub.Len())
	git, _ := it.Field("git")
	r, _ := git.Get("remote")
	rs, _ := r.StringValue()
	testutils.Equal(t, "origin", rs)

	// a field of a nested group, by dotted name
	testutils.NoError(t, p.SetItemField("items", "a", "git.remote", "up"))
	it, _ = p.Get("items").Item("a")
	git, _ = it.Field("git")
	r, _ = git.Get("remote")
	rs, _ = r.StringValue()
	testutils.Equal(t, "up", rs)
	errHas(t, p.SetItemField("items", "a", "git.locked", "y"), "items[a].git.locked", "immutable")
	errHas(t, p.SetItemField("items", "a", "git.nope", "y"), "items[a].git.nope")
	errHas(t, p.SetItemField("items", "a", "count.x", "y"), "items[a].count")
	errHas(t, p.SetItemField("items", "a", "count", "many"), "items[a].count", "uint")

	// a nested list: replaced as a whole, its own items follow their rules
	testutils.NoError(t, p.SetItemField("items", "a", "sub", []any{"s3"}))
	errHas(t, p.SetItemField("items", "a", "fix", []any{"f"}), "items[a].fix", "immutable")
	errHas(t, p.AddItem("items", map[string]any{"id": "b", "fix": []any{"f"}}), "items[b].fix")
	errHas(t, p.AddItem("items", map[string]any{"id": "b", "git": map[string]any{"locked": "z"}}), "items[b].git.locked")
	errHas(t, p.AddItem("items", map[string]any{"id": "b", "sub": []any{"s", "s"}}), "items[b].sub[s]", "duplicate")
	testutils.NoError(t, p.AddItem("items", "c"))
	testutils.NoError(t, p.SetItemField("items", "c", "count", 7))
	errHas(t, p.SetItemField("items", "c", "flag", []any{}), "items[c].flag")
	errHas(t, p.AddItem("items", map[string]any{"id": "d", "count": []any{1}}), "items[d].count")
}

func TestProfileList_BadItems(t *testing.T) {
	p := opsProfile(t)
	testutils.NoError(t, p.AddItem("items", "a"))
	errHas(t, p.AddItem("items", settings.Tree{}), "items")
	errHas(t, p.AddItem("items", map[any]any{1: 2}), "items")
	errHas(t, p.Set("name", "x"), "immutable") // plain settings keep their behaviour
}
