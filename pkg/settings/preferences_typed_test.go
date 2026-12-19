// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package settings_test

import (
	"bytes"
	"encoding/gob"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
)

const prefsMarker = "\x00happy-preferences\n"

func readFormat1(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "preferences.format1.gob"))
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return data
}

func TestPreferencesValueRoundTrip(t *testing.T) {
	prefs := settings.NewPreferences(version.Version("v1.2.3"))
	prefs.Set("plain", "a=b")
	testutils.NoError(t, prefs.SetValue("count", 42))
	testutils.NoError(t, prefs.SetValue("flag", true))
	testutils.NoError(t, prefs.SetValue("ratio", 1.5))
	testutils.NoError(t, prefs.SetValue("big", uint64(1)<<63))
	testutils.NoError(t, prefs.SetValue("rules", []any{
		map[string]any{"name": "acme/x", "tags": []any{"a", "b"}, "retries": 3},
		"acme/y",
	}))

	data, err := prefs.GobEncode()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.HasPrefix(string(data), prefsMarker), "must start with the marker")

	var got settings.Preferences
	if !testutils.NoError(t, got.GobDecode(data)) {
		return
	}
	testutils.Equal(t, version.Version("v1.2.3"), got.SchemaVersion())
	testutils.Equal(t, len(prefs.Keys()), len(got.Keys()))
	for _, k := range prefs.Keys() {
		want, _ := prefs.Value(k)
		have, ok := got.Value(k)
		testutils.Assert(t, ok, "missing %s", k)
		testutils.Assert(t, want.Equal(have), "%s: want %s, got %s", k, want, have)
	}
	s, _ := got.Value("plain")
	str, _ := s.StringValue()
	testutils.Equal(t, "a=b", str)
}

func TestPreferencesGobEncodeDeterministic(t *testing.T) {
	prefs := settings.NewPreferences(version.Version("v1.0.0"))
	for _, k := range []string{"z", "a", "m", "b", "y"} {
		prefs.Set(k, k)
	}
	first, err := prefs.GobEncode()
	testutils.NoError(t, err)
	for range 10 {
		again, err := prefs.GobEncode()
		testutils.NoError(t, err)
		testutils.Assert(t, bytes.Equal(first, again), "encoding must be stable")
	}
}

func TestPreferencesSetValueError(t *testing.T) {
	prefs := settings.NewPreferences(version.Version("v1.0.0"))
	prefs.Set("keep", "me")
	err := prefs.SetValue("bad.key", nil)
	testutils.Error(t, err)
	testutils.Assert(t, strings.Contains(err.Error(), `"bad.key"`), err.Error())
	testutils.ErrorIs(t, err, settings.ErrPreferences)
	_, ok := prefs.Value("bad.key")
	testutils.Assert(t, !ok, "nothing stored on error")
	testutils.Equal(t, 1, len(prefs.Keys()))
}

func TestPreferencesFormat1ResavedAsFormat2(t *testing.T) {
	old := readFormat1(t)
	var prefs settings.Preferences
	if !testutils.NoError(t, prefs.GobDecode(old)) {
		return
	}
	// loading does not rewrite anything: the input is untouched and the
	// profile saved from it writes the new format only through GobEncode.
	s := format1Schema(t)
	p, err := s.Profile("p", &prefs)
	if !testutils.NoError(t, err) {
		return
	}
	data, err := p.Preferences().GobEncode()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.HasPrefix(string(data), prefsMarker), "saved in format 2")

	var again settings.Preferences
	if !testutils.NoError(t, again.GobDecode(data)) {
		return
	}
	p2, err := s.Profile("p", &again)
	if !testutils.NoError(t, err) {
		return
	}
	for set := range p.All() {
		testutils.Equal(t, set.Value().String(), p2.Get(set.Key()).Value().String(), set.Key())
	}
	// a list is saved as a typed value, not as JSON text
	rules, ok := again.Value("rules")
	testutils.Assert(t, ok, "rules saved")
	testutils.Equal(t, 2, rules.Len())
	_, isString := rules.StringValue()
	testutils.Assert(t, !isString, "rules must be a tree")
}

func TestProfileLoadsTypedValues(t *testing.T) {
	s := format1Schema(t)
	prefs := settings.NewPreferences(version.Version("v1.2.3"))
	testutils.NoError(t, prefs.SetValue("count", 7))
	testutils.NoError(t, prefs.SetValue("enabled", true))
	testutils.NoError(t, prefs.SetValue("tags", []string{"a", "b"}))
	testutils.NoError(t, prefs.SetValue("rules", []any{map[string]any{"name": "acme/x", "version": "v2"}, "acme/y"}))
	testutils.NoError(t, prefs.SetValue("names", []any{"n1"}))
	p, err := s.Profile("p", prefs)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "7", p.Get("count").Value().String())
	testutils.Equal(t, "true", p.Get("enabled").Value().String())
	testutils.Equal(t, "a\x1fb", p.Get("tags").Value().String())
	rules := p.Get("rules").Items()
	if testutils.Equal(t, 2, len(rules)) {
		testutils.Equal(t, "acme/x", rules[0].ID())
		testutils.Equal(t, "acme/y", rules[1].ID())
	}
	testutils.Equal(t, 1, len(p.Get("names").Items()))

	// a structure where a scalar is expected names the key
	bad := settings.NewPreferences(version.Version("v1.2.3"))
	testutils.NoError(t, bad.SetValue("count", []any{1}))
	_, err = s.Profile("p", bad)
	testutils.Error(t, err)
	testutils.Assert(t, strings.Contains(err.Error(), "key(count)"), err.Error())
	testutils.ErrorIs(t, err, settings.ErrProfile)
}

func TestPreferencesGobDecodeErrors(t *testing.T) {
	prefs := settings.NewPreferences(version.Version("v1.0.0"))
	testutils.NoError(t, prefs.SetValue("rules", []any{map[string]any{"name": "x"}}))
	good, err := prefs.GobEncode()
	testutils.NoError(t, err)

	encode := func(v any) []byte {
		var buf bytes.Buffer
		buf.WriteString(prefsMarker)
		buf.WriteByte(2)
		testutils.NoError(t, gob.NewEncoder(&buf).Encode(v))
		return buf.Bytes()
	}
	type node struct {
		Kind uint
		Str  string
	}
	type entry struct {
		Key   string
		Value node
	}
	type file struct {
		Version string
		Entries []entry
	}

	tests := []struct {
		name string
		data []byte
		want string
	}{
		{"marker only", []byte(prefsMarker), "truncated"},
		{"partial marker", []byte(prefsMarker[:5]), "truncated"},
		{"unknown format", append([]byte(prefsMarker), 9), "unknown preferences format 9"},
		{"truncated body", good[:len(good)-4], "format 2"},
		{"no body", good[:len(prefsMarker)+1], "format 2"},
		{"garbage body", append([]byte(prefsMarker+"\x02"), 0xff, 0x01, 0x02), "format 2"},
		{"missing version", encode(file{}), "schema version is missing"},
		{"bad version", encode(file{Version: "nope"}), `schema version "nope"`},
		{"empty key", encode(file{Version: "v1.0.0", Entries: []entry{{Value: node{Kind: uint(settings.KindString)}}}}), "empty key"},
		{"duplicate key", encode(file{Version: "v1.0.0", Entries: []entry{{Key: "a", Value: node{Kind: uint(settings.KindString)}}, {Key: "a", Value: node{Kind: uint(settings.KindString)}}}}), `duplicate key "a"`},
		{"unknown kind", encode(file{Version: "v1.0.0", Entries: []entry{{Key: "a", Value: node{Kind: 99}}}}), "key a: unknown value kind 99"},
		{"not normal uint", encode(file{Version: "v1.0.0", Entries: []entry{{Key: "a", Value: node{Kind: uint(settings.KindUint)}}}}), "key a: unsigned"},
		{"format 1 garbage", []byte{0x05, 0x01, 0x02}, "format 1"},
		{"format 1 bad entry", func() []byte {
			var buf bytes.Buffer
			testutils.NoError(t, gob.NewEncoder(&buf).Encode([]string{"novalue"}))
			return buf.Bytes()
		}(), `"novalue"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := settings.NewPreferences(version.Version("v9.9.9"))
			p.Set("keep", "me")
			err := p.GobDecode(tt.data)
			if !testutils.Error(t, err) {
				return
			}
			testutils.ErrorIs(t, err, settings.ErrPreferences)
			testutils.Assert(t, strings.Contains(err.Error(), tt.want), "want %q in %q", tt.want, err.Error())
			// an error leaves the preferences as they were
			testutils.Equal(t, version.Version("v9.9.9"), p.SchemaVersion())
			testutils.Equal(t, 1, len(p.Keys()))
		})
	}
}

func TestPreferencesGobDecodeTruncatedNeverEmpty(t *testing.T) {
	prefs := settings.NewPreferences(version.Version("v1.0.0"))
	prefs.Set("a", "1")
	good, err := prefs.GobEncode()
	testutils.NoError(t, err)
	for n := 1; n < len(good); n++ {
		var p settings.Preferences
		err := p.GobDecode(good[:n])
		testutils.Error(t, err, "prefix of %d bytes of %d", n, len(good))
	}
}
