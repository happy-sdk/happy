// SPDX-License-Identifier: Apache-2.0

package vars_test

import (
	"errors"
	"math"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
)

func TestNewValueAsNumeric(t *testing.T) {
	type tc struct {
		name string
		val  any
		kind vars.Kind
		str  string // expected String(); empty when an error is expected
		fail bool
	}
	tests := []tc{
		{"int64 to uint8 fits", int64(200), vars.KindUint8, "200", false},
		{"int64 to uint8 overflow", int64(300), vars.KindUint8, "", true},
		{"int64 negative to uint8", int64(-1), vars.KindUint8, "", true},
		{"int64 negative to uint64", int64(-1), vars.KindUint64, "", true},
		{"int64 to int8 overflow", int64(128), vars.KindInt8, "", true},
		{"int64 to int8 fits", int64(-128), vars.KindInt8, "-128", false},
		{"int64 to float64", int64(7), vars.KindFloat64, "7", false},
		{"uint64 to int64 fits", uint64(42), vars.KindInt64, "42", false},
		{"uint64 to int64 overflow", uint64(1 << 63), vars.KindInt64, "", true},
		{"uint64 to int overflow", uint64(math.MaxUint64), vars.KindInt, "", true},
		{"uint64 to uint16 overflow", uint64(70000), vars.KindUint16, "", true},
		{"float64 to int fits", float64(12), vars.KindInt, "12", false},
		{"float64 fractional to int", 1.5, vars.KindInt, "", true},
		{"float64 NaN to int", math.NaN(), vars.KindInt, "", true},
		{"float64 +Inf to int64", math.Inf(1), vars.KindInt64, "", true},
		{"float64 1e20 to int64", 1e20, vars.KindInt64, "", true},
		{"float64 negative to uint", -3.0, vars.KindUint, "", true},
		{"float64 300 to uint8", 300.0, vars.KindUint8, "", true},
		{"float64 to int64 fits", 3.0, vars.KindInt64, "3", false},
		{"float64 to uint64 fits", 5.0, vars.KindUint64, "5", false},
		{"float32 fractional to int", float32(2.5), vars.KindInt, "", true},
		{"int to uint8 overflow", 300, vars.KindUint8, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := vars.NewValueAs(tt.val, tt.kind)
			if tt.fail {
				testutils.Error(t, err)
				testutils.Assert(t, errors.Is(err, vars.ErrRange), "want ErrRange, got %v", err)
				return
			}
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, tt.str, v.String())
			testutils.Equal(t, tt.kind, v.Kind())
		})
	}
}

func TestNewValueAsNumericAccessors(t *testing.T) {
	v, err := vars.NewValueAs(uint64(42), vars.KindInt64)
	if !testutils.NoError(t, err) {
		return
	}
	n, err := v.Int64()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, int64(42), n)

	v, err = vars.NewValueAs(1e3, vars.KindInt64)
	if !testutils.NoError(t, err) {
		return
	}
	n, err = v.Int64()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, int64(1000), n)

	v, err = vars.NewValueAs(int64(200), vars.KindUint8)
	if !testutils.NoError(t, err) {
		return
	}
	u, err := v.Uint8()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, uint8(200), u)
}

func TestNewAsStringSlice(t *testing.T) {
	for _, kind := range []vars.Kind{vars.KindSlice, vars.KindString} {
		v, err := vars.NewAs("l", []string{"a", "b"}, true, kind)
		if !testutils.NoError(t, err, kind.String()) {
			continue
		}
		testutils.Equal(t, "a\x1fb", v.String(), kind.String())
		val, err := vars.NewValueAs([]string{"a", "b"}, kind)
		if testutils.NoError(t, err, kind.String()) {
			testutils.Equal(t, "a\x1fb", val.String(), kind.String())
		}
	}
	for _, kind := range []vars.Kind{vars.KindInt, vars.KindBool, vars.KindFloat64, vars.KindDuration} {
		_, err := vars.NewAs("l", []string{"a", "b"}, true, kind)
		testutils.Error(t, err, kind.String())
		_, err = vars.NewValueAs([]string{"a", "b"}, kind)
		testutils.Error(t, err, kind.String())
	}
}
