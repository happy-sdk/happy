package testutils

import "testing"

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
