// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package vars_test

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
)

func prefixMap(t *testing.T, keys ...string) *vars.Map {
	t.Helper()
	m := new(vars.Map)
	for _, k := range keys {
		if err := m.Store(k, "v"); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func TestMapExtractWithPrefixSkipsKeyEqualToPrefix(t *testing.T) {
	got := prefixMap(t, "r", "rk", "rz", "x").ExtractWithPrefix("r")
	testutils.Equal(t, 2, got.Len())
	testutils.Assert(t, got.Has("k") && got.Has("z"), "stripped keys expected")
}

func TestReadOnlyMapWithPrefixSkipsKeyEqualToPrefix(t *testing.T) {
	ro, err := vars.ReadOnlyMapFrom(prefixMap(t, "r", "rk", "rz", "x"))
	if !testutils.NoError(t, err) {
		return
	}
	for i := 0; i < 50; i++ { // map order is random; result must not vary
		got, err := ro.WithPrefix("r")
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, 2, got.Len())
		testutils.Assert(t, got.Has("k") && got.Has("z"), "stripped keys expected")
		_, loaded := ro.LoadWithPrefix("r")
		testutils.Assert(t, loaded, "expected loaded")
	}
}

func TestReadOnlyMapLoadWithPrefixOnlyPrefixKey(t *testing.T) {
	ro, err := vars.ReadOnlyMapFrom(prefixMap(t, "r", "k"))
	if !testutils.NoError(t, err) {
		return
	}
	got, err := ro.WithPrefix("r")
	testutils.NoError(t, err)
	testutils.Equal(t, 0, got.Len())
	_, loaded := ro.LoadWithPrefix("r")
	testutils.Assert(t, !loaded, "only prefix key must not load")
}
