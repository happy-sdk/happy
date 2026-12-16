// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package vars_test

import (
	"encoding/json"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
)

type jsonTarget interface {
	json.Unmarshaler
	Len() int
	Get(string) vars.Variable
	Has(string) bool
}

func jsonTargets() map[string]func() jsonTarget {
	return map[string]func() jsonTarget{
		"Map":         func() jsonTarget { return vars.NewMap() },
		"ReadOnlyMap": func() jsonTarget { return new(vars.ReadOnlyMap) },
	}
}

func TestMapUnmarshalJSON(t *testing.T) {
	for name, mk := range jsonTargets() {
		t.Run(name, func(t *testing.T) {
			t.Run("null is skipped", func(t *testing.T) {
				m := mk()
				if !testutils.NoError(t, m.UnmarshalJSON([]byte(`{"a":true,"b":"x","c":null}`))) {
					return
				}
				testutils.Equal(t, 2, m.Len())
				testutils.Equal(t, "x", m.Get("b").String())
				testutils.Assert(t, !m.Has("c"))
			})
			t.Run("array is an error and map unchanged", func(t *testing.T) {
				m := mk()
				testutils.Error(t, m.UnmarshalJSON([]byte(`{"a":1,"b":[1,2]}`)))
				testutils.Equal(t, 0, m.Len())
			})
			t.Run("object is an error and map unchanged", func(t *testing.T) {
				m := mk()
				testutils.Error(t, m.UnmarshalJSON([]byte(`{"a":1,"b":{"x":1}}`)))
				testutils.Equal(t, 0, m.Len())
			})
			t.Run("invalid key leaves map unchanged", func(t *testing.T) {
				m := mk()
				testutils.Error(t, m.UnmarshalJSON([]byte(`{"a":1,"":2}`)))
				testutils.Equal(t, 0, m.Len())
			})
		})
	}
}

func TestMapUnmarshalJSONReadOnlyConflict(t *testing.T) {
	m := vars.NewMap()
	if !testutils.NoError(t, m.StoreReadOnly("ro", "keep", true)) {
		return
	}
	testutils.Error(t, m.UnmarshalJSON([]byte(`{"a":1,"ro":"new"}`)))
	testutils.Equal(t, 1, m.Len())
	testutils.Equal(t, "keep", m.Get("ro").String())
}

func TestMapMarshalJSONEmpty(t *testing.T) {
	b, err := json.Marshal(vars.NewMap())
	testutils.NoError(t, err)
	testutils.Equal(t, "{}", string(b))

	rom, err := vars.ReadOnlyMapFrom(vars.NewMap())
	if !testutils.NoError(t, err) {
		return
	}
	b, err = json.Marshal(rom)
	testutils.NoError(t, err)
	testutils.Equal(t, "{}", string(b))
}

func TestMapMarshalJSONInvalidUTF8(t *testing.T) {
	m := vars.NewMap()
	if !testutils.NoError(t, m.Store("日本", "\xff\x00")) {
		return
	}
	b, err := json.Marshal(m)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "{\"日本\":\"\ufffd\\u0000\"}", string(b))

	rom, err := vars.ReadOnlyMapFrom(m)
	if !testutils.NoError(t, err) {
		return
	}
	b, err = json.Marshal(rom)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "{\"日本\":\"\ufffd\\u0000\"}", string(b))
}
