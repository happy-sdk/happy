// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package humanize

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"strconv"
	"strings"
	"unicode"
)

const (
	// IEC Sizes in kibis of bits

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	Byte = 1 << (iota * 10)

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	KiByte

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	MiByte

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	GiByte

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	TiByte

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	PiByte

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	EiByte
)

const (
	// SI Sizes

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	IByte = 1

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	KByte = IByte * 1000

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	MByte = KByte * 1000

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	GByte = MByte * 1000

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	TByte = GByte * 1000

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	PByte = TByte * 1000

	// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize instead.
	EByte = PByte * 1000
)

var sizeSymbs = map[string]uint64{
	"": Byte, "b": Byte,
	"kib": KiByte,
	"kb":  KByte,
	"mib": MiByte,
	"mb":  MByte,
	"gib": GiByte,
	"gb":  GByte,
	"tib": TiByte,
	"tb":  TByte,
	"pib": PiByte,
	"pb":  PByte,
	"eib": EiByte,
	"eb":  EByte,
	"ki":  KiByte,
	"k":   KByte,
	"mi":  MiByte,
	"m":   MByte,
	"gi":  GiByte,
	"g":   GByte,
	"ti":  TiByte,
	"t":   TByte,
	"pi":  PiByte,
	"p":   PByte,
	"ei":  EiByte,
	"e":   EByte,
}

// Bytes converts a byte count into a human-readable string using decimal (SI) units (kB, MB, GB, etc.).
// It uses a base of 1000 (1 kB = 1000 bytes).
//
// The value is rounded to one decimal place (half away from zero) and a
// trailing ".0" is dropped, e.g. 1500 is "1.5 kB" and 2000 is "2 kB".
// Counts below 1000 are printed exactly as "N B".
//
// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize.ByteSI(s).String() instead.
func Bytes(s uint64) string {
	sizes := []string{"B", "kB", "MB", "GB", "TB", "PB", "EB"}
	return bytesToStr(s, 1000, sizes)
}

// IBytes converts a byte count into a human-readable string using binary (IEC) units (KiB, MiB, GiB, etc.).
// It uses a base of 1024 (1 KiB = 1024 bytes).
//
// The value is rounded to one decimal place (half away from zero) and a
// trailing ".0" is dropped, e.g. 1536 is "1.5 KiB" and 2048 is "2 KiB".
// Counts below 1024 are printed exactly as "N B".
//
// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize.IECSize(s).String() instead.
func IBytes(s uint64) string {
	sizes := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	return bytesToStr(s, 1024, sizes)
}

// ParseBytes parses a string representation of bytes (like "1.5 GB" or "1024 B") and returns the number of bytes it represents.
// It supports both decimal (SI) and binary (IEC) units.
//
// Syntax: a number, optionally followed by whitespace and a unit. The unit is
// case-insensitive, so "Kb", "kb", "KB" and "kB" all mean the same (1000 bytes);
// it is never read as kilobits. Accepted units:
//   - no unit, "B": bytes;
//   - decimal (powers of 1000): "k"/"kb", "m"/"mb", "g"/"gb", "t"/"tb",
//     "p"/"pb", "e"/"eb";
//   - binary (powers of 1024): "ki"/"kib", "mi"/"mib", "gi"/"gib",
//     "ti"/"tib", "pi"/"pib", "ei"/"eib".
//
// The number is a non-negative decimal, with an optional fractional part
// ("1.5 GB"); a sign, exponent or leading whitespace is an error. A fractional
// result is truncated to whole bytes. Values that do not fit in a uint64
// return an error.
//
// Commas are accepted only as thousands separators in the integer part: a first
// group of 1-3 digits followed by groups of exactly 3 digits ("1,024", "1,234.5 KB").
// Any other use of a comma, such as a decimal comma ("1,5 KB"), returns an error.
//
// Deprecated: Use github.com/happy-sdk/happy/pkg/bytesize.Parse(s) instead.
func ParseBytes(s string) (uint64, error) {
	lastDigit := strings.IndexFunc(s, func(r rune) bool {
		return !unicode.IsDigit(r) && r != '.' && r != ','
	})

	if lastDigit == -1 {
		lastDigit = len(s)
	}

	num := s[:lastDigit]
	if !validCommas(num) {
		return 0, fmt.Errorf("invalid thousands separator: %q", s)
	}
	num = strings.ReplaceAll(num, ",", "")

	extra := strings.ToLower(strings.TrimSpace(s[lastDigit:]))
	m, ok := sizeSymbs[extra]
	if !ok {
		// Keep the original error precedence: number errors first.
		if _, err := strconv.ParseFloat(num, 64); err != nil {
			return 0, err
		}
		return 0, fmt.Errorf("unhandled size name: %v", extra)
	}

	if !strings.Contains(num, ".") {
		n, err := strconv.ParseUint(num, 10, 64)
		if err != nil {
			if errors.Is(err, strconv.ErrRange) {
				return 0, fmt.Errorf("too large: %v", s)
			}
			return 0, err
		}
		hi, lo := bits.Mul64(n, m)
		if hi != 0 {
			return 0, fmt.Errorf("too large: %v", s)
		}
		return lo, nil
	}

	f, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0, err
	}
	f *= float64(m)
	if f >= math.MaxUint64 {
		return 0, fmt.Errorf("too large: %v", s)
	}
	return uint64(f), nil
}

// validCommas reports whether every comma in num is a well-formed thousands
// separator: integer part only, first group 1-3 digits, later groups exactly 3.
func validCommas(num string) bool {
	if !strings.Contains(num, ",") {
		return true
	}
	intPart, _, _ := strings.Cut(num, ".")
	if strings.Contains(num[len(intPart):], ",") {
		return false
	}
	for i, g := range strings.Split(intPart, ",") {
		if i == 0 && (len(g) < 1 || len(g) > 3) || i > 0 && len(g) != 3 {
			return false
		}
	}
	return true
}

// tostr converts a byte count into a human-readable string with a specific base (1024 or 1000).
// It supports various units such as B, kB, MB, etc., and dynamically chooses the appropriate unit based on the size.
func bytesToStr(s uint64, base float64, sizes []string) string {
	if float64(s) < base {
		return strconv.FormatUint(s, 10) + " B"
	}

	e := 0
	power := 1.0
	for e < len(sizes)-1 && float64(s) >= power*base {
		power *= base
		e++
	}
	val := round1(float64(s) / power)

	// One-decimal rounding reached the next unit (e.g. 999.95 kB), promote it.
	if val >= base && e < len(sizes)-1 {
		power *= base
		e++
		val = round1(float64(s) / power)
	}

	if val == math.Trunc(val) {
		return strconv.FormatFloat(val, 'f', 0, 64) + " " + sizes[e]
	}
	return strconv.FormatFloat(val, 'f', 1, 64) + " " + sizes[e]
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
