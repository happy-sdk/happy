// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package settings

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/happy-sdk/happy/pkg/vars"
)

// ErrTree is wrapped by every error about a value tree.
var ErrTree = fmt.Errorf("%w: value tree", Error)

// maxTreeDepth bounds nesting so cyclic input is rejected, not followed.
const maxTreeDepth = 100

// Tree is a normalized value: a scalar (string, bool, int, uint, float), a
// list of values or an object with named fields in a stable order. The zero
// Tree is invalid (KindInvalid). A Tree owns its data: constructors copy their
// input and accessors return copies, so nothing is aliased.
//
// Normal form: every signed integer is KindInt, every unsigned integer that
// fits in int64 is KindInt too and only larger ones are KindUint; floats are
// float64 and always finite. Map input becomes an object with fields sorted by
// key; JSON input keeps the document order.
type Tree struct {
	kind   Kind
	str    string
	b      bool
	i      int64
	u      uint64
	f      float64
	list   []Tree
	fields []Field
}

// Field is a named member of an object Tree.
type Field struct {
	Key   string
	Value Tree
}

// TreeString returns a string Tree.
func TreeString(s string) Tree { return Tree{kind: KindString, str: s} }

// TreeBool returns a bool Tree.
func TreeBool(b bool) Tree { return Tree{kind: KindBool, b: b} }

// TreeInt returns an int Tree.
func TreeInt(i int64) Tree { return Tree{kind: KindInt, i: i} }

// TreeUint returns an integer Tree; values above MaxInt64 are KindUint.
func TreeUint(u uint64) Tree {
	if u <= math.MaxInt64 {
		return Tree{kind: KindInt, i: int64(u)}
	}
	return Tree{kind: KindUint, u: u}
}

// TreeFloat returns a float Tree. NaN and infinities are rejected.
func TreeFloat(f float64) (Tree, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return Tree{}, fmt.Errorf("%w: float %v is not finite", ErrTree, f)
	}
	return Tree{kind: Kind(vars.KindFloat64), f: f}, nil
}

// TreeList returns a list Tree holding copies of items.
func TreeList(items ...Tree) Tree {
	l := make([]Tree, len(items))
	for i, it := range items {
		l[i] = it.Clone()
	}
	return Tree{kind: KindList, list: l}
}

// TreeObject returns an object Tree with fields in the given order. Empty or
// duplicate keys and invalid values are errors naming the key.
func TreeObject(fields ...Field) (Tree, error) {
	seen := make(map[string]struct{}, len(fields))
	out := make([]Field, len(fields))
	for i, f := range fields {
		if f.Key == "" {
			return Tree{}, fmt.Errorf("%w: object field %d has an empty key", ErrTree, i)
		}
		if _, dup := seen[f.Key]; dup {
			return Tree{}, fmt.Errorf("%w: duplicate key %q", ErrTree, f.Key)
		}
		seen[f.Key] = struct{}{}
		if f.Value.kind == KindInvalid {
			return Tree{}, fmt.Errorf("%w: key %q has an invalid value", ErrTree, f.Key)
		}
		out[i] = Field{Key: f.Key, Value: f.Value.Clone()}
	}
	return Tree{kind: KindObject, fields: out}, nil
}

// NewTree converts v to a Tree. It accepts Tree, string, bool, all Go integer
// and float types (and types derived from them), []any, []string,
// map[string]any, map[string]string and map[any]any with string keys.
// Anything else, nil, non-string map keys and non-finite floats are errors
// that name the path and the type that was wrong.
func NewTree(v any) (Tree, error) {
	return newTree(v, "", 0)
}

func treePath(path string) string {
	if path == "" {
		return "value"
	}
	return "key " + strconv.Quote(path)
}

func joinPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func newTree(v any, path string, depth int) (Tree, error) {
	if depth > maxTreeDepth {
		return Tree{}, fmt.Errorf("%w: %s: nesting deeper than %d", ErrTree, treePath(path), maxTreeDepth)
	}
	switch x := v.(type) {
	case nil:
		return Tree{}, fmt.Errorf("%w: %s: nil is not a valid value", ErrTree, treePath(path))
	case Tree:
		if x.kind == KindInvalid {
			return Tree{}, fmt.Errorf("%w: %s: invalid Tree", ErrTree, treePath(path))
		}
		return x.Clone(), nil
	case string:
		return TreeString(x), nil
	case bool:
		return TreeBool(x), nil
	case []string:
		l := make([]Tree, len(x))
		for i, s := range x {
			l[i] = TreeString(s)
		}
		return Tree{kind: KindList, list: l}, nil
	case []any:
		l := make([]Tree, len(x))
		for i, e := range x {
			t, err := newTree(e, path+"["+strconv.Itoa(i)+"]", depth+1)
			if err != nil {
				return Tree{}, err
			}
			l[i] = t
		}
		return Tree{kind: KindList, list: l}, nil
	case map[string]any:
		return treeFromMap(x, path, depth)
	case map[string]string:
		m := make(map[string]any, len(x))
		for k, s := range x {
			m[k] = s
		}
		return treeFromMap(m, path, depth)
	case map[any]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			ks, ok := k.(string)
			if !ok {
				return Tree{}, fmt.Errorf("%w: %s: map key %v has type %T, want string", ErrTree, treePath(path), k, k)
			}
			m[ks] = e
		}
		return treeFromMap(m, path, depth)
	}
	// Types derived from the basic ones, e.g. settings.String or time.Duration.
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.String:
		return TreeString(rv.String()), nil
	case reflect.Bool:
		return TreeBool(rv.Bool()), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return TreeInt(rv.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return TreeUint(rv.Uint()), nil
	case reflect.Float32:
		f, err := strconv.ParseFloat(strconv.FormatFloat(rv.Float(), 'g', -1, 32), 64)
		if err != nil {
			return Tree{}, fmt.Errorf("%w: %s: %w", ErrTree, treePath(path), err)
		}
		return floatAt(f, path)
	case reflect.Float64:
		return floatAt(rv.Float(), path)
	}
	return Tree{}, fmt.Errorf("%w: %s: unsupported type %T", ErrTree, treePath(path), v)
}

func floatAt(f float64, path string) (Tree, error) {
	t, err := TreeFloat(f)
	if err != nil {
		return Tree{}, fmt.Errorf("%s: %w", treePath(path), err)
	}
	return t, nil
}

func treeFromMap(m map[string]any, path string, depth int) (Tree, error) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fields := make([]Field, 0, len(keys))
	for _, k := range keys {
		if k == "" {
			return Tree{}, fmt.Errorf("%w: %s: empty key", ErrTree, treePath(path))
		}
		t, err := newTree(m[k], joinPath(path, k), depth+1)
		if err != nil {
			return Tree{}, err
		}
		fields = append(fields, Field{Key: k, Value: t})
	}
	return Tree{kind: KindObject, fields: fields}, nil
}

// Kind returns KindString, KindBool, KindInt, KindUint, KindList or
// KindObject; floats report the kind of float64; the zero Tree KindInvalid.
func (t Tree) Kind() Kind { return t.kind }

// IsScalar reports whether t is a string, bool, number.
func (t Tree) IsScalar() bool {
	return t.kind != KindInvalid && t.kind != KindList && t.kind != KindObject
}

// StringValue returns the string of a string Tree.
func (t Tree) StringValue() (string, bool) { return t.str, t.kind == KindString }

// BoolValue returns the bool of a bool Tree.
func (t Tree) BoolValue() (bool, bool) { return t.b, t.kind == KindBool }

// IntValue returns the integer of a KindInt Tree.
func (t Tree) IntValue() (int64, bool) { return t.i, t.kind == KindInt }

// UintValue returns the integer of a Tree as unsigned if it is not negative.
func (t Tree) UintValue() (uint64, bool) {
	switch t.kind {
	case KindUint:
		return t.u, true
	case KindInt:
		if t.i >= 0 {
			return uint64(t.i), true
		}
	}
	return 0, false
}

// FloatValue returns the number of a Tree as float64.
func (t Tree) FloatValue() (float64, bool) {
	switch t.kind {
	case Kind(vars.KindFloat64):
		return t.f, true
	case KindInt:
		return float64(t.i), true
	case KindUint:
		return float64(t.u), true
	}
	return 0, false
}

// Len returns the number of items of a list or fields of an object, else 0.
func (t Tree) Len() int {
	switch t.kind {
	case KindList:
		return len(t.list)
	case KindObject:
		return len(t.fields)
	}
	return 0
}

// Items returns a copy of the items of a list Tree; nil for other kinds.
func (t Tree) Items() []Tree {
	if t.kind != KindList {
		return nil
	}
	out := make([]Tree, len(t.list))
	for i, it := range t.list {
		out[i] = it.Clone()
	}
	return out
}

// Fields returns a copy of the fields of an object Tree in order; nil for
// other kinds.
func (t Tree) Fields() []Field {
	if t.kind != KindObject {
		return nil
	}
	out := make([]Field, len(t.fields))
	for i, f := range t.fields {
		out[i] = Field{Key: f.Key, Value: f.Value.Clone()}
	}
	return out
}

// Get returns a copy of the field key of an object Tree.
func (t Tree) Get(key string) (Tree, bool) {
	if t.kind != KindObject {
		return Tree{}, false
	}
	for _, f := range t.fields {
		if f.Key == key {
			return f.Value.Clone(), true
		}
	}
	return Tree{}, false
}

// Clone returns a deep copy of t that shares no memory with it.
func (t Tree) Clone() Tree {
	c := t
	if t.list != nil {
		c.list = make([]Tree, len(t.list))
		for i, it := range t.list {
			c.list[i] = it.Clone()
		}
	}
	if t.fields != nil {
		c.fields = make([]Field, len(t.fields))
		for i, f := range t.fields {
			c.fields[i] = Field{Key: f.Key, Value: f.Value.Clone()}
		}
	}
	return c
}

// Equal reports whether a and b hold the same value. Lists are compared in
// order, objects by field regardless of field order.
func (t Tree) Equal(o Tree) bool {
	if t.kind != o.kind {
		return false
	}
	switch t.kind {
	case KindString:
		return t.str == o.str
	case KindBool:
		return t.b == o.b
	case KindInt:
		return t.i == o.i
	case KindUint:
		return t.u == o.u
	case KindList:
		return slices.EqualFunc(t.list, o.list, Tree.Equal)
	case KindObject:
		if len(t.fields) != len(o.fields) {
			return false
		}
		for _, f := range t.fields {
			ov, ok := o.Get(f.Key)
			if !ok || !f.Value.Equal(ov) {
				return false
			}
		}
		return true
	case Kind(vars.KindFloat64):
		return t.f == o.f
	}
	return true // both invalid
}

// String returns the canonical JSON encoding, or "<invalid>".
func (t Tree) String() string {
	b, err := t.MarshalJSON()
	if err != nil {
		return "<invalid>"
	}
	return string(b)
}

// MarshalJSON returns the canonical JSON encoding: compact, object fields in
// their stored order, floats always written with a fraction or exponent so
// they decode as floats again.
func (t Tree) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	enc := jsontext.NewEncoder(&buf)
	if err := t.encode(enc); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func (t Tree) encode(enc *jsontext.Encoder) error {
	switch t.kind {
	case KindString:
		return enc.WriteToken(jsontext.String(t.str))
	case KindBool:
		return enc.WriteToken(jsontext.Bool(t.b))
	case KindInt:
		return enc.WriteToken(jsontext.Int(t.i))
	case KindUint:
		return enc.WriteToken(jsontext.Uint(t.u))
	case Kind(vars.KindFloat64):
		if math.IsNaN(t.f) || math.IsInf(t.f, 0) {
			return fmt.Errorf("%w: float %v is not finite", ErrTree, t.f)
		}
		s := strconv.FormatFloat(t.f, 'g', -1, 64)
		if !strings.ContainsAny(s, ".eE") {
			s += ".0"
		}
		return enc.WriteValue(jsontext.Value(s))
	case KindList:
		if err := enc.WriteToken(jsontext.BeginArray); err != nil {
			return err
		}
		for _, it := range t.list {
			if err := it.encode(enc); err != nil {
				return err
			}
		}
		return enc.WriteToken(jsontext.EndArray)
	case KindObject:
		if err := enc.WriteToken(jsontext.BeginObject); err != nil {
			return err
		}
		for _, f := range t.fields {
			if err := enc.WriteToken(jsontext.String(f.Key)); err != nil {
				return err
			}
			if err := f.Value.encode(enc); err != nil {
				return err
			}
		}
		return enc.WriteToken(jsontext.EndObject)
	}
	return fmt.Errorf("%w: cannot encode an invalid value", ErrTree)
}

// UnmarshalJSON decodes JSON into t. null is an error; integers decode as
// KindInt (KindUint above MaxInt64), numbers with a fraction or exponent as
// floats; duplicate keys are errors. On error t is left unchanged.
func (t *Tree) UnmarshalJSON(b []byte) error {
	dec := jsontext.NewDecoder(bytes.NewReader(b))
	out, err := decodeTree(dec, "", 0)
	if err != nil {
		return err
	}
	if _, err := dec.ReadToken(); err == nil {
		return fmt.Errorf("%w: unexpected data after the value", ErrTree)
	} else if !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: %w", ErrTree, err)
	}
	*t = out
	return nil
}

func decodeTree(dec *jsontext.Decoder, path string, depth int) (Tree, error) {
	if depth > maxTreeDepth {
		return Tree{}, fmt.Errorf("%w: %s: nesting deeper than %d", ErrTree, treePath(path), maxTreeDepth)
	}
	tok, err := dec.ReadToken()
	if err != nil {
		return Tree{}, fmt.Errorf("%w: %w", ErrTree, err)
	}
	switch tok.Kind() {
	case 'n':
		return Tree{}, fmt.Errorf("%w: %s: null is not a valid value", ErrTree, treePath(path))
	case 't', 'f':
		return TreeBool(tok.Bool()), nil
	case '"':
		return TreeString(tok.String()), nil
	case '0':
		return decodeNumber(tok.String(), path)
	case '[':
		l := []Tree{}
		for dec.PeekKind() != ']' {
			it, err := decodeTree(dec, path+"["+strconv.Itoa(len(l))+"]", depth+1)
			if err != nil {
				return Tree{}, err
			}
			l = append(l, it)
		}
		if _, err := dec.ReadToken(); err != nil {
			return Tree{}, fmt.Errorf("%w: %w", ErrTree, err)
		}
		return Tree{kind: KindList, list: l}, nil
	case '{':
		fields := []Field{}
		for dec.PeekKind() != '}' {
			kt, err := dec.ReadToken()
			if err != nil {
				return Tree{}, fmt.Errorf("%w: %w", ErrTree, err)
			}
			key := kt.String()
			if key == "" {
				return Tree{}, fmt.Errorf("%w: %s: empty key", ErrTree, treePath(path))
			}
			v, err := decodeTree(dec, joinPath(path, key), depth+1)
			if err != nil {
				return Tree{}, err
			}
			fields = append(fields, Field{Key: key, Value: v})
		}
		if _, err := dec.ReadToken(); err != nil {
			return Tree{}, fmt.Errorf("%w: %w", ErrTree, err)
		}
		return Tree{kind: KindObject, fields: fields}, nil
	}
	return Tree{}, fmt.Errorf("%w: %s: unexpected JSON token", ErrTree, treePath(path))
}

func decodeNumber(s, path string) (Tree, error) {
	if !strings.ContainsAny(s, ".eE") {
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return TreeInt(i), nil
		}
		if u, err := strconv.ParseUint(s, 10, 64); err == nil {
			return TreeUint(u), nil
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return Tree{}, fmt.Errorf("%w: %s: number %s: %w", ErrTree, treePath(path), s, err)
	}
	return floatAt(f, path)
}
