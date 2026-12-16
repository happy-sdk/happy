// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package vars_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"unicode/utf8"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
)

// fuzzKinds are the kinds ParseValueAs is expected to handle.
var fuzzKinds = []vars.Kind{
	vars.KindBool,
	vars.KindInt, vars.KindInt8, vars.KindInt16, vars.KindInt32, vars.KindInt64,
	vars.KindUint, vars.KindUint8, vars.KindUint16, vars.KindUint32, vars.KindUint64,
	vars.KindUintptr,
	vars.KindFloat32, vars.KindFloat64,
	vars.KindComplex64, vars.KindComplex128,
	vars.KindDuration,
	vars.KindString,
	vars.KindSlice,
	vars.KindInvalid,
	vars.KindMap,
	vars.Kind(1000),
}

func FuzzParseValueAs(f *testing.F) {
	seeds := []string{
		"", "0", "1", "-1", "true", "false", "T", "f", "42", "-128", "127", "128",
		"255", "256", "65535", "65536", "2147483648", "4294967296",
		"9223372036854775807", "9223372036854775808", "18446744073709551615",
		"18446744073709551616", "1.5", "-0", "1e10", "1e400", "0.1", "3.4e38",
		"NaN", "Inf", "-Inf", "INF", "1_000", "0x1f", "0b11", "1.0_1_0",
		"1+2i", "(1+2i)", "i", "1s", "1h30m", "-5ms", "1d", "hello", "a b c",
		"\x00", "\xff\xfe", "日本語",
	}
	for _, s := range seeds {
		for i := range fuzzKinds {
			f.Add(s, i)
		}
	}
	f.Fuzz(func(t *testing.T, s string, ki int) {
		if ki < 0 || ki >= len(fuzzKinds) {
			t.Skip()
		}
		kind := fuzzKinds[ki]
		v, err := vars.ParseValueAs(s, kind)
		if err != nil {
			return
		}
		if v.Kind() != kind {
			t.Fatalf("ParseValueAs(%q, %s) kind = %s", s, kind, v.Kind())
		}
		again, err := vars.ParseValueAs(v.String(), kind)
		if err != nil {
			t.Fatalf("ParseValueAs(%q, %s) = %q, which does not re-parse: %v", s, kind, v.String(), err)
		}
		if again.Kind() != v.Kind() || again.String() != v.String() ||
			fmt.Sprintf("%#v", again.Any()) != fmt.Sprintf("%#v", v.Any()) {
			t.Fatalf("ParseValueAs(%q, %s): %#v (%q) re-parsed as %#v (%q)",
				s, kind, v.Any(), v.String(), again.Any(), again.String())
		}
	})
}

func FuzzParseKey(f *testing.F) {
	seeds := []string{
		"", "a", "key", "KEY", "Key_1", "a.b", "a-b", "a_b", "a b", " a ", "A.B.C",
		"1", "1a", "_", "-", ".", "a..b", "a.", ".a", "a/b", "a:b", "ключ", "\x00",
		"\xff", "a\nb", "key=value", "a,b",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		key, err := vars.ParseKey(s)
		if err != nil {
			return
		}
		again, err := vars.ParseKey(key)
		if err != nil {
			t.Fatalf("ParseKey(%q) = %q, which is not accepted again: %v", s, key, err)
		}
		if again != key {
			t.Fatalf("ParseKey(%q) = %q, re-parses as %q", s, key, again)
		}
	})
}

func FuzzMapJSON(f *testing.F) {
	f.Add("key", "value", uint8(0))
	f.Add("a.b", "1", uint8(1))
	f.Add("n", "-12", uint8(2))
	f.Add("flag", "true", uint8(3))
	f.Add("", "", uint8(0))
	f.Add("k", "\"quoted\"\n\t\\", uint8(0))
	f.Add("日本", "语\x00", uint8(0))
	f.Add("{", "}", uint8(0))
	f.Fuzz(func(t *testing.T, key, val string, sel uint8) {
		// Invalid UTF-8 is not representable in JSON; MarshalJSON rejects it.
		// Tracked as the task "vars: Map.MarshalJSON fails on invalid UTF-8".
		if !utf8.ValidString(key) || !utf8.ValidString(val) {
			t.Skip()
		}
		var in any = val
		switch sel % 4 {
		case 1:
			in = len(val)
		case 2:
			in = -int64(len(val))
		case 3:
			in = len(val)%2 == 0
		}
		m := vars.NewMap()
		if err := m.Store(key, in); err != nil {
			return
		}
		if err := m.Store("fixed", "x"); err != nil {
			t.Fatal(err)
		}
		data, err := m.MarshalJSON()
		if err != nil {
			t.Fatalf("MarshalJSON(%q=%#v): %v", key, in, err)
		}
		if !json.Valid(data) {
			t.Fatalf("MarshalJSON produced invalid JSON: %q", data)
		}
		out := vars.NewMap()
		if err := out.UnmarshalJSON(data); err != nil {
			t.Fatalf("UnmarshalJSON(%q): %v", data, err)
		}
		if m.Len() != out.Len() {
			t.Fatalf("round trip of %q: len %d, got %d", data, m.Len(), out.Len())
		}
		m.Range(func(v vars.Variable) bool {
			got := out.Get(v.Name())
			if got.String() != v.String() {
				t.Errorf("round trip of %q: %q = %q, got %q", data, v.Name(), v.String(), got.String())
			}
			return true
		})
	})
}

// TestFuzzSeedKinds pins concrete cases of the property FuzzParseValueAs checks.
func TestFuzzSeedKinds(t *testing.T) {
	tests := []struct {
		in   string
		kind vars.Kind
		want string
	}{
		{"42", vars.KindInt8, "42"},
		{"255", vars.KindUint8, "255"},
		{"true", vars.KindBool, "true"},
		{"1h30m", vars.KindDuration, "1h30m"},
		{"hello", vars.KindString, "hello"},
	}
	for _, tt := range tests {
		v, err := vars.ParseValueAs(tt.in, tt.kind)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, tt.kind, v.Kind())
		testutils.Equal(t, tt.want, v.String())
		again, err := vars.ParseValueAs(v.String(), tt.kind)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, v.String(), again.String())
	}
	_, err := vars.ParseValueAs("128", vars.KindInt8)
	testutils.Error(t, err)
}
