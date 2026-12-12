// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package humanize

import (
	"math"
	"strconv"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestByteParsing(t *testing.T) {
	tests := []struct {
		in  string
		exp uint64
	}{
		{"42", 42},
		{"42MB", 42000000},
		{"42MiB", 44040192},
		{"42mb", 42000000},
		{"42mib", 44040192},
		{"42MIB", 44040192},
		{"42 MB", 42000000},
		{"42 MiB", 44040192},
		{"42 mb", 42000000},
		{"42 mib", 44040192},
		{"42 MIB", 44040192},
		{"42.5MB", 42500000},
		{"42.5MiB", 44564480},
		{"42.5 MB", 42500000},
		{"42.5 MiB", 44564480},
		// No need to say B
		{"42M", 42000000},
		{"42Mi", 44040192},
		{"42m", 42000000},
		{"42mi", 44040192},
		{"42MI", 44040192},
		{"42 M", 42000000},
		{"42 Mi", 44040192},
		{"42 m", 42000000},
		{"42 mi", 44040192},
		{"42 MI", 44040192},
		{"42.5M", 42500000},
		{"42.5Mi", 44564480},
		{"42.5 M", 42500000},
		{"42.5 Mi", 44564480},
		// Bug #42
		{"1,005.03 MB", 1005030000},
		// Large testing, breaks when too much larger than
		// this.
		{"12.5 EB", uint64(12.5 * float64(EByte))},
		{"12.5 E", uint64(12.5 * float64(EByte))},
		{"12.5 EiB", uint64(12.5 * float64(EiByte))},
	}

	for _, p := range tests {
		got, err := ParseBytes(p.in)
		if err != nil {
			t.Errorf("Couldn't parse %v: %v", p.in, err)
		}
		if got != p.exp {
			t.Errorf("Expected %v for %v, got %v",
				p.exp, p.in, got)
		}
	}
}

func TestByteErrors(t *testing.T) {
	got, err := ParseBytes("84 JB")
	if err == nil {
		t.Errorf("Expected error, got %v", got)
	}
	_, err = ParseBytes("")
	if err == nil {
		t.Errorf("Expected error parsing nothing")
	}
	got, err = ParseBytes("16 EiB")
	if err == nil {
		t.Errorf("Expected error, got %v", got)
	}
}

type Tests struct {
	Name     string
	In       string
	Expected string
}

func TestIBytes(t *testing.T) {
	data := testutils.NamedData[uint64, string]{
		{"Exactly 1 KiB", KiByte, "1 KiB"},
		{"Exactly 1 MiB", MiByte, "1 MiB"},
		{"Exactly 1 GiB", GiByte, "1 GiB"},
		{"Exactly 1 TiB", TiByte, "1 TiB"},
		{"Exactly 1 PiB", PiByte, "1 PiB"},
		{"Exactly 1 EiB", EiByte, "1 EiB"},
		{"Half a KiB", KiByte / 2, "512 B"},
		{"Just below 1 KiB", KiByte - 1, "1023 B"},
		{"1.5 KiB", KiByte + KiByte/2, "1.5 KiB"},
		{"Just below 1 MiB", MiByte - 1, "1 MiB"},
		{"10 MiB", 10 * MiByte, "10 MiB"},
		{"100.5 MiB", 100*MiByte + MiByte/2, "100.5 MiB"},
		{"1 GiB plus 1 Byte", GiByte + 1, "1 GiB"},
		{"500 TiB", 500 * TiByte, "500 TiB"},
	}
	for _, test := range data {
		testutils.Equal(t, test.Want, IBytes(test.In), test.Name)
	}
}
func TestBytes(t *testing.T) {
	data := testutils.NamedData[uint64, string]{
		{"Exactly 1 kB", KByte, "1 kB"},
		{"Exactly 1 MB", MByte, "1 MB"},
		{"Exactly 1 GB", GByte, "1 GB"},
		{"Exactly 1 TB", TByte, "1 TB"},
		{"Exactly 1 PB", PByte, "1 PB"},
		{"Exactly 1 EB", EByte, "1 EB"},
		{"Half a kB", KByte / 2, "500 B"},
		{"Just below 1 kB", KByte - 1, "999 B"},
		{"1.5 kB", KByte + KByte/2, "1.5 kB"},
		{"Just below 1 MB", MByte - 1, "1 MB"},
		{"10 MB", 10 * MByte, "10 MB"},
		{"100.5 MB", 100*MByte + MByte/2, "100.5 MB"},
		{"1 GB plus 1 Byte", GByte + 1, "1 GB"},
		// Edge case: very large number
		{"500 TB", 500 * TByte, "500 TB"},
	}
	for _, test := range data {
		testutils.Equal(t, test.Want, Bytes(test.In), test.Name)
	}
}

func TestBytesRounding(t *testing.T) {
	si := testutils.NamedData[uint64, string]{
		{"1.09 kB keeps decimal", 1090, "1.1 kB"},
		{"1.05 kB", 1050, "1.1 kB"},
		{"1.04 kB rounds to whole", 1040, "1 kB"},
		{"999.949 kB", 999949, "999.9 kB"},
		{"999.95 kB promotes", 999950, "1 MB"},
		{"1000 B boundary", 1000, "1 kB"},
		{"999 B", 999, "999 B"},
	}
	for _, test := range si {
		testutils.Equal(t, test.Want, Bytes(test.In), test.Name)
	}
	iec := testutils.NamedData[uint64, string]{
		{"1100 B", 1100, "1.1 KiB"},
		{"5.09 MiB", 5*MiByte + 90*KiByte, "5.1 MiB"},
		{"1023.96 KiB promotes", MiByte - 40, "1 MiB"},
		{"1023.9 KiB stays", MiByte - 100, "1023.9 KiB"},
		{"1000 B", 1000, "1000 B"},
	}
	for _, test := range iec {
		testutils.Equal(t, test.Want, IBytes(test.In), test.Name)
	}
}

func TestParseBytesLargeIntegers(t *testing.T) {
	tests := []struct {
		in  string
		exp uint64
	}{
		{"9007199254740993", 9007199254740993},
		{"9007199254740993 B", 9007199254740993},
		{"18446744073709551615", math.MaxUint64},
		{"18446744073709551615 B", math.MaxUint64},
		{"9223372036854775808", 1 << 63},
		{"1,000,000", 1000000},
		{"15 EiB", 15 * EiByte},
	}
	for _, p := range tests {
		got, err := ParseBytes(p.in)
		if !testutils.NoError(t, err, p.in) {
			continue
		}
		testutils.Equal(t, p.exp, got, p.in)
	}
}

func TestParseBytesTooLarge(t *testing.T) {
	for _, in := range []string{
		"18446744073709551616",
		"18446744073709551616 B",
		"18446744073709551615 kB",
		"16 EiB",
		"99999999999999999999999",
	} {
		got, err := ParseBytes(in)
		if err == nil {
			t.Errorf("expected error for %q, got %v", in, got)
		}
	}
}

func TestParseBytesRoundTrip(t *testing.T) {
	var values []uint64
	for _, base := range []uint64{1 << 53, 1 << 63} {
		for d := uint64(0); d < 5; d++ {
			values = append(values, base-d, base+d)
		}
	}
	for d := uint64(0); d < 5; d++ {
		values = append(values, math.MaxUint64-d)
	}
	for _, v := range values {
		got, err := ParseBytes(strconv.FormatUint(v, 10) + " B")
		if !testutils.NoError(t, err, v) {
			continue
		}
		testutils.Equal(t, v, got)
	}
}

func TestParseBytesCommas(t *testing.T) {
	valid := []struct {
		in  string
		exp uint64
	}{
		{"1,024 B", 1024},
		{"1,234.5 KB", 1234500},
		{"999 B", 999},
		{"12,345,678", 12345678},
		{"123,456 B", 123456},
	}
	for _, p := range valid {
		got, err := ParseBytes(p.in)
		if !testutils.NoError(t, err, p.in) {
			continue
		}
		testutils.Equal(t, p.exp, got, p.in)
	}
	for _, in := range []string{
		"1,5 KB", "1,,2", ",1", "1,23 B", "1,2345 B", "1234,567 B",
		"1,234,56 B", "1.5,000 KB", "1,000.0,0 B", "1, 000 B", "1,", "1,234, B",
	} {
		got, err := ParseBytes(in)
		if err == nil {
			t.Errorf("expected error for %q, got %v", in, got)
		}
	}
}
