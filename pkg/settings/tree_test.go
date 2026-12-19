// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package settings

import (
	"encoding/json/v2"
	"math"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
)

func mustTree(t *testing.T, v any) Tree {
	t.Helper()
	tr, err := NewTree(v)
	if !testutils.NoError(t, err, "NewTree(%#v)", v) {
		t.FailNow()
	}
	return tr
}

func TestTreeKinds(t *testing.T) {
	testutils.Equal(t, "list", KindList.String())
	testutils.Equal(t, "object", KindObject.String())
	testutils.Assert(t, KindList > Kind(vars.KindByteSlice), "KindList collides with vars kinds")
	testutils.Assert(t, KindObject > Kind(vars.KindByteSlice), "KindObject collides with vars kinds")
	testutils.NotEqual(t, KindList, KindObject)
}

func TestNewTreeScalars(t *testing.T) {
	tests := []struct {
		in   any
		kind Kind
		json string
	}{
		{"x", KindString, `"x"`},
		{true, KindBool, `true`},
		{int8(-3), KindInt, `-3`},
		{int64(7), KindInt, `7`},
		{uint8(9), KindInt, `9`},
		{uint64(math.MaxUint64), KindUint, `18446744073709551615`},
		{float32(1.5), Kind(vars.KindFloat64), `1.5`},
		{float64(2), Kind(vars.KindFloat64), `2.0`},
		{String("named"), KindString, `"named"`},
		{Duration(5), KindInt, `5`},
	}
	for _, tt := range tests {
		tr := mustTree(t, tt.in)
		testutils.Equal(t, tt.kind, tr.Kind())
		testutils.Equal(t, tt.json, tr.String())
		testutils.Assert(t, tr.IsScalar())
	}
	f, ok := mustTree(t, float32(0.1)).FloatValue()
	testutils.Assert(t, ok)
	testutils.Equal(t, 0.1, f)
}

func TestNewTreeStructured(t *testing.T) {
	tr := mustTree(t, map[string]any{
		"b": []any{"a", 1, 2.5, map[any]any{"k": true}},
		"a": []string{"x"},
	})
	testutils.Equal(t, KindObject, tr.Kind())
	testutils.Equal(t, `{"a":["x"],"b":["a",1,2.5,{"k":true}]}`, tr.String())
	fields := tr.Fields()
	testutils.Equal(t, "a", fields[0].Key)
	testutils.Equal(t, "b", fields[1].Key)
	b, ok := tr.Get("b")
	testutils.Assert(t, ok)
	testutils.Equal(t, KindList, b.Kind())
	testutils.Equal(t, 4, b.Len())
	_, ok = tr.Get("zz")
	testutils.Assert(t, !ok)

	obj, err := TreeObject(Field{"z", TreeInt(1)}, Field{"a", TreeString("s")})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, `{"z":1,"a":"s"}`, obj.String(), "explicit order is kept")
}

func TestNewTreeRejects(t *testing.T) {
	type custom struct{}
	tests := []struct {
		name string
		in   any
		want []string
	}{
		{"nil", nil, []string{"nil"}},
		{"struct", custom{}, []string{"unsupported type", "settings.custom"}},
		{"nested path", map[string]any{"a": []any{"ok", make(chan int)}}, []string{`"a[1]"`, "chan int"}},
		{"nil in map", map[string]any{"deps": map[string]any{"x": nil}}, []string{`"deps.x"`, "nil"}},
		{"int key", map[any]any{"a": map[any]any{1: "x"}}, []string{`"a"`, "int", "want string"}},
		{"nan", math.NaN(), []string{"not finite"}},
		{"inf in list", []any{math.Inf(1)}, []string{`"[0]"`, "not finite"}},
		{"empty key", map[string]any{"": 1}, []string{"empty key"}},
		{"invalid tree", Tree{}, []string{"invalid Tree"}},
	}
	for _, tt := range tests {
		_, err := NewTree(tt.in)
		if !testutils.ErrorIs(t, err, ErrTree, tt.name) {
			continue
		}
		for _, w := range tt.want {
			testutils.ContainsString(t, err.Error(), w, tt.name)
		}
	}
}

func TestNewTreeCycle(t *testing.T) {
	m := map[string]any{}
	m["self"] = m
	_, err := NewTree(m)
	testutils.ErrorIs(t, err, ErrTree)
	testutils.ContainsString(t, err.Error(), "nesting")
}

func TestTreeObjectRejects(t *testing.T) {
	_, err := TreeObject(Field{"a", TreeInt(1)}, Field{"a", TreeInt(2)})
	testutils.ContainsString(t, err.Error(), `duplicate key "a"`)
	_, err = TreeObject(Field{"a", Tree{}})
	testutils.ContainsString(t, err.Error(), `key "a"`)
	_, err = TreeObject(Field{"", TreeInt(1)})
	testutils.Error(t, err)
	_, err = TreeFloat(math.Inf(-1))
	testutils.ErrorIs(t, err, ErrTree)
}

func TestTreeAccessors(t *testing.T) {
	s, ok := TreeString("x").StringValue()
	testutils.Assert(t, ok)
	testutils.Equal(t, "x", s)
	_, ok = TreeInt(1).StringValue()
	testutils.Assert(t, !ok)
	b, ok := TreeBool(true).BoolValue()
	testutils.Assert(t, ok)
	testutils.Assert(t, b)
	_, ok = TreeInt(1).BoolValue()
	testutils.Assert(t, !ok)
	i, ok := TreeInt(-4).IntValue()
	testutils.Assert(t, ok)
	testutils.Equal(t, int64(-4), i)
	_, ok = TreeInt(-4).UintValue()
	testutils.Assert(t, !ok)
	u, ok := TreeInt(4).UintValue()
	testutils.Assert(t, ok)
	testutils.Equal(t, uint64(4), u)
	u, ok = TreeUint(math.MaxUint64).UintValue()
	testutils.Assert(t, ok)
	testutils.Equal(t, uint64(math.MaxUint64), u)
	_, ok = TreeString("1").UintValue()
	testutils.Assert(t, !ok)
	f, ok := TreeInt(3).FloatValue()
	testutils.Assert(t, ok)
	testutils.Equal(t, 3.0, f)
	f, ok = TreeUint(math.MaxUint64).FloatValue()
	testutils.Assert(t, ok)
	testutils.Equal(t, float64(math.MaxUint64), f)
	_, ok = TreeString("1").FloatValue()
	testutils.Assert(t, !ok)
	testutils.Assert(t, TreeInt(1).IsScalar())
	testutils.Assert(t, !TreeList().IsScalar())
	testutils.Assert(t, !Tree{}.IsScalar())
	testutils.Equal(t, 0, TreeInt(1).Len())
	testutils.Equal(t, 0, len(TreeInt(1).Items()))
	testutils.Equal(t, 0, len(TreeInt(1).Fields()))
	_, ok = TreeInt(1).Get("a")
	testutils.Assert(t, !ok)
	testutils.Equal(t, "<invalid>", Tree{}.String())
}

func TestTreeCloneNoAliasing(t *testing.T) {
	src := map[string]any{"l": []any{"a", map[string]any{"k": "v"}}}
	tr := mustTree(t, src)
	// mutating the input does not change the tree
	src["l"].([]any)[0] = "changed"
	want := `{"l":["a",{"k":"v"}]}`
	testutils.Equal(t, want, tr.String())

	c := tr.Clone()
	testutils.Assert(t, tr.Equal(c))
	// mutating what accessors return does not change the tree
	l, _ := tr.Get("l")
	items := l.Items()
	items[0] = TreeString("x")
	fields := tr.Fields()
	fields[0].Key = "zz"
	inner, _ := l.Items()[1].Get("k")
	_ = inner
	testutils.Equal(t, want, tr.String())
	testutils.Equal(t, want, c.String())

	// mutating a clone does not change the original
	cf := c.fields
	cf[0].Value.list[0].str = "mutated"
	testutils.Equal(t, want, tr.String())

	// constructors copy their arguments
	item := TreeString("a")
	list := TreeList(item)
	list.list[0].str = "b"
	testutils.Equal(t, "a", item.str)
	obj, _ := TreeObject(Field{"k", list})
	list.list[0].str = "c"
	testutils.Equal(t, `{"k":["b"]}`, obj.String())
}

func TestTreeEqual(t *testing.T) {
	a := mustTree(t, map[string]any{"x": 1, "y": []any{"a", 2.5}})
	b, _ := TreeObject(Field{"y", mustTree(t, []any{"a", 2.5})}, Field{"x", TreeInt(1)})
	testutils.Assert(t, a.Equal(b), "object equality ignores field order")
	testutils.Assert(t, Tree{}.Equal(Tree{}))

	different := []Tree{
		mustTree(t, map[string]any{"x": 1}),
		mustTree(t, map[string]any{"x": 2, "y": []any{"a", 2.5}}),
		mustTree(t, map[string]any{"x": 1, "y": []any{"a"}}),
		mustTree(t, map[string]any{"x": 1, "z": []any{"a", 2.5}}),
		mustTree(t, "x"),
	}
	for _, d := range different {
		testutils.Assert(t, !a.Equal(d), d.String())
	}
	testutils.Assert(t, !(mustTree(t, []any{"a", "b"}).Equal(mustTree(t, []any{"b", "a"}))), "list order matters")
	testutils.Assert(t, !(TreeInt(1).Equal(mustTree(t, 1.0))), "int and float differ")
	testutils.Assert(t, TreeUint(5).Equal(TreeInt(5)), "normalized")
	testutils.Assert(t, !TreeUint(math.MaxUint64).Equal(TreeUint(math.MaxUint64-1)))
	testutils.Assert(t, TreeBool(true).Equal(TreeBool(true)))
	testutils.Assert(t, !TreeBool(true).Equal(TreeBool(false)))
	testutils.Assert(t, !TreeString("a").Equal(TreeString("b")))
	testutils.Assert(t, !mustTree(t, 1.5).Equal(mustTree(t, 2.5)))
}

func TestTreeJSONRoundTrip(t *testing.T) {
	docs := []string{
		`"s"`, `true`, `false`, `0`, `-12`, `18446744073709551615`, `1.5`, `2.0`, `1e+21`,
		`[]`, `{}`, `["a",1,2.5,true,{"k":[]}]`,
		`{"z":1,"a":{"m":["x","y"],"b":[{"id":"p","n":1},{"id":"q"}]}}`,
		`"quote \" and é"`,
	}
	for _, doc := range docs {
		var tr Tree
		if !testutils.NoError(t, json.Unmarshal([]byte(doc), &tr), doc) {
			continue
		}
		out, err := tr.MarshalJSON()
		if !testutils.NoError(t, err, doc) {
			continue
		}
		var back Tree
		testutils.NoError(t, back.UnmarshalJSON(out))
		testutils.Assert(t, tr.Equal(back), doc)
		testutils.Equal(t, string(out), back.String(), "canonical form is stable")
		viaV2, err := json.Marshal(tr)
		if testutils.NoError(t, err) {
			testutils.Equal(t, string(out), string(viaV2))
		}
	}
	var tr Tree
	testutils.NoError(t, tr.UnmarshalJSON([]byte(`{"z":1,"a":2}`)))
	testutils.Equal(t, `{"z":1,"a":2}`, tr.String(), "document order kept")
	var f Tree
	testutils.NoError(t, f.UnmarshalJSON([]byte(`2.0`)))
	testutils.Equal(t, Kind(vars.KindFloat64), f.Kind())
	var u Tree
	testutils.NoError(t, u.UnmarshalJSON([]byte(`18446744073709551615`)))
	testutils.Equal(t, KindUint, u.Kind())
}

func TestTreeJSONRejects(t *testing.T) {
	tests := []struct {
		doc  string
		want string
	}{
		{`null`, "null"},
		{`{"a":{"b":null}}`, `"a.b"`},
		{`[1,null]`, `"[1]"`},
		{`{"a":1,"a":2}`, "duplicate"},
		{`{"":1}`, "empty key"},
		{`1 2`, "after the value"},
		{`{"a":`, "value tree"},
		{``, "value tree"},
		{`1e999`, "number"},
	}
	for _, tt := range tests {
		keep := TreeString("keep")
		err := keep.UnmarshalJSON([]byte(tt.doc))
		if testutils.ErrorIs(t, err, ErrTree, tt.doc) {
			testutils.ContainsString(t, err.Error(), tt.want, tt.doc)
		}
		testutils.Equal(t, `"keep"`, keep.String(), "unchanged on error")
	}
	_, err := (Tree{}).MarshalJSON()
	testutils.ErrorIs(t, err, ErrTree)
	deep := ""
	for i := 0; i < maxTreeDepth+5; i++ {
		deep += "["
	}
	var tr Tree
	err = tr.UnmarshalJSON([]byte(deep))
	testutils.ErrorIs(t, err, ErrTree)
}
