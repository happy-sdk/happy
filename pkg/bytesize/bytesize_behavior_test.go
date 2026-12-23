// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package bytesize

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// TestStringBoundaries pins the exact output of String around unit boundaries,
// the 5% "next unit" promotion and the cap at the largest unit.
func TestStringBoundaries(t *testing.T) {
	tests := []struct {
		name string
		in   uint64
		si   string
		iec  string
	}{
		{"zero", 0, "0 B", "0 B"},
		{"one", 1, "1 B", "1 B"},
		{"999", 999, "999 B", "999 B"},
		{"1000", 1000, "1 kB", "1000 B"},
		{"1023", 1023, "1 kB", "1023 B"},
		{"1024", 1024, "1 kB", "1 KiB"},
		{"1025", 1025, "1 kB", "1 KiB"},
		{"1500", 1500, "1.5 kB", "1.5 KiB"},
		// SI: threshold is 1e6 - 1000*0.05 = 999950.
		{"SI just below promotion", 999949, "999.9 kB", "976.5 KiB"},
		{"SI at promotion", 999950, "1 MB", "976.5 KiB"},
		{"1e6", 1000000, "1 MB", "976.6 KiB"},
		// IEC: threshold is 2^20 - 1024*0.05 = 1048524.8.
		{"IEC just below promotion", 1<<20 - 52, "1 MB", "1023.9 KiB"},
		{"IEC at promotion", 1<<20 - 51, "1 MB", "1 MiB"},
		{"2^20-1", 1<<20 - 1, "1 MB", "1 MiB"},
		{"2^20", 1 << 20, "1 MB", "1 MiB"},
		{"1e9", 1e9, "1 GB", "953.7 MiB"},
		{"2^30", 1 << 30, "1.1 GB", "1 GiB"},
		{"1e12", 1e12, "1 TB", "931.3 GiB"},
		{"2^40", 1 << 40, "1.1 TB", "1 TiB"},
		{"1e15", 1e15, "1 PB", "909.5 TiB"},
		{"2^50", 1 << 50, "1.1 PB", "1 PiB"},
		{"1e18", 1e18, "1 EB", "888.2 PiB"},
		{"2^60", 1 << 60, "1.2 EB", "1 EiB"},
		{"2^60-1", 1<<60 - 1, "1.2 EB", "1 EiB"},
		{"2^63", 1 << 63, "9.2 EB", "8 EiB"},
		{"MaxUint64", math.MaxUint64, "18.4 EB", "16 EiB"},
	}
	for _, tc := range tests {
		testutils.Equal(t, tc.si, SISize(tc.in).String(), "SI "+tc.name)
		testutils.Equal(t, tc.iec, IECSize(tc.in).String(), "IEC "+tc.name)
	}
}

// TestStringCapsAtLargestUnit uses a custom unit table to exercise the cap,
// which no uint64 value reaches with the built-in tables.
func TestStringCapsAtLargestUnit(t *testing.T) {
	testutils.Equal(t, "1000 kB", bytesToStr(1e6, 1000, []string{"B", "kB"}))
	testutils.Equal(t, "1.5 kB", bytesToStr(1500, 1000, []string{"B", "kB"}))
}

func TestSizeBytesAndInterface(t *testing.T) {
	var s Size = SISize(42)
	testutils.Equal(t, uint64(42), s.Bytes())
	s = IECSize(42)
	testutils.Equal(t, uint64(42), s.Bytes())
}

func TestParseTypesAndBytes(t *testing.T) {
	const si, iec = "bytesize.SISize", "bytesize.IECSize"
	tests := []struct {
		in    string
		typ   string
		bytes uint64
	}{
		{"1 B", si, 1},
		{"1B", si, 1},
		{"1 b", si, 1},
		{"1", iec, 1},
		{"1 K", si, 1000},
		{"1 k", si, 1000},
		{"1 Ki", iec, 1024},
		{"1 kB", si, 1000},
		{"1 KB", si, 1000},
		{"1 kb", si, 1000},
		{"1 KiB", iec, 1024},
		{"1 kib", iec, 1024},
		{"1 KIB", iec, 1024},
		{"1 mB", si, 1000000},
		{"1 Mi", iec, 1 << 20},
		{"1 G", si, 1e9},
		{"1 Gi", iec, 1 << 30},
		{"1 T", si, 1e12},
		{"1 Ti", iec, 1 << 40},
		{"1 P", si, 1e15},
		{"1 Pi", iec, 1 << 50},
		{"1 E", si, 1e18},
		{"1 Ei", iec, 1 << 60},
		{"1 EiB", iec, 1 << 60},
		{"0", iec, 0},
		{"0 KB", si, 0},
		{"1.5 KiB", iec, 1536},
		{"1.5", iec, 1},
		{"5.", iec, 5},
		{".5 KB", si, 500},
		{"1,000", iec, 1000},
		{"  2 MiB\t", iec, 2 << 20},
		{"17 EB", si, 17e18},
		{"18446744073709551615", iec, math.MaxUint64},
		{"18446744073709551615 B", si, math.MaxUint64},
		{"15 EiB", iec, 15 << 60},
	}
	for _, tc := range tests {
		got, err := Parse(tc.in)
		if !testutils.NoError(t, err, "Parse(%q)", tc.in) {
			continue
		}
		testutils.Equal(t, tc.typ, fmt.Sprintf("%T", got), "type of Parse(%q)", tc.in)
		testutils.Equal(t, tc.bytes, got.Bytes(), "bytes of Parse(%q)", tc.in)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		in   string
		want string // substring of the error
	}{
		{"", "missing number"},
		{"   ", "missing number"},
		{"KB", "missing number"},
		{"1 ZB", "unknown unit: zb"},
		{"1 YiB", "unknown unit: yib"},
		{"-5", "signs are not supported"},
		{"+5", "signs are not supported"},
		{"1e3", "exponents are not supported"},
		{"0x10", "unknown unit: x10"},
		{"1 MB MB", "unknown unit: mb mb"},
		{"1 B B", "unknown unit: b b"},
		{"1 KB 1", "unknown unit: kb 1"},
		{"1..2", "invalid number"},
		{"1.2.3 KB", "invalid number"},
		{".", "invalid number"},
		{"1,5", "malformed thousands separator"},
		{"1,00", "malformed thousands separator"},
		{"1,0000", "malformed thousands separator"},
		{",000", "malformed thousands separator"},
		{"1,000.5,5", "malformed thousands separator"},
		{"18446744073709551616", "value out of range"},
		{"18446744073709551615 K", "too large"},
		{"16 EiB", "too large"},
		{"19 EB", "too large"},
		{"18.5 EB", "too large"},
		{"1e30 B", "exponents are not supported"},
		{"1E+3", "exponents are not supported"},
		{"-1 KB", "signs are not supported"},
		{" -", "signs are not supported"},
		{"99999999999999999999.5", "too large"},
	}
	for _, tc := range tests {
		got, err := Parse(tc.in)
		if !testutils.Error(t, err, "Parse(%q) = %v", tc.in, got) {
			continue
		}
		testutils.Equal(t, true, got == nil, "Parse(%q) returned non-nil Size", tc.in)
		testutils.Assert(t, strings.Contains(err.Error(), tc.want),
			"Parse(%q) error %q does not contain %q", tc.in, err.Error(), tc.want)
	}
}

func TestMarshalSettingExact(t *testing.T) {
	data, err := IECSize(1536).MarshalSetting()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "1536", string(data))

	data, err = SISize(math.MaxUint64).MarshalSetting()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "18446744073709551615", string(data))
}

func TestUnmarshalSettingErrorLeavesReceiver(t *testing.T) {
	bad := []string{"abc", "-1", "1 ZB", "1,5", "18446744073709551616", "16 EiB"}
	for _, in := range bad {
		iec := IECSize(1234)
		testutils.Error(t, iec.UnmarshalSetting([]byte(in)), "iec %q", in)
		testutils.Equal(t, IECSize(1234), iec, "iec receiver after %q", in)

		si := SISize(5678)
		testutils.Error(t, si.UnmarshalSetting([]byte(in)), "si %q", in)
		testutils.Equal(t, SISize(5678), si, "si receiver after %q", in)
	}
}

// TestUnmarshalSettingIgnoresTargetType documents current behaviour: the unit
// in the text decides the base, not the receiver type, so "1 GB" stored into an
// IECSize is 1e9 bytes (not 1<<30) and "1 GiB" stored into an SISize is 1<<30.
func TestUnmarshalSettingIgnoresTargetType(t *testing.T) {
	var iec IECSize
	if !testutils.NoError(t, iec.UnmarshalSetting([]byte("1 GB"))) {
		return
	}
	testutils.Equal(t, IECSize(1000000000), iec)
	testutils.Equal(t, "953.7 MiB", iec.String())

	var si SISize
	if !testutils.NoError(t, si.UnmarshalSetting([]byte(" 1 GiB "))) {
		return
	}
	testutils.Equal(t, SISize(1<<30), si)

	// Plain digits are exact and surrounding whitespace is ignored.
	if !testutils.NoError(t, si.UnmarshalSetting([]byte(" 1500\n"))) {
		return
	}
	testutils.Equal(t, SISize(1500), si)
}

// TestUnmarshalSettingEmptyIsZero checks that empty or blank data resets the
// value to zero, as the settings built-ins do for a field without a default.
func TestUnmarshalSettingEmptyIsZero(t *testing.T) {
	for _, data := range [][]byte{nil, []byte(""), []byte("  "), []byte(" \t\n")} {
		si := SISize(5)
		if !testutils.NoError(t, si.UnmarshalSetting(data), "SISize %q", data) {
			return
		}
		testutils.Equal(t, SISize(0), si, "SISize %q", data)

		iec := IECSize(5)
		if !testutils.NoError(t, iec.UnmarshalSetting(data), "IECSize %q", data) {
			return
		}
		testutils.Equal(t, IECSize(0), iec, "IECSize %q", data)
	}

	var s SISize
	testutils.Error(t, s.UnmarshalSetting([]byte("nope")))
}
