// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package settings_test

import (
	"bytes"
	"encoding/gob"
	"fmt"

	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
)

// acmeRule is the item type of a list: a struct described by the ordinary tags.
// The field tagged id:"true" identifies an item.
type acmeRule struct {
	Name    settings.String `key:"name" id:"true" desc:"rule name"`
	Version settings.String `key:"version" default:"latest" mutation:"once" desc:"rule version"`
	Pinned  settings.Bool   `key:"pinned" desc:"never update the rule"`
}

type acmeSettings struct {
	Rules settings.List[acmeRule]         `key:"rules,save" mutation:"mutable" desc:"dependency rules"`
	Tags  settings.List[settings.String] `key:"tags,save" mutation:"mutable" merge:"union" desc:"labels"`
	Mode  settings.String                `key:"mode,save" mutation:"mutable" default:"fast"`
}

func (s acmeSettings) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

func acmeSchema(def acmeSettings) (settings.Schema, error) {
	b, err := settings.New(def)
	if err != nil {
		return settings.Schema{}, err
	}
	return b.Schema("acme.test/deps", version.Current())
}

func mustSchema(def acmeSettings) settings.Schema {
	s, err := acmeSchema(def)
	if err != nil {
		panic(err)
	}
	return s
}

func printItems(p *settings.Profile) {
	for _, it := range p.Get("rules").Items() {
		v, _ := it.Field("version")
		vs, _ := v.StringValue()
		fmt.Printf("%s version=%s from=%s version-from=%s\n", it.ID(), vs, it.Source(), it.FieldSource("version"))
	}
}

// A list of objects is declared with settings.List[T]. T is a struct with the
// ordinary setting tags and one field tagged id:"true". The default of a whole
// list comes from Go, through the initial value of the field.
func ExampleList() {
	s := mustSchema(acmeSettings{
		Rules: settings.NewList(acmeRule{Name: "acme/core", Version: "v1.0.0"}),
	})
	b, _ := settings.New(acmeSettings{})
	spec, _ := b.GetSpec("rules")
	id, _ := spec.Item.IDField()
	fmt.Println(spec.Kind, "identified by", id.Key)
	for _, f := range spec.Item.Fields() {
		fmt.Printf("%s %s default=%q\n", f.Key, f.Kind, f.Default)
	}

	p, err := s.Profile("demo", nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, it := range p.Get("rules").Items() {
		fmt.Println("item", it.ID())
	}
	// Output:
	// list identified by name
	// name string default=""
	// version string default="latest"
	// pinned bool default=""
	// item acme/core
}

// Schema.Decode takes a tree parsed by the caller, here written by hand as
// encoding/json or a YAML library would return it. Defaults fill what the
// tree leaves out, and a bare scalar stands for an item with only its id set.
func ExampleSchema_Decode() {
	s := mustSchema(acmeSettings{})
	prefs, err := s.Decode(map[string]any{
		"mode": "slow",
		"rules": []any{
			"acme/core",
			map[string]any{"name": "acme/extra", "version": "v2.1.0", "pinned": true},
		},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	p, err := s.Profile("demo", prefs)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("mode:", p.Get("mode").String())
	for _, it := range p.Get("rules").Items() {
		v, _ := it.Field("version")
		pinned, _ := it.Field("pinned")
		fmt.Println(it.ID(), v, pinned)
	}
	// Output:
	// mode: slow
	// acme/core "latest" false
	// acme/extra "v2.1.0" true
}

// An unknown key and a value of the wrong type are refused with the key path
// and what was wrong. The error wraps settings.ErrProfile.
func ExampleSchema_Decode_errors() {
	s := mustSchema(acmeSettings{})
	trees := []map[string]any{
		{"rulez": []any{}},
		{"tags": []any{"a", []any{"b"}}},
		{"rules": []any{map[string]any{"name": "acme/core", "version": []any{"v1"}}}},
	}
	for _, tree := range trees {
		_, err := s.Decode(tree)
		fmt.Println(err)
	}
	// Output:
	// settings: profile: unknown key "rulez" (known: mode, rules, tags)
	// settings: profile: key "tags[1]": want string, got list
	// settings: profile: key "rules[acme/core].version": want string, got list
}

// Schema.LayeredProfile merges sources from the lowest to the highest
// priority, over the defaults of the schema. A list of objects merges by its
// id field and an item per field, and every value knows its source.
func ExampleSchema_LayeredProfile() {
	s := mustSchema(acmeSettings{
		Rules: settings.NewList(acmeRule{Name: "acme/core", Version: "v1.0.0"}),
	})
	source := func(tree map[string]any) *settings.Preferences {
		prefs, err := s.Decode(tree)
		if err != nil {
			panic(err)
		}
		return prefs
	}
	base := source(map[string]any{
		"mode": "slow",
		"tags": []any{"base"},
		"rules": []any{
			map[string]any{"name": "acme/core", "pinned": true},
			"acme/base",
		},
	})
	project := source(map[string]any{
		"tags": []any{"project"},
		"rules": []any{
			map[string]any{"name": "acme/core", "version": "v1.1.0"},
			"acme/project",
		},
	})
	p, err := s.LayeredProfile("project",
		settings.Source{Name: "base", Preferences: base},
		settings.Source{Name: "project", Preferences: project},
	)
	if err != nil {
		fmt.Println(err)
		return
	}
	mode := p.Get("mode")
	fmt.Println("mode", mode.String(), "from", mode.Source())
	tags := p.Get("tags")
	fmt.Println("tags", tags.Tree(), "from", tags.Source())
	printItems(p)
	// Output:
	// mode slow from base
	// tags ["base","project"] from project
	// acme/core version=v1.1.0 from=default version-from=project
	// acme/base version=latest from=base version-from=base
	// acme/project version=latest from=project version-from=project
}

// Preferences keep the type of structured values. Profile.Preferences holds
// what a profile saved, GobEncode writes it and GobDecode reads it back; the
// old format of plain key=value entries is still read.
func ExamplePreferences() {
	s := mustSchema(acmeSettings{})
	p, err := s.Profile("demo", nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := p.Set("mode", "slow"); err != nil {
		fmt.Println(err)
		return
	}
	if err := p.AddItem("rules", map[string]any{"name": "acme/core", "version": "v1.2.0"}); err != nil {
		fmt.Println(err)
		return
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(p.Preferences()); err != nil {
		fmt.Println(err)
		return
	}

	loaded := settings.NewPreferences(version.Current())
	if err := gob.NewDecoder(&buf).Decode(loaded); err != nil {
		fmt.Println(err)
		return
	}
	again, err := s.Profile("demo", loaded)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("mode:", again.Get("mode").String())
	printItems(again)
	// Output:
	// mode: slow
	// acme/core version=v1.2.0 from=demo version-from=demo
}
