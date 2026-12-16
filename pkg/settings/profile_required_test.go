// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package settings

import (
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/version"
)

type requiredSettings struct {
	Must   String `key:"must" required:"true"`
	Bare   String `key:"bare" required:""`
	Dflt   String `key:"dflt" required:"true" default:"x"`
	Saved  String `key:"saved,save" required:"true"`
	Opt    String `key:"opt" required:"false"`
	Absent String `key:"absent"`
}

func (s *requiredSettings) Blueprint() (*Blueprint, error) { return New(s) }

func requiredSchema(t *testing.T) (Schema, bool) {
	t.Helper()
	b, err := New(&requiredSettings{})
	if !testutils.NoError(t, err) {
		return Schema{}, false
	}
	schema, err := b.Schema("test.module", version.Version("v1.0.0"))
	if !testutils.NoError(t, err) {
		return Schema{}, false
	}
	return schema, true
}

func TestProfileRequired(t *testing.T) {
	schema, ok := requiredSchema(t)
	if !ok {
		return
	}
	b, err := New(&requiredSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	for _, key := range []string{"must", "bare", "dflt", "saved"} {
		spec, err := b.GetSpec(key)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Assert(t, spec.Required, "%s should be required", key)
	}
	for _, key := range []string{"opt", "absent"} {
		spec, err := b.GetSpec(key)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Assert(t, !spec.Required, "%s should not be required", key)
	}

	// Required settings without value fail; optional ones are not checked.
	_, err = schema.Profile("p", nil)
	if testutils.ErrorIs(t, err, ErrProfile) {
		for _, key := range []string{"must", "bare", "saved"} {
			testutils.Assert(t, strings.Contains(err.Error(), key), "error names %s: %v", key, err)
		}
		testutils.Assert(t, strings.HasSuffix(err.Error(), "required settings bare, must, saved are empty"), "error lists all sorted keys: %v", err)
	}

	// Still failing with preferences when some required settings stay empty.
	prefs := NewPreferences(schema.version)
	prefs.Set("saved", "v")
	_, err = schema.Profile("p", prefs)
	if testutils.ErrorIs(t, err, ErrProfile) {
		testutils.Assert(t, strings.HasSuffix(err.Error(), "required settings bare, must are empty"), "error lists remaining keys: %v", err)
	}
}

type requiredOKSettings struct {
	Dflt   String `key:"dflt" required:"true" default:"x"`
	Saved  String `key:"saved,save" required:"true"`
	Opt    String `key:"opt" required:"false"`
	Absent String `key:"absent"`
}

func (s *requiredOKSettings) Blueprint() (*Blueprint, error) { return New(s) }

func TestProfileRequiredSatisfied(t *testing.T) {
	b, err := New(&requiredOKSettings{})
	if !testutils.NoError(t, err) {
		return
	}
	schema, err := b.Schema("test.module", version.Version("v1.0.0"))
	if !testutils.NoError(t, err) {
		return
	}
	_, err = schema.Profile("p", nil)
	testutils.ErrorIs(t, err, ErrProfile)

	prefs := NewPreferences(schema.version)
	prefs.Set("saved", "v")
	_, err = schema.Profile("p", prefs)
	testutils.NoError(t, err)
}
