package testutils

import "testing"

func TestUncomparableDynamicValues(t *testing.T) {
	a, b := any([]int{1}), any([]int{1})

	t.Run("Equal", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, Equal(r, a, b), "uncomparable type []int", "EqualAny")
	})
	t.Run("NotEqual", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, NotEqual(r, a, b), "uncomparable type []int", "EqualAny")
	})
	t.Run("Contains", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, Contains(r, []any{[]int{1}}, b), "uncomparable type []int")
	})
	t.Run("ContainsExact", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, ContainsExact(r, []any{[]int{1}}, b), "uncomparable type []int")
	})
	t.Run("ContainsSlice", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, ContainsSlice(r, []any{[]int{1}}, b), "uncomparable type []int")
	})
	t.Run("ContainsMapKey", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, Contains(r, map[any]any{1: 1}, b), "uncomparable type []int")
	})
	t.Run("ContainsValue", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, ContainsValue(r, map[int]any{1: []int{1}}, b), "uncomparable type []int")
	})
	t.Run("ContainsValue uncomparable map value, comparable search", func(t *testing.T) {
		r := &recorder{}
		expectPass(t, r, ContainsValue(r, map[int]any{1: []int{1}, 2: 5}, any(5)))
	})
	t.Run("comparable still works", func(t *testing.T) {
		r := &recorder{}
		expectPass(t, r, Equal(r, any(1), any(1)))
		expectPass(t, r, NotEqual(r, any(1), any(2)))
		expectPass(t, r, Contains(r, []any{[]int{1}, 2}, any(2)))
	})
}
