// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package bexp

import (
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestParseSequenceOverflow(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"{9223372036854775806..9223372036854775807}", []string{"9223372036854775806", "9223372036854775807"}},
		{"{9223372036854775807..9223372036854775806}", []string{"9223372036854775807", "9223372036854775806"}},
		{"{-9223372036854775808..9223372036854775807}", []string{"{-9223372036854775808..9223372036854775807}"}},
		{"{1..2..9223372036854775807}", []string{"1"}},
		{"{-9223372036854775808..-9223372036854775807}", []string{"-9223372036854775808", "-9223372036854775807"}},
		{"{1..3..0}", []string{"{1..3..0}"}},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			done := make(chan []string, 1)
			go func() {
				defer func() {
					if r := recover(); r != nil {
						done <- nil
					}
				}()
				done <- Parse(tt.in)
			}()
			select {
			case got := <-done:
				if tt.want == nil {
					return // only must not hang
				}
				testutils.Equal(t, len(tt.want), len(got), got)
				if len(got) == len(tt.want) {
					for i := range got {
						testutils.Equal(t, tt.want[i], got[i])
					}
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("Parse(%q) did not return in time", tt.in)
			}
		})
	}
}

func TestParseNumericSequenceOutOfRange(t *testing.T) {
	for _, in := range []string{
		"{99999999999999999999..99999999999999999999}",
		"{1..99999999999999999999}",
		"{99999999999999999999..1}",
		"{1..3..99999999999999999999}",
		"{1..3..-99999999999999999999}",
		"{-99999999999999999999..1}",
	} {
		t.Run(in, func(t *testing.T) {
			testutils.EqualAny(t, []string{in}, Parse(in))
			_, err := ParseValid(in)
			testutils.Error(t, err)
		})
	}
}

func TestParseAlphaSequenceUnaffected(t *testing.T) {
	testutils.EqualAny(t, []string{"a", "b", "c"}, Parse("{a..c}"))
	testutils.EqualAny(t, []string{"a", "c", "e"}, Parse("{a..e..2}"))
}

func TestParseCrossProductBounded(t *testing.T) {
	big := "{1..100}{1..100}{1..100}{1..100}"
	start := time.Now()
	got := Parse(big)
	testutils.Equal(t, 1, len(got))
	testutils.Equal(t, big, got[0])
	if time.Since(start) > 5*time.Second {
		t.Fatalf("Parse(%q) too slow", big)
	}
	_, err := ParseValid(big)
	testutils.Equal(t, ErrUnchangedBraceExpansion, err)

	// comma lists multiply too
	list := "{a,b,c,d,e,f,g,h,i,j}{a,b,c,d,e,f,g,h,i,j}{a,b,c,d,e,f,g,h,i,j}{a,b,c,d,e,f,g,h,i,j}{a,b,c,d,e,f,g,h,i,j}{a,b,c,d,e,f,g,h,i,j}{a,b,c,d,e,f,g,h,i,j}"
	got = Parse(list)
	testutils.Equal(t, 1, len(got))
	testutils.Equal(t, list, got[0])
}

func TestParseCrossProductAtLimit(t *testing.T) {
	got := Parse("{1..1000}{1..1000}")
	testutils.Equal(t, 1_000_000, len(got))
}

func TestParseCrossProductOverflowNested(t *testing.T) {
	for _, in := range []string{
		"{1..2}{1..1000}{1..1000}{1..2}",
		"x{a,b}{1..1000}{1..1000}{1..2}",
		"{a,{1..1000}{1..1000}{1..2}}",
	} {
		t.Run(in, func(t *testing.T) {
			got := Parse(in)
			testutils.Equal(t, 1, len(got))
			testutils.Equal(t, in, got[0])
			_, err := ParseValid(in)
			testutils.Equal(t, ErrUnchangedBraceExpansion, err)
		})
	}
}
