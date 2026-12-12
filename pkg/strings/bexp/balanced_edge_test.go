// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2020 The Happy Authors

package bexp

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestBalancedEdgeCases(t *testing.T) {
	valid := func(start, end int, pre, body, post string) BalancedResult {
		return BalancedResult{Valid: true, Start: start, End: end, Pre: pre, Body: body, Post: post}
	}
	tests := []struct {
		name, a, b, str string
		want            BalancedResult
	}{
		{"empty a", "", "}", "a}b", BalancedResult{}},
		{"empty b", "{", "", "a{b", BalancedResult{}},
		{"empty a and b", "", "", "abc", BalancedResult{}},
		{"empty a and b, empty str", "", "", "", BalancedResult{}},
		{"empty str", "{", "}", "", BalancedResult{}},
		{"same delimiter, pair", "|", "|", "a|b|c", valid(1, 3, "a", "b", "c")},
		{"same delimiter, adjacent", "|", "|", "a||c", valid(1, 2, "a", "", "c")},
		{"same delimiter, third ignored", "|", "|", "a|b|c|d", valid(1, 3, "a", "b", "c|d")},
		{"same multi-char delimiter", "**", "**", "x**y**z", valid(1, 4, "x", "y", "z")},
		{"same delimiter, single occurrence", "|", "|", "a|b", BalancedResult{}},
		{"same delimiter, none", "|", "|", "abc", BalancedResult{}},
		{"multi-char", "<<", ">>", "x<<y>>z", valid(1, 4, "x", "y", "z")},
		{"multi-char adjacent", "<<", ">>", "<<>>", valid(0, 2, "", "", "")},
		{"multi-char nested", "<<", ">>", "x<<a<<b>>c>>z", valid(1, 10, "x", "a<<b>>c", "z")},
		{"multi-char unclosed", "<<", ">>", "x<<y>z", BalancedResult{}},
		{"multi-char only close", "<<", ">>", "x>>y", BalancedResult{}},
		{"multi-char extra close", "{{", "}}", "{{}}}}", valid(0, 2, "", "", "}}")},
		{"close before open", "{", "}", "}{", BalancedResult{}},
		{"unclosed", "{", "}", "{a", BalancedResult{}},
		{"only close", "{", "}", "a}", BalancedResult{}},
		{"extra open", "{", "}", "{{a}", valid(1, 3, "{", "a", "")},
		{"extra close", "{", "}", "{a}}", valid(0, 2, "", "a", "}")},
		{"unbalanced nested", "{", "}", "{a{b}", valid(2, 4, "{a", "b", "")},
		{"adjacent", "{", "}", "{}", valid(0, 1, "", "", "")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutils.Equal(t, tt.want, Range(tt.a, tt.b, tt.str), "Range")
			testutils.Equal(t, tt.want, Balanced(tt.a, tt.b, tt.str), "Balanced")
		})
	}
}

// Must never panic, whatever the delimiters.
func TestBalancedNoPanic(t *testing.T) {
	delims := []string{"", "|", "{", "}", "<<", ">>", "a"}
	strs := []string{"", "|", "||", "a|b|c", "{}", "}{", "<<>>", "<<<>>", "aaa", "{{{}"}
	for _, a := range delims {
		for _, b := range delims {
			for _, s := range strs {
				r := Range(a, b, s)
				if r.Valid {
					testutils.Assert(t, r.Start >= 0 && r.End <= len(s) && r.Start <= r.End,
						"Range(%q, %q, %q) = %+v: indexes out of range", a, b, s, r)
					testutils.Equal(t, s, r.Pre+a+r.Body+b+r.Post, "reassembled")
				}
			}
		}
	}
}
