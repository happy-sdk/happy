package testutils

import (
	"math"
	"strings"
	"testing"
)

func TestMapKeysInMessage(t *testing.T) {
	r := &recorder{}
	ContainsExact(r, map[string]any{"a": 1}, "b")
	expectFail(t, r, false, "map keys: [a]", "key: b")

	for i := 0; i < 50; i++ {
		r := &recorder{}
		Contains(r, map[string]any{"c": 1, "a": 1, "b": 1, "d": 1}, "z")
		expectFail(t, r, false, "map keys: [a b c d]")
	}
}

type keyStruct struct{ A, B int }

func TestMapKeysOrderPerType(t *testing.T) {
	// Each map is built with more keys than a single bucket so that random
	// iteration order would show up; the exact message is compared.
	cases := []struct {
		name string
		run  func(r *recorder) bool
		keys string
	}{
		{"int", func(r *recorder) bool {
			return Contains(r, map[int]any{10: 1, -3: 1, 2: 1, 100: 1, 0: 1, 7: 1, 55: 1, -20: 1, 9: 1}, 12345)
		}, "[-20 -3 0 2 7 9 10 55 100]"},
		{"int8", func(r *recorder) bool {
			return Contains(r, map[int8]any{5: 1, -1: 1, 3: 1, 4: 1, 1: 1, 2: 1, 9: 1, -9: 1, 8: 1}, int8(100))
		}, "[-9 -1 1 2 3 4 5 8 9]"},
		{"uint", func(r *recorder) bool {
			return Contains(r, map[uint]any{10: 1, 3: 1, 2: 1, 100: 1, 0: 1, 7: 1, 55: 1, 20: 1, 9: 1}, uint(12345))
		}, "[0 2 3 7 9 10 20 55 100]"},
		{"uint64 above int64", func(r *recorder) bool {
			return Contains(r, map[uint64]any{1 << 63: 1, 1: 1, 1<<64 - 1: 1, 5: 1, 6: 1, 7: 1, 8: 1, 9: 1, 10: 1}, uint64(12345))
		}, "[1 5 6 7 8 9 10 9223372036854775808 18446744073709551615]"},
		{"float", func(r *recorder) bool {
			return Contains(r, map[float64]any{2.5: 1, -1.5: 1, 0: 1, 10.25: 1, 1.5: 1, 3: 1, 4: 1, -7: 1, 8: 1}, float64(99.5))
		}, "[-7 -1.5 0 1.5 2.5 3 4 8 10.25]"},
		{"string", func(r *recorder) bool {
			return Contains(r, map[string]any{"d": 1, "b": 1, "a": 1, "c": 1, "B": 1, "aa": 1, "e": 1, "f": 1, "g": 1}, "zz")
		}, "[B a aa b c d e f g]"},
		{"mixed", func(r *recorder) bool {
			return Contains(r, map[any]any{"b": 1, 2: 1, "a": 1, 1: 1, 1.5: 1, 3: 1, "c": 1, 4: 1, 5: 1}, any("zz"))
		}, "[1 1.5 2 3 4 5 a b c]"},
		{"struct", func(r *recorder) bool {
			return Contains(r, map[keyStruct]any{{2, 1}: 1, {1, 2}: 1, {1, 1}: 1, {3, 0}: 1, {0, 9}: 1, {4, 4}: 1, {5, 5}: 1, {6, 6}: 1, {7, 7}: 1}, keyStruct{9, 9})
		}, "[{0 9} {1 1} {1 2} {2 1} {3 0} {4 4} {5 5} {6 6} {7 7}]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for i := 0; i < 20; i++ {
				r := &recorder{}
				expectFail(t, r, c.run(r))
				if !strings.Contains(r.msg(), "map keys: "+c.keys+"\n") {
					t.Fatalf("keys not in fixed order, want %s; message:\n%s", c.keys, r.msg())
				}
			}
		})
	}

	t.Run("ContainsExact", func(t *testing.T) {
		for i := 0; i < 20; i++ {
			r := &recorder{}
			expectFail(t, r, ContainsExact(r, map[int]any{9: 1, 1: 1, 8: 1, 2: 1, 7: 1, 3: 1, 6: 1, 4: 1, 5: 1, 10: 1}, 0))
			if !strings.Contains(r.msg(), "map keys: [1 2 3 4 5 6 7 8 9 10]\n") {
				t.Fatalf("keys not sorted; message:\n%s", r.msg())
			}
		}
	})

	t.Run("NaN keys", func(t *testing.T) {
		// NaN != NaN, so a map can hold several; they compare equal for sorting.
		r := &recorder{}
		m := map[float64]any{math.NaN(): 1, math.NaN(): 2, 1: 3}
		expectFail(t, r, Contains(r, m, float64(5)))
		if !strings.Contains(r.msg(), "map keys: [") || strings.Count(r.msg(), "NaN") != 2 || !strings.Contains(r.msg(), "1") {
			t.Fatalf("unexpected message:\n%s", r.msg())
		}
	})
}
