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

func TestIECString(t *testing.T) {
	data := testutils.NamedData[IECSize, string]{
		{"Exactly 1 KiB", KiB, "1 KiB"},
		{"Exactly 1 MiB", MiB, "1 MiB"},
		{"Exactly 1 GiB", GiB, "1 GiB"},
		{"Exactly 1 TiB", TiB, "1 TiB"},
		{"Exactly 1 PiB", PiB, "1 PiB"},
		{"Exactly 1 EiB", EiB, "1 EiB"},
		{"Half a KiB", KiB / 2, "512 B"},
		{"Just below 1 KiB", KiB - 1, "1023 B"},
		{"1.5 KiB", KiB + KiB/2, "1.5 KiB"},
		{"Just below 1 MiB", MiB - 1, "1 MiB"},
		{"10 MiB", 10 * MiB, "10 MiB"},
		{"100.5 MiB", 100*MiB + MiB/2, "100.5 MiB"},
		{"1 GiB plus 1 Byte", GiB + 1, "1 GiB"},
		{"500 TiB", 500 * TiB, "500 TiB"},
		{"Exactly 1 PiB", PiB, "1 PiB"},
		{"Exactly 1 EiB", EiB, "1 EiB"},
	}
	for _, test := range data {
		testutils.Equal(t, test.Want, test.In.String(), test.Name)
	}
}

func TestSIString(t *testing.T) {
	data := testutils.NamedData[SISize, string]{
		{"Exactly 1 kB", KB, "1 kB"},
		{"Exactly 1 MB", MB, "1 MB"},
		{"Exactly 1 GB", GB, "1 GB"},
		{"Exactly 1 TB", TB, "1 TB"},
		{"Exactly 1 PB", PB, "1 PB"},
		{"Exactly 1 EB", EB, "1 EB"},
		{"Half a kB", KB / 2, "500 B"},
		{"Just below 1 kB", KB - 1, "999 B"},
		{"1.5 kB", KB + KB/2, "1.5 kB"},
		{"Just below 1 MB", MB - 1, "1 MB"},
		{"10 MB", 10 * MB, "10 MB"},
		{"100.5 MB", 100*MB + MB/2, "100.5 MB"},
		{"1 GB plus 1 Byte", GB + 1, "1 GB"},
		{"500 TB", 500 * TB, "500 TB"},
		{"Exactly 1 PB", PB, "1 PB"},
		{"Exactly 1 EB", EB, "1 EB"},
	}
	for _, test := range data {
		testutils.Equal(t, test.Want, test.In.String(), test.Name)
	}
}

func TestParse(t *testing.T) {
	data := testutils.Data[string, uint64]{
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

		{"1,005.03 MB", 1005030000},

		{"12.5 EB", uint64(12.5 * float64(EB))},
		{"12.5 E", uint64(12.5 * float64(EB))},
		{"12.5 EiB", uint64(12.5 * float64(EiB))},
	}
	for _, p := range data {
		got, err := Parse(p.In)
		testutils.NoError(t, err)
		testutils.Equal(t, p.Want, got.Bytes())
		testutils.Equal(t, p.Want, got.Bytes())
	}
}

func TestByteErrors(t *testing.T) {
	got, err := Parse("84 JB")
	if err == nil {
		t.Errorf("Expected error, got %v", got)
	}
	_, err = Parse("")
	if err == nil {
		t.Errorf("Expected error parsing nothing")
	}
	got, err = Parse("16 EiB")
	if err == nil {
		t.Errorf("Expected error, got %v", got)
	}
}

func TestSettingRoundTrip(t *testing.T) {
	values := []uint64{0, 1, 1025, 1500, 1<<40 + 12345, 1 << 60, math.MaxUint64}
	for _, v := range values {
		var iec IECSize
		data, err := IECSize(v).MarshalSetting()
		if !testutils.NoError(t, err) {
			return
		}
		if !testutils.NoError(t, iec.UnmarshalSetting(data), "iec %d from %q", v, data) {
			return
		}
		testutils.Equal(t, IECSize(v), iec, "iec round trip of %d via %q", v, data)

		var si SISize
		data, err = SISize(v).MarshalSetting()
		if !testutils.NoError(t, err) {
			return
		}
		if !testutils.NoError(t, si.UnmarshalSetting(data), "si %d from %q", v, data) {
			return
		}
		testutils.Equal(t, SISize(v), si, "si round trip of %d via %q", v, data)
	}
}

func TestUnmarshalSettingHumanText(t *testing.T) {
	var s IECSize
	if !testutils.NoError(t, s.UnmarshalSetting([]byte("1.5 KiB"))) {
		return
	}
	testutils.Equal(t, IECSize(1536), s)
}

func TestParseExactIntegers(t *testing.T) {
	data := testutils.Data[string, uint64]{
		{"9007199254740993", 9007199254740993},
		{"9007199254740993 B", 9007199254740993},
		{"18446744073709551615", math.MaxUint64},
		{"18446744073709551615 B", math.MaxUint64},
		{"15 EiB", 15 * uint64(EiB)},
	}
	for _, p := range data {
		got, err := Parse(p.In)
		if !testutils.NoError(t, err, p.In) {
			continue
		}
		testutils.Equal(t, p.Want, got.Bytes(), p.In)
	}
	for _, in := range []string{"18446744073709551616", "18446744073709551616 B", "16 EiB", "18446744073709551615 KB"} {
		_, err := Parse(in)
		testutils.Error(t, err, in)
	}
}

func TestParseCommas(t *testing.T) {
	ok := testutils.Data[string, uint64]{
		{"1,000", 1000},
		{"1,234,567", 1234567},
		{"1,234,567.5 B", 1234567},
		{"1,000 KB", 1000000},
	}
	for _, p := range ok {
		got, err := Parse(p.In)
		if !testutils.NoError(t, err, p.In) {
			continue
		}
		testutils.Equal(t, p.Want, got.Bytes(), p.In)
	}
	for _, in := range []string{"1,5 GB", ",5", "1,0", "1,00", "1,0000", ",000", "1,,000", "1,000,", "1.5,000", "1,000,00"} {
		_, err := Parse(in)
		testutils.Error(t, err, in)
	}
}

func TestParseWhitespace(t *testing.T) {
	for _, in := range []string{"  5 MB", "5 MB ", "\t5 MB\n", " 5MB "} {
		got, err := Parse(in)
		if !testutils.NoError(t, err, in) {
			continue
		}
		testutils.Equal(t, uint64(5000000), got.Bytes(), in)
	}
}

func TestParseFractionExact(t *testing.T) {
	for _, u := range []struct {
		name string
		mult uint64
	}{{"KB", 1000}, {"KiB", 1024}} {
		for i := uint64(1); i < 2000; i++ {
			in := fmt.Sprintf("%d.%02d %s", i/100, i%100, u.name)
			// exact value is i/100 * mult, truncated toward zero.
			want := i * u.mult / 100
			got, err := Parse(in)
			if !testutils.NoError(t, err, in) {
				return
			}
			testutils.Equal(t, want, got.Bytes(), in)
		}
	}
}

func TestParseFractionLimits(t *testing.T) {
	got, err := Parse("18446744073709551615.0")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, uint64(math.MaxUint64), got.Bytes())

	_, err = Parse("18446744073709551616.0")
	testutils.Error(t, err)
	_, err = Parse("15.999999999999999999999 EiB")
	testutils.NoError(t, err)
	_, err = Parse("16 EiB")
	testutils.Error(t, err)
	_, err = Parse("1.2.3")
	testutils.Error(t, err)
	_, err = Parse(".")
	testutils.Error(t, err)
	got, err = Parse(".5 KB")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, uint64(500), got.Bytes())
}

func TestParseHugeInputBoundedErrors(t *testing.T) {
	const n = 1 << 20
	inputs := []string{
		strings.Repeat("1", n) + ".5 KB",
		strings.Repeat("1", n) + " KB",
		"1." + strings.Repeat("1", n) + " KB",
		"0." + strings.Repeat("0", n) + "1 KB",
		strings.Repeat("1", n) + ",5 KB",
	}
	for i, in := range inputs {
		_, err := Parse(in)
		if !testutils.Error(t, err, "input %d", i) {
			continue
		}
		testutils.Assert(t, len(err.Error()) < 256, "input %d: error is %d bytes", i, len(err.Error()))
	}
}

func TestParseFractionLeadingAndTrailingZeros(t *testing.T) {
	v, err := Parse("000000000000000000000000001.50 B")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, uint64(1), uint64(v.(SISize)))
}
