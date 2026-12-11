// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package testutils

import "testing"

type namedSlice []string
type namedMap map[string]any

func TestContainsNamedContainers(t *testing.T) {
	tests := []struct {
		name string
		fn   func(r *recorder) bool
		ok   bool
		msgs []string
	}{
		{"Contains named slice present", func(r *recorder) bool { return Contains(r, namedSlice{"a"}, "a") }, true, nil},
		{"Contains named slice absent", func(r *recorder) bool { return Contains(r, namedSlice{"a"}, "z") }, false, []string{"Slice does not contain item", "item: z"}},
		{"Contains named slice empty", func(r *recorder) bool { return Contains(r, namedSlice{}, "z") }, false, []string{"Slice is empty"}},
		{"Contains named map present", func(r *recorder) bool { return Contains(r, namedMap{"a": 1}, "a") }, true, nil},
		{"Contains named map absent", func(r *recorder) bool { return Contains(r, namedMap{"a": 1}, "z") }, false, []string{"Map does not contain key", "key: z"}},
		{"ContainsExact named slice present", func(r *recorder) bool { return ContainsExact(r, namedSlice{"a"}, "a") }, true, nil},
		{"ContainsExact named slice absent", func(r *recorder) bool { return ContainsExact(r, namedSlice{"a"}, "z") }, false, []string{"Slice does not contain item"}},
		{"ContainsExact named map present", func(r *recorder) bool { return ContainsExact(r, namedMap{"a": 1}, "a") }, true, nil},
		{"ContainsExact named map absent", func(r *recorder) bool { return ContainsExact(r, namedMap{"a": 1}, "z") }, false, []string{"Map does not contain key"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &recorder{}
			got := tt.fn(r)
			if tt.ok {
				expectPass(t, r, got)
			} else {
				expectFail(t, r, got, tt.msgs...)
			}
		})
	}
}

func TestContainsNilInterfaceItem(t *testing.T) {
	r := &recorder{}
	got := Contains(r, map[any]any{nil: 1}, any(nil))
	expectPass(t, r, got)
	r = &recorder{}
	got = Contains(r, []any{nil}, any(nil))
	expectPass(t, r, got)
}
