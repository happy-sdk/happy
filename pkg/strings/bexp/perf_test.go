// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package bexp

import (
	"strings"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// A run of closed groups followed by commas and one unmatched closing brace
// must not make Parse rescan and rebuild the suffix once per group.
func TestParseManyGroupsBeforeStrayClose(t *testing.T) {
	want := func(n int) []string {
		res := []string{"a}x"}
		for i := 1; i < n; i++ {
			res = append(res, "{a}x")
		}
		return append(res, "")
	}

	for _, n := range []int{1, 2, 3, 6} {
		got := Parse(strings.Repeat("{a}x,", n) + "}")
		testutils.EqualAny(t, want(n), got, "n=%d", n)
	}

	const n = 5000
	done := make(chan []string, 1)
	go func() { done <- Parse(strings.Repeat("{a}x,", n) + "}") }()
	select {
	case got := <-done:
		testutils.EqualAny(t, want(n), got)
	case <-time.After(20 * time.Second):
		t.Fatal("Parse did not finish in time")
	}
}

func deepCommaGroups(n int) string {
	return strings.Repeat("{a,", n) + "b" + strings.Repeat("}", n)
}

// Nested comma groups must not make Parse spend seconds on a small result.
func TestParseDeeplyNestedCommaGroups(t *testing.T) {
	const n = 16000
	pattern := deepCommaGroups(n)
	done := make(chan []string, 1)
	go func() { done <- Parse(pattern) }()
	select {
	case got := <-done:
		// above the nesting limit the pattern is left unchanged
		testutils.EqualAny(t, []string{pattern}, got)
	case <-time.After(5 * time.Second):
		t.Fatal("Parse did not finish in time")
	}
}

func TestParseNestingDepthLimit(t *testing.T) {
	at := Parse(deepCommaGroups(maxNestingDepth))
	testutils.Equal(t, maxNestingDepth+1, len(at))
	testutils.Equal(t, "b", at[maxNestingDepth])

	over := deepCommaGroups(maxNestingDepth + 1)
	testutils.EqualAny(t, []string{over}, Parse(over))

	// escaped braces do not nest
	esc := strings.Repeat("\\{", maxNestingDepth+10) + "{a,b}"
	testutils.Equal(t, 2, len(Parse(esc)))
}
