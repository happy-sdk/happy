// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2020 The Happy Authors

package bexp

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestParseKeepsLiteralNULTokens(t *testing.T) {
	names := []string{"SLASH", "OPEN", "CLOSE", "COMMA", "PERIOD"}
	for _, name := range names {
		tok := "\x00v3" + name + "\x00"
		cases := []struct {
			in   string
			want []string
		}{
			{tok, []string{tok}},
			{"x" + tok + "y", []string{"x" + tok + "y"}},
			{"a{b,c}" + tok, []string{"ab" + tok, "ac" + tok}},
			{tok + "{a,b}", []string{tok + "a", tok + "b"}},
			{"\\{" + tok + "\\,", []string{"{" + tok + ","}},
			{"\x00", []string{"\x00"}},
			{"\x00Z{a,b}\x00", []string{"\x00Za\x00", "\x00Zb\x00"}},
		}
		for _, c := range cases {
			got := Parse(c.in)
			testutils.Equal(t, len(c.want), len(got), "%q", c.in)
			if len(got) != len(c.want) {
				continue
			}
			for i := range c.want {
				testutils.Equal(t, c.want[i], got[i], "%q", c.in)
			}
		}
	}
}
