// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

// Package bytesize parses and formats byte sizes in both SI (base 10) and IEC
// (base 2) units.
//
// IECSize counts bytes with binary prefixes (1 KiB = 1024 bytes) and SISize
// with decimal prefixes (1 kB = 1000 bytes). Both implement Size. Values are
// stored as uint64, so the largest representable size is 2^64-1 bytes (just
// under 16 EiB); zettabyte and yottabyte units are not supported.
//
// Parse converts text such as "1.5 GB" or "64 MiB" to a Size, choosing the
// type from the unit. String formats a size for display, rounding to one
// decimal place; use Bytes or MarshalSetting when the exact count matters.
//
// SISize.String uses the SI-conventional lowercase "kB" for kilobytes, whereas
// the constant is named KB. Parse accepts either spelling.
package bytesize

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/bits"
	"strconv"
	"strings"
	"unicode"
)

// Size is an interface for byte sizes, providing human-readable string and raw bytes.
type Size interface {
	String() string
	Bytes() uint64
}

// IECSize represents IEC (base-2) byte sizes (1 KiB = 2^10 bytes).
type IECSize uint64

// IEC (base-2) byte size constants.
const (
	Byte IECSize = 1
	KiB  IECSize = 1 << (iota * 10) // 2^10 = 1024 (Kibibyte)
	MiB                             // 2^20 = 1048576 (Mebibyte)
	GiB                             // 2^30 = 1073741824 (Gibibyte)
	TiB                             // 2^40 = 1099511627776 (Tebibyte)
	PiB                             // 2^50 = 1125899906842624 (Pebibyte)
	EiB                             // 2^60 = 1152921504606846976 (Exbibyte)

	// *big.Int
	// ZiB                             // 2^70 = 1180591620717411303424 (Zebibyte)
	// YiB                             // 2^80 = 1208925819614629174706176 (Yobibyte)
)

// String converts an IECSize to a human-readable string (base 1024).
func (s IECSize) String() string {
	return bytesToStr(uint64(s), 1024, iecSizes)
}

// Bytes returns the raw byte count.
func (s IECSize) Bytes() uint64 {
	return uint64(s)
}

// MarshalSetting returns the exact byte count as decimal digits so that
// UnmarshalSetting restores the value losslessly. Use String for display.
func (s IECSize) MarshalSetting() ([]byte, error) {
	return strconv.AppendUint(nil, uint64(s), 10), nil
}

// UnmarshalSetting restores an IECSize from a setting value. It accepts the
// plain decimal byte count written by MarshalSetting, which is restored
// exactly, and otherwise falls back to Parse for hand-edited values such as
// "1.5 GiB". Surrounding whitespace is ignored. A fallback value written with
// an SI unit ("1 GB") is converted to its byte count and stored as an IECSize.
// Empty or blank data sets the value to 0. It returns an error if the text is neither form or exceeds 2^64-1 bytes.
func (s *IECSize) UnmarshalSetting(data []byte) error {
	n, err := parseSetting(data)
	if err != nil {
		return err
	}
	*s = IECSize(n)
	return nil
}

// SISize represents SI (base-10) byte sizes (1 KB = 10^3 bytes).
type SISize uint64

// SI (base-10) byte size constants.
const (
	ByteSI SISize = 1
	KB     SISize = 1000 * ByteSI // 10^3 = 1000 (Kilobyte)
	MB     SISize = 1000 * KB     // 10^6 = 1000000 (Megabyte)
	GB     SISize = 1000 * MB     // 10^9 = 1000000000 (Gigabyte)
	TB     SISize = 1000 * GB     // 10^12 = 1000000000000 (Terabyte)
	PB     SISize = 1000 * TB     // 10^15 = 1000000000000000 (Petabyte)
	EB     SISize = 1000 * PB     // 10^18 = 1000000000000000000 (Exabyte)

	// *big.Int
	// ZB     SISize = 1000 * EB     // 10^21 = 1000000000000000000000 (Zettabyte)
	// YB     SISize = 1000 * ZB     // 10^24 = 1000000000000000000000000 (Yottabyte)
)

// String converts an SISize to a human-readable string (base 1000).
func (s SISize) String() string {
	return bytesToStr(uint64(s), 1000, siSizes)
}

// Bytes returns the raw byte count.
func (s SISize) Bytes() uint64 {
	return uint64(s)
}

// MarshalSetting returns the exact byte count as decimal digits so that
// UnmarshalSetting restores the value losslessly. Use String for display.
func (s SISize) MarshalSetting() ([]byte, error) {
	return strconv.AppendUint(nil, uint64(s), 10), nil
}

// UnmarshalSetting restores an SISize from a setting value. It accepts the
// plain decimal byte count written by MarshalSetting, which is restored
// exactly, and otherwise falls back to Parse for hand-edited values such as
// "1.5 GB". Surrounding whitespace is ignored. A fallback value written with
// an IEC unit ("1 GiB") is converted to its byte count and stored as an SISize.
// Empty or blank data sets the value to 0. It returns an error if the text is neither form or exceeds 2^64-1 bytes.
func (s *SISize) UnmarshalSetting(data []byte) error {
	n, err := parseSetting(data)
	if err != nil {
		return err
	}
	*s = SISize(n)
	return nil
}

// parseSetting reads a persisted size. The exact form written by MarshalSetting
// (a plain decimal byte count) is parsed losslessly; anything else, such as
// hand-edited "1.5 GiB", falls back to Parse.
func parseSetting(data []byte) (uint64, error) {
	text := strings.TrimSpace(string(data))
	if text == "" {
		return 0, nil
	}
	if n, err := strconv.ParseUint(text, 10, 64); err == nil {
		return n, nil
	}
	val, err := Parse(text)
	if err != nil {
		return 0, err
	}
	return val.Bytes(), nil
}

var (
	siSizes  = []string{"B", "kB", "MB", "GB", "TB", "PB", "EB", "ZB", "YB"}
	iecSizes = []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB", "ZiB", "YiB"}
	siSymbs  = map[string]uint64{
		"b":  uint64(ByteSI),
		"kb": uint64(KB),
		"mb": uint64(MB),
		"gb": uint64(GB),
		"tb": uint64(TB),
		"pb": uint64(PB),
		"eb": uint64(EB),
		// "zb": uint64(ZB),
		// "yb": uint64(YB),
		"k": uint64(KB),
		"m": uint64(MB),
		"g": uint64(GB),
		"t": uint64(TB),
		"p": uint64(PB),
		"e": uint64(EB),
		// "z":  uint64(ZB),
		// "y":  uint64(YB),
	}
	iecSymbs = map[string]uint64{
		"":    uint64(Byte),
		"kib": uint64(KiB),
		"mib": uint64(MiB),
		"gib": uint64(GiB),
		"tib": uint64(TiB),
		"pib": uint64(PiB),
		"eib": uint64(EiB),
		// "zib": uint64(ZiB),
		// "yib": uint64(YiB),
		"ki": uint64(KiB),
		"mi": uint64(MiB),
		"gi": uint64(GiB),
		"ti": uint64(TiB),
		"pi": uint64(PiB),
		"ei": uint64(EiB),
		// "zi":  uint64(ZiB),
		// "yi":  uint64(YiB),
	}
)

// Parse parses a string like "1.5 GB" or "1024 MiB" into a Size, which is an
// SISize or an IECSize depending on the unit.
//
// The input is a number followed by an optional unit, with optional whitespace
// between them. Units are case-insensitive and are matched as follows:
//
//   - "B", "kB", "MB", "GB", "TB", "PB", "EB" and the bare single letters
//     "k", "m", "g", "t", "p", "e" are SI (powers of 1000) and yield an SISize.
//   - "KiB", "MiB", "GiB", "TiB", "PiB", "EiB" and the short forms "Ki", "Mi",
//     "Gi", "Ti", "Pi", "Ei" are IEC (powers of 1024) and yield an IECSize.
//   - No unit at all means bytes and yields an IECSize, whereas an explicit
//     "B" yields an SISize. Both have the same byte count.
//
// ZB, YB, ZiB, YiB and their short forms are not accepted: they do not fit in
// 64 bits. A result of 2^64 bytes or more is rejected as too large. Signs,
// exponents and other unit names return an error.
//
// Leading and trailing whitespace is ignored. Integers without a fraction are
// parsed exactly. Fractional values are also computed exactly, in integer
// arithmetic on the decimal digits, and the result is truncated toward zero to
// a whole number of bytes: "2.01 KB" is 2010 and "1.5 B" is 1.
//
// Commas are accepted only as well-formed thousands separators in the integer
// part: groups of exactly three digits after a leading group of one to three
// digits ("1,000", "1,234,567.5"). Anything else, such as the European decimal
// "1,5", is rejected rather than guessed at.
func Parse(s string) (Size, error) {
	s = strings.TrimSpace(s)
	if s != "" && (s[0] == '+' || s[0] == '-') {
		return nil, fmt.Errorf("signs are not supported: %q", quote(s))
	}
	lastDigit := strings.IndexFunc(s, func(r rune) bool {
		return !unicode.IsDigit(r) && r != '.' && r != ','
	})
	if lastDigit == -1 {
		lastDigit = len(s)
	}

	num := s[:lastDigit]
	if num == "" {
		return nil, fmt.Errorf("missing number: %q", quote(s))
	}
	if isExponent(s[lastDigit:]) {
		return nil, fmt.Errorf("exponents are not supported: %q", quote(s))
	}
	if strings.Contains(num, ",") {
		intPart, frac, _ := strings.Cut(num, ".")
		if strings.Contains(frac, ",") || !validGrouping(intPart) {
			return nil, fmt.Errorf("invalid number: malformed thousands separator in %q", quote(num))
		}
		num = strings.ReplaceAll(num, ",", "")
	}

	extra := strings.ToLower(strings.TrimSpace(s[lastDigit:]))

	var m uint64
	var isSI bool
	if val, ok := siSymbs[extra]; ok {
		m = val
		isSI = true
	} else if val, ok := iecSymbs[extra]; ok {
		m = val
		isSI = false
	} else {
		return nil, fmt.Errorf("unknown unit: %v", extra)
	}

	var bytesVal uint64
	if !strings.Contains(num, ".") {
		n, err := strconv.ParseUint(num, 10, 64)
		if err != nil {
			var ne *strconv.NumError
			if errors.As(err, &ne) {
				err = ne.Err
			}
			return nil, fmt.Errorf("invalid number: %w: %v", err, quote(s))
		}
		hi, lo := bits.Mul64(n, m)
		if hi != 0 {
			return nil, fmt.Errorf("too large: %v", quote(s))
		}
		bytesVal = lo
	} else {
		v, err := parseFraction(num, m)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", err, quote(s))
		}
		bytesVal = v
	}

	if isSI {
		return SISize(bytesVal), nil
	}
	return IECSize(bytesVal), nil
}

// isExponent reports whether rest, the text after the number, looks like an
// exponent such as "e3", "E+3" or "e-3".
func isExponent(rest string) bool {
	if len(rest) < 2 || (rest[0] != 'e' && rest[0] != 'E') {
		return false
	}
	d := rest[1]
	if (d == '+' || d == '-') && len(rest) > 2 {
		d = rest[2]
	}
	return d >= '0' && d <= '9'
}

const (
	maxIntDigits  = 20  // digits of math.MaxUint64 is 20
	maxFracDigits = 256 // significant fractional digits accepted
	maxQuoted     = 64  // bytes of input quoted in an error message
)

// quote returns s shortened for use in an error message.
func quote(s string) string {
	if len(s) <= maxQuoted {
		return s
	}
	return s[:maxQuoted] + "..."
}

// parseFraction returns floor(num * m) for a decimal num containing a ".",
// computed exactly. It returns an error if num is not digits with a single
// dot, or if the result does not fit in uint64.
func parseFraction(num string, m uint64) (uint64, error) {
	intPart, frac, _ := strings.Cut(num, ".")
	if intPart == "" && frac == "" {
		return 0, errors.New("invalid number")
	}
	for _, r := range intPart + frac {
		if r < '0' || r > '9' {
			return 0, errors.New("invalid number")
		}
	}
	// Bound the work: an integer part of more than 20 significant digits
	// cannot fit in uint64 even with m == 1, and trailing zeros of the
	// fraction do not change the value.
	intPart = strings.TrimLeft(intPart, "0")
	if len(intPart) > maxIntDigits {
		return 0, errors.New("too large")
	}
	frac = strings.TrimRight(frac, "0")
	if len(frac) > maxFracDigits {
		return 0, fmt.Errorf("too many fractional digits (max %d)", maxFracDigits)
	}
	digits, _ := new(big.Int).SetString(intPart+frac+"0", 10)
	frac += "0"
	digits.Mul(digits, new(big.Int).SetUint64(m))
	digits.Quo(digits, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(len(frac))), nil))
	if !digits.IsUint64() {
		return 0, errors.New("too large")
	}
	return digits.Uint64(), nil
}

// validGrouping reports whether s is digits with commas only as well-formed
// thousands separators: 1-3 leading digits, then groups of exactly 3.
func validGrouping(s string) bool {
	groups := strings.Split(s, ",")
	for i, g := range groups {
		if i == 0 {
			if len(g) < 1 || len(g) > 3 {
				return false
			}
		} else if len(g) != 3 {
			return false
		}
		for _, r := range g {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

// bytesToStr converts a byte count to a human-readable string
// with the given base and units.
func bytesToStr(s uint64, base float64, sizes []string) string {
	if float64(s) < base {
		return strconv.FormatUint(s, 10) + " B"
	}

	e := math.Log(float64(s)) / math.Log(base)
	eFloor := math.Floor(e)
	if int(eFloor) >= len(sizes) {
		eFloor = float64(len(sizes) - 1) // Cap at largest unit
	}
	power := math.Pow(base, eFloor)
	val := float64(s) / power

	// Check if value is a whole number or close to the next unit.
	isWholeNumber := math.Abs(val-math.Round(val)) < 0.05
	nextUnitThreshold := math.Pow(base, eFloor+1) - power*0.05

	if float64(s) >= nextUnitThreshold && int(eFloor) < len(sizes)-1 {
		eFloor++
		val = float64(s) / math.Pow(base, eFloor)
		isWholeNumber = true
	}

	if isWholeNumber {
		return fmt.Sprintf("%.0f %s", val, sizes[int(eFloor)])
	}
	return fmt.Sprintf("%.1f %s", val, sizes[int(eFloor)])
}
