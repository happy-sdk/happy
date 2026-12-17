// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package vars_test

import (
	"sort"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
)

func accessMap(t *testing.T) *vars.Map {
	t.Helper()
	m := vars.NewMap()
	for k, v := range map[string]any{"alpha": "one", "beta": 2, "gamma": true} {
		if !testutils.NoError(t, m.Store(k, v)) {
			t.FailNow()
		}
	}
	return m
}

func TestMapToGoMap(t *testing.T) {
	want := map[string]string{"alpha": "one", "beta": "2", "gamma": "true"}
	testutils.EqualAny(t, want, accessMap(t).ToGoMap())
}

func TestMapToGoMapEmpty(t *testing.T) {
	got := vars.NewMap().ToGoMap()
	testutils.Assert(t, got != nil, "ToGoMap of empty Map must not be nil")
	testutils.Len(t, got, 0)
}

func TestMapLoad(t *testing.T) {
	m := accessMap(t)
	v, ok := m.Load("alpha")
	testutils.Assert(t, ok, "alpha must be found")
	testutils.Equal(t, "one", v.String())

	v, ok = m.Load("missing")
	testutils.Assert(t, !ok, "missing must not be found")
	testutils.Assert(t, v.Empty(), "miss must return an empty variable")
	testutils.Equal(t, vars.EmptyVariable.Name(), v.Name())
}

func TestReadOnlyMapAllAndLoad(t *testing.T) {
	rom, err := vars.ReadOnlyMapFrom(accessMap(t))
	if !testutils.NoError(t, err) {
		return
	}

	all := rom.All()
	got := make([]string, 0, len(all))
	for _, v := range all {
		got = append(got, v.Name()+"="+v.String())
	}
	sort.Strings(got)
	testutils.EqualAny(t, []string{"alpha=one", "beta=2", "gamma=true"}, got)

	v, ok := rom.Load("beta")
	testutils.Assert(t, ok, "beta must be found")
	testutils.Equal(t, "2", v.String())

	v, ok = rom.Load("missing")
	testutils.Assert(t, !ok, "missing must not be found")
	testutils.Assert(t, v.Empty(), "miss must return an empty variable")
}

func TestReadOnlyMapAllEmpty(t *testing.T) {
	rom, err := vars.ReadOnlyMapFrom(vars.NewMap())
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Len(t, rom.All(), 0)
}
