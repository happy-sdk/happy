// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package settings

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/version"
)

type migGroup struct {
	New String `key:"new" default:"d" mutation:"mutable"`
}

func (s *migGroup) Blueprint() (*Blueprint, error) {
	b, err := New(s)
	if err != nil {
		return nil, err
	}
	return b, b.Migrate("old", "new")
}

type migRoot struct{}

func (s *migRoot) Blueprint() (*Blueprint, error) {
	b, err := New(s)
	if err != nil {
		return nil, err
	}
	return b, b.Extend("grp", &migGroup{})
}

func migProfile(t *testing.T, prefs map[string]string) (*Profile, bool) {
	t.Helper()
	bp, err := (&migRoot{}).Blueprint()
	if !testutils.NoError(t, err) {
		return nil, false
	}
	sc, err := bp.Schema("mod", version.Version("v1.0.0"))
	if !testutils.NoError(t, err) {
		return nil, false
	}
	p := NewPreferences(version.Version("v1.0.0"))
	for k, v := range prefs {
		p.Set(k, v)
	}
	pr, err := sc.Profile("en", p)
	if !testutils.NoError(t, err) {
		return nil, false
	}
	return pr, true
}

func TestSchema_GroupMigration(t *testing.T) {
	pr, ok := migProfile(t, map[string]string{"grp.old": "x"})
	if !ok {
		return
	}
	testutils.Equal(t, "x", pr.Get("grp.new").Value().String())
}

func TestSchema_GroupMigration_NewKeyWins(t *testing.T) {
	for range 20 {
		pr, ok := migProfile(t, map[string]string{"grp.old": "old", "grp.new": "new"})
		if !ok {
			return
		}
		testutils.Equal(t, "new", pr.Get("grp.new").Value().String())
	}
}
