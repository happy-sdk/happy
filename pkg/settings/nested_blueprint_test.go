// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package settings

import (
	"errors"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/version"
)

type nestedBPGroup struct {
	New String `key:"new" default:"d" mutation:"mutable"`
}

func (s nestedBPGroup) Blueprint() (*Blueprint, error) {
	b, err := New(s)
	if err != nil {
		return nil, err
	}
	b.AddValidator("new", "no x", func(s Setting) error {
		if s.Value().String() == "x" {
			return errors.New("x not allowed")
		}
		return nil
	})
	return b, b.Migrate("old", "new")
}

type nestedBPRoot struct {
	Grp nestedBPGroup
}

func (s nestedBPRoot) Blueprint() (*Blueprint, error) { return New(s) }

func TestNew_NestedGroupUsesItsBlueprint(t *testing.T) {
	cases := map[string]func() (*Blueprint, error){
		"value":   func() (*Blueprint, error) { return New(nestedBPRoot{}) },
		"pointer": func() (*Blueprint, error) { return New(&nestedBPRoot{}) },
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			bp, err := build()
			if !testutils.NoError(t, err) {
				return
			}
			sc, err := bp.Schema("mod", version.Version("v1.0.0"))
			if !testutils.NoError(t, err) {
				return
			}
			p := NewPreferences(version.Version("v1.0.0"))
			p.Set("grp.old", "migrated")
			pr, err := sc.Profile("en", p)
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, "migrated", pr.Get("grp.new").Value().String())
			testutils.Error(t, pr.Set("grp.new", "x"))
			testutils.NoError(t, pr.Set("grp.new", "y"))
		})
	}
}
