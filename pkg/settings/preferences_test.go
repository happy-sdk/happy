// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package settings

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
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

func TestPreferences_UnmarshalJSON(t *testing.T) {
	jsonData := []byte(`{"version":"v1.0.0","key1":"value1","key2":"value2"}`)
	var prefs Preferences
	err := prefs.UnmarshalJSON(jsonData)
	testutils.NoError(t, err)
	testutils.Equal(t, version.Version("v1.0.0"), prefs.version)
}

func TestPreferences_UnmarshalJSON_Nested(t *testing.T) {
	jsonData := []byte(`{"version":"v1.0.0","group":{"key1":"value1","key2":"value2"}}`)
	var prefs Preferences
	err := prefs.UnmarshalJSON(jsonData)
	testutils.NoError(t, err)
	testutils.Equal(t, version.Version("v1.0.0"), prefs.version)
}

func TestPreferences_UnmarshalJSON_NoVersion(t *testing.T) {
	jsonData := []byte(`{"key1":"value1"}`)
	var prefs Preferences
	err := prefs.UnmarshalJSON(jsonData)
	testutils.Error(t, err)
}

func TestPreferences_UnmarshalJSON_InvalidVersion(t *testing.T) {
	jsonData := []byte(`{"version":"invalid"}`)
	var prefs Preferences
	err := prefs.UnmarshalJSON(jsonData)
	testutils.Error(t, err)
}

func TestPreferences_UnmarshalJSON_Values(t *testing.T) {
	in := `{"version":"v1.0.0","a":{"l":["x","y"],"n":1.5,"t":true,"s":"str","b":{"c":{"d":["w","z"]}}},"t":["p","q"],"i":3,"e":[]}`
	var p Preferences
	if !testutils.NoError(t, json.Unmarshal([]byte(in), &p)) {
		return
	}
	want := map[string]string{
		"a.l":     "x\x1fy",
		"a.n":     "1.5",
		"a.t":     "true",
		"a.s":     "str",
		"a.b.c.d": "w\x1fz",
		"t":       "p\x1fq",
		"i":       "3",
		"e":       "",
	}
	testutils.Equal(t, len(want), len(p.data))
	for k, v := range want {
		testutils.Equal(t, v, strOf(p.data, k), k)
	}
}

func TestPreferences_UnmarshalJSON_Errors(t *testing.T) {
	for name, in := range map[string]string{
		"no version":       `{"a":"b"}`,
		"nested in array":  `{"version":"v1.0.0","a":{"b":{"c":[["x"]]}}}`,
		"object in array":  `{"version":"v1.0.0","t":[{"x":1}]}`,
		"null in array":    `{"version":"v1.0.0","a":{"l":["x",null]}}`,
		"deep bad sibling": `{"version":"v1.0.0","a":{"b":{"ok":"1","bad":[null]}}}`,
	} {
		var p Preferences
		testutils.Error(t, p.UnmarshalJSON([]byte(in)), name)
	}
}

func TestPreferences_Set_ZeroValue(t *testing.T) {
	var p Preferences
	p.Set("a", "b")
	testutils.Equal(t, "b", strOf(p.data, "a"))
}

func TestPreferences_UnmarshalJSON_NumbersKeepLiteral(t *testing.T) {
	in := `{"version":"v1.0.0","int":1000000,"big":100000000000000000000,"mid":123456789,` +
		`"i64":9007199254740993,"neg":-42,"small":0.0000001,"f":1.50,"exp":1e3,` +
		`"b":true,"bf":false,"s":"str","o":{"n":{"x":7},"arr":[1,2.50,"a",true]},"arr":[]}`
	var p Preferences
	if !testutils.NoError(t, json.Unmarshal([]byte(in), &p)) {
		return
	}
	want := map[string]string{
		"int":   "1000000",
		"big":   "100000000000000000000",
		"mid":   "123456789",
		"i64":   "9007199254740993",
		"neg":   "-42",
		"small": "0.0000001",
		"f":     "1.50",
		"exp":   "1e3",
		"b":     "true",
		"bf":    "false",
		"s":     "str",
		"o.n.x": "7",
		"o.arr": "1\x1f2.50\x1fa\x1ftrue",
		"arr":   "",
	}
	testutils.Equal(t, len(want), len(p.data))
	for k, v := range want {
		testutils.Equal(t, v, strOf(p.data, k), k)
	}
}

func TestPreferences_UnmarshalJSON_NullIsError(t *testing.T) {
	for name, in := range map[string]string{
		"root":   `{"version":"v1.0.0","a":"ok","b":null}`,
		"nested": `{"version":"v1.0.0","a":"ok","o":{"p":{"q":null}}}`,
	} {
		p := NewPreferences(version.Version("v2.0.0"))
		p.Set("keep", "me")
		err := p.UnmarshalJSON([]byte(in))
		if !testutils.ErrorIs(t, err, ErrPreferences, name) {
			continue
		}
		testutils.Assert(t, strings.Contains(err.Error(), "b") || strings.Contains(err.Error(), "o.p.q"), name+": key not named: "+err.Error())
		// p is unchanged.
		testutils.Equal(t, version.Version("v2.0.0"), p.version, name)
		testutils.Equal(t, 1, len(p.data), name)
		testutils.Equal(t, "me", strOf(p.data, "keep"), name)
	}
}

func TestPreferences_UnmarshalJSON_ErrorLeavesUnchanged(t *testing.T) {
	p := NewPreferences(version.Version("v2.0.0"))
	p.Set("keep", "me")
	testutils.Error(t, p.UnmarshalJSON([]byte(`{"version":"v1.0.0","a":"ok","t":[["x"]]}`)))
	testutils.Equal(t, version.Version("v2.0.0"), p.version)
	testutils.Equal(t, 1, len(p.data))
	testutils.Equal(t, "me", strOf(p.data, "keep"))
}

func TestPreferences_UnmarshalJSON_ProfileRoundTrip(t *testing.T) {
	schema := Schema{
		version: version.Version("v1.0.0"),
		settings: map[string]SettingSpec{
			"big":  {Key: "big", Kind: Kind(vars.KindInt64), Default: "0", Value: "0", Mutability: SettingMutable},
			"port": {Key: "port", Kind: KindString, Default: "x", Value: "x", Mutability: SettingMutable},
			"u":    {Key: "u", Kind: Kind(vars.KindUint64), Default: "0", Value: "0", Mutability: SettingMutable},
		},
	}
	var prefs Preferences
	in := `{"version":"v1.0.0","big":9007199254740993,"port":1000000,"u":18446744073709551615}`
	if !testutils.NoError(t, json.Unmarshal([]byte(in), &prefs)) {
		return
	}
	profile, err := schema.Profile("rt", &prefs)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "9007199254740993", profile.Get("big").String())
	testutils.Equal(t, "1000000", profile.Get("port").String())
	testutils.Equal(t, "18446744073709551615", profile.Get("u").String())
	testutils.Equal(t, int64(9007199254740993), profile.Get("big").Value().Int64())
	testutils.Equal(t, uint64(18446744073709551615), profile.Get("u").Value().Uint64())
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
