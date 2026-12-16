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

type ifaceStruct struct{ A any }

type nestedIface struct {
	N int
	S ifaceStruct
}

func TestUncomparableInterfaceFields(t *testing.T) {
	fn := func() {}
	cases := []struct {
		name string
		typ  string
		a, b any
	}{
		{"struct slice", "testutils.ifaceStruct", ifaceStruct{[]int{1}}, ifaceStruct{[]int{1}}},
		{"struct map", "testutils.ifaceStruct", ifaceStruct{map[string]int{"a": 1}}, ifaceStruct{map[string]int{"a": 1}}},
		{"struct func", "testutils.ifaceStruct", ifaceStruct{fn}, ifaceStruct{fn}},
		{"nested struct", "testutils.nestedIface", nestedIface{1, ifaceStruct{[]int{1}}}, nestedIface{1, ifaceStruct{[]int{1}}}},
		{"array slice", "[1]interface {}", [1]any{[]int{1}}, [1]any{[]int{1}}},
		{"array map", "[2]interface {}", [2]any{1, map[int]int{}}, [2]any{1, map[int]int{}}},
		{"array func", "[1]interface {}", [1]any{fn}, [1]any{fn}},
		{"interface in interface", "testutils.ifaceStruct", ifaceStruct{ifaceStruct{[]int{1}}}, ifaceStruct{ifaceStruct{[]int{1}}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := &recorder{}
			expectFail(t, r, Equal(r, c.a, c.b), "uncomparable type "+c.typ, "EqualAny")
			r = &recorder{}
			expectFail(t, r, NotEqual(r, c.a, c.b), "uncomparable type "+c.typ, "EqualAny")
			r = &recorder{}
			expectFail(t, r, Contains(r, []any{c.a}, c.b), "uncomparable type "+c.typ)
			r = &recorder{}
			expectFail(t, r, ContainsExact(r, []any{c.a}, c.b), "uncomparable type "+c.typ)
		})
	}

	t.Run("typed contains", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, Contains(r, []ifaceStruct{{1}}, ifaceStruct{[]int{1}}), "uncomparable type testutils.ifaceStruct")
		r = &recorder{}
		expectFail(t, r, Contains(r, [][1]any{{1}}, [1]any{[]int{1}}), "uncomparable type [1]interface {}")
	})
}

func TestComparableInterfaceFields(t *testing.T) {
	t.Run("struct", func(t *testing.T) {
		r := &recorder{}
		expectPass(t, r, Equal(r, ifaceStruct{1}, ifaceStruct{1}))
		expectPass(t, r, Equal(r, ifaceStruct{}, ifaceStruct{}))
		expectPass(t, r, NotEqual(r, ifaceStruct{1}, ifaceStruct{2}))
		expectPass(t, r, Contains(r, []ifaceStruct{{1}, {"x"}}, ifaceStruct{"x"}))
		expectPass(t, r, ContainsExact(r, []ifaceStruct{{1}, {"x"}}, ifaceStruct{1}))
	})
	t.Run("nested struct", func(t *testing.T) {
		r := &recorder{}
		expectPass(t, r, Equal(r, nestedIface{1, ifaceStruct{"a"}}, nestedIface{1, ifaceStruct{"a"}}))
		expectPass(t, r, NotEqual(r, nestedIface{1, ifaceStruct{"a"}}, nestedIface{1, ifaceStruct{"b"}}))
	})
	t.Run("array", func(t *testing.T) {
		r := &recorder{}
		expectPass(t, r, Equal(r, [2]any{1, "a"}, [2]any{1, "a"}))
		expectPass(t, r, NotEqual(r, [2]any{1, "a"}, [2]any{1, "b"}))
		expectPass(t, r, Contains(r, [][1]any{{1}, {2}}, [1]any{2}))
	})
	t.Run("different values fail normally", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, Equal(r, ifaceStruct{1}, ifaceStruct{2}), "Not equal")
	})
}
