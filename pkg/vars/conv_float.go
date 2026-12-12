// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package vars

import "math"

// floatToInt64 truncates f toward zero and reports whether the result fits
// a signed integer of bitSize bits (0 means platform int). NaN and ±Inf never fit.
func floatToInt64(f float64, bitSize int) (int64, bool) {
	if bitSize == 0 {
		bitSize = uintSize
	}
	f = math.Trunc(f)
	lim := math.Ldexp(1, bitSize-1)
	if math.IsNaN(f) || f < -lim || f >= lim {
		return 0, false
	}
	return int64(f), true
}

// floatToUint64 truncates f toward zero and reports whether the result fits
// an unsigned integer of bitSize bits (0 means platform uint). NaN, ±Inf and
// values that truncate to a negative number never fit.
func floatToUint64(f float64, bitSize int) (uint64, bool) {
	if bitSize == 0 {
		bitSize = uintSize
	}
	f = math.Trunc(f)
	if math.IsNaN(f) || f < 0 || f >= math.Ldexp(1, bitSize) {
		return 0, false
	}
	return uint64(f), true
}
