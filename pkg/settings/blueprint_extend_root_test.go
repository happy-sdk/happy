// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package settings

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/version"
)

type extendA struct {
	Greeting String `key:"greeting" default:"hi"`
}

func (s extendA) Blueprint() (*Blueprint, error) { return New(s) }

type extendB struct {
	Other String `key:"other" default:"x"`
}

func (s extendB) Blueprint() (*Blueprint, error) { return New(s) }

// Extending with the empty group merges the settings into the blueprint under
// their own keys, any number of times.
func TestBlueprint_Extend_EmptyGroupMerges(t *testing.T) {
	b, err := New(&SimpleSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.NoError(t, b.Extend("", extendA{})) {
		return
	}
	if !testutils.NoError(t, b.Extend("", extendB{})) {
		return
	}
	schema, err := b.Schema("test", version.Version("v1.0.0"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.ContainsKey(t, schema.settings, "name")
	testutils.ContainsKey(t, schema.settings, "greeting")
	testutils.ContainsKey(t, schema.settings, "other")
	for k := range schema.settings {
		testutils.Assert(t, k != "" && k[0] != '.', "malformed key %q", k)
	}
}

func TestBlueprint_Extend_EmptyGroupDuplicateKey(t *testing.T) {
	b, err := New(&SimpleSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.NoError(t, b.Extend("", extendA{})) {
		return
	}
	testutils.Error(t, b.Extend("", extendA{}))
}
