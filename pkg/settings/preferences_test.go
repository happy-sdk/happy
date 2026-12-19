// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package settings

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/version"
)

func TestNewPreferences(t *testing.T) {
	v := version.Version("v1.0.0")
	prefs := NewPreferences(v)
	testutils.NotNil(t, prefs)
	testutils.Equal(t, v, prefs.SchemaVersion())
}

func TestPreferences_Set(t *testing.T) {
	prefs := NewPreferences(version.Version("v1.0.0"))
	prefs.Set("test.key", "test value")

	// Verify by encoding and decoding
	data, err := prefs.GobEncode()
	testutils.NoError(t, err)

	var prefs2 Preferences
	err = prefs2.GobDecode(data)
	testutils.NoError(t, err)
	testutils.Equal(t, prefs.version, prefs2.version)
}

func TestPreferences_GobEncode(t *testing.T) {
	prefs := NewPreferences(version.Version("v1.0.0"))
	prefs.Set("key1", "value1")
	prefs.Set("key2", "value2")

	data, err := prefs.GobEncode()
	testutils.NoError(t, err)
	testutils.Assert(t, len(data) > 0, "expected non-empty encoded data")
}

func TestPreferences_GobDecode(t *testing.T) {
	prefs := NewPreferences(version.Version("v1.0.0"))
	prefs.Set("key1", "value1")

	data, err := prefs.GobEncode()
	testutils.NoError(t, err)

	var prefs2 Preferences
	err = prefs2.GobDecode(data)
	testutils.NoError(t, err)
	testutils.Equal(t, prefs.version, prefs2.version)
}

func TestPreferences_GobDecode_Empty(t *testing.T) {
	var prefs Preferences
	err := prefs.GobDecode([]byte{})
	testutils.NoError(t, err)
	testutils.Equal(t, version.Version("v1.0.0"), prefs.version)
}

func TestPreferences_Set_ZeroValue(t *testing.T) {
	var p Preferences
	p.Set("a", "b")
	testutils.Equal(t, "b", strOf(p.data, "a"))
}

func TestPreferences_GobRoundTripKeepsValues(t *testing.T) {
	values := map[string]string{
		"padded":  "  sp  ",
		"lead":    " x",
		"trail":   "x ",
		"equals":  "x=y",
		"newline": "line1\nline2",
		"empty":   "",
		"unicode": "é世界",
		"sep":     "\x1f",
		"tab":     "\tx\t",
	}
	prefs := NewPreferences(version.Version("v1.2.3"))
	for k, v := range values {
		prefs.Set(k, v)
	}
	data, err := prefs.GobEncode()
	if !testutils.NoError(t, err) {
		return
	}
	got := NewPreferences(version.Version("v1.0.0"))
	if !testutils.NoError(t, got.GobDecode(data)) {
		return
	}
	testutils.Equal(t, version.Version("v1.2.3"), got.SchemaVersion())
	for k, want := range values {
		v, ok := got.data[k]
		vs, _ := v.StringValue()
		testutils.Assert(t, ok, k)
		testutils.Equal(t, want, vs, k)
	}
}

func TestProfile_SetStringSliceFromGoSlice(t *testing.T) {
	schema := Schema{
		version: version.Version("v1.0.0"),
		settings: map[string]SettingSpec{
			"l": {Key: "l", Kind: KindStringSlice, Persistent: true, Mutability: SettingMutable},
		},
	}
	profile, err := schema.Profile("sl", nil)
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.NoError(t, profile.Set("l", []string{"a", "b"})) {
		return
	}
	testutils.Equal(t, "a\x1fb", profile.Get("l").String())

	data, err := profile.Preferences().GobEncode()
	if !testutils.NoError(t, err) {
		return
	}
	prefs := NewPreferences(version.Version("v1.0.0"))
	if !testutils.NoError(t, prefs.GobDecode(data)) {
		return
	}
	restored, err := schema.Profile("sl", prefs)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "a\x1fb", restored.Get("l").String())
}

// strOf returns the string stored under key, "" if there is none.
func strOf(data map[string]Tree, key string) string {
	s, _ := data[key].StringValue()
	return s
}
