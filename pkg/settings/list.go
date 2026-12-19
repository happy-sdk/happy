// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package settings

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/happy-sdk/happy/pkg/vars"
)

// MergeMode tells how two sources of a list of plain values merge.
type MergeMode uint8

const (
	// MergeReplace: the last source that sets the list wins whole. Default.
	MergeReplace MergeMode = iota
	// MergeUnion: values in source order, duplicates dropped.
	MergeUnion
)

// String returns the tag form of the mode.
func (m MergeMode) String() string {
	if m == MergeUnion {
		return "union"
	}
	return "replace"
}

// List is an ordered list of items of type T. T is either a struct whose
// fields are settings types (a list of objects, one field tagged id:"true")
// or a scalar settings type such as String (a list of plain values).
//
// The initial value of a List field is the default of the list. Its string
// form is the canonical JSON of its value tree; an empty list is "".
type List[T any] struct {
	items []T
}

// NewList returns a List holding a copy of items.
func NewList[T any](items ...T) List[T] {
	return List[T]{items: append([]T(nil), items...)}
}

// Items returns a copy of the items.
func (l List[T]) Items() []T { return append([]T(nil), l.items...) }

// Len returns the number of items.
func (l List[T]) Len() int { return len(l.items) }

// SettingKind returns KindList.
func (l List[T]) SettingKind() Kind { return KindList }

func (l List[T]) itemType() reflect.Type { return reflect.TypeFor[T]() }

// Tree returns the value of the list as a value tree.
func (l List[T]) Tree() (Tree, error) {
	is, err := buildItemSchema(reflect.TypeFor[T](), "list", nil)
	if err != nil {
		return Tree{}, err
	}
	return listToTree(is, reflect.ValueOf(l.items))
}

// String returns the canonical JSON of the list, or "" for an empty list.
func (l List[T]) String() string {
	if len(l.items) == 0 {
		return ""
	}
	t, err := l.Tree()
	if err != nil {
		return ""
	}
	return t.String()
}

// MarshalSetting returns the canonical JSON of the list.
func (l List[T]) MarshalSetting() ([]byte, error) {
	if len(l.items) == 0 {
		return nil, nil
	}
	t, err := l.Tree()
	if err != nil {
		return nil, err
	}
	return t.MarshalJSON()
}

// UnmarshalSetting replaces the items with those decoded from canonical JSON.
func (l *List[T]) UnmarshalSetting(data []byte) error {
	if len(data) == 0 {
		l.items = nil
		return nil
	}
	var t Tree
	if err := t.UnmarshalJSON(data); err != nil {
		return err
	}
	is, err := buildItemSchema(reflect.TypeFor[T](), "list", nil)
	if err != nil {
		return err
	}
	if err := is.validateList(t, "list"); err != nil {
		return err
	}
	var items []T
	rv := reflect.ValueOf(&items).Elem()
	if err := listFromTree(is, t, rv); err != nil {
		return err
	}
	l.items = items
	return nil
}

// listType is implemented by every List[T].
type listType interface{ itemType() reflect.Type }

var (
	listIface     = reflect.TypeFor[listType]()
	valueIface    = reflect.TypeFor[Value]()
	settingsIface = reflect.TypeFor[Settings]()
)

// ItemField describes one field of a list item.
type ItemField struct {
	Key        string
	Kind       Kind // scalar kind, KindList, or KindObject for a nested group
	ID         bool
	Default    string
	Desc       string
	Required   bool
	Secret     bool
	Mutability Mutability
	Merge      MergeMode
	// Item is the schema of the items of a nested list or of the fields of
	// a nested group; nil for scalars.
	Item *ItemSchema

	goName string
}

// ItemSchema describes the items of a list: either one scalar kind or an
// object of typed fields with one identifying field.
type ItemSchema struct {
	typ      reflect.Type
	scalar   bool
	kind     Kind
	fields   []ItemField
	idIndex  int
	isObject bool // fields of a group, no identity
}

// IsScalar reports whether items are plain values.
func (is *ItemSchema) IsScalar() bool { return is.scalar }

// Kind returns the scalar kind of items of a scalar list; KindObject otherwise.
func (is *ItemSchema) Kind() Kind {
	if is.scalar {
		return is.kind
	}
	return KindObject
}

// Fields returns a copy of the fields of an object item.
func (is *ItemSchema) Fields() []ItemField { return append([]ItemField(nil), is.fields...) }

// IDField returns the identifying field of an object item.
func (is *ItemSchema) IDField() (ItemField, bool) {
	if is.scalar || is.isObject || is.idIndex < 0 {
		return ItemField{}, false
	}
	return is.fields[is.idIndex], true
}

func (is *ItemSchema) field(key string) (ItemField, bool) {
	for _, f := range is.fields {
		if f.Key == key {
			return f, true
		}
	}
	return ItemField{}, false
}

func isListType(t reflect.Type) bool {
	return reflect.PointerTo(t).Implements(listIface)
}

func tagBool(tag reflect.StructTag, name string) bool {
	return tag.Get(name) == "true"
}

// parseMerge reads the merge tag. list reports whether the field is a list
// of plain values; the tag is an error anywhere else.
func parseMerge(tag reflect.StructTag, plainList bool) (MergeMode, error) {
	v, ok := tag.Lookup("merge")
	if !ok {
		return MergeReplace, nil
	}
	if !plainList {
		return 0, fmt.Errorf("merge:%q is only allowed on a list of plain values", v)
	}
	switch v {
	case "replace":
		return MergeReplace, nil
	case "union":
		return MergeUnion, nil
	}
	return 0, fmt.Errorf("merge:%q must be \"replace\" or \"union\"", v)
}

// buildItemSchema builds the schema of item type t. path names the list
// field for errors; stack holds the item and group types being built, to
// refuse an item type that contains a list of itself.
func buildItemSchema(t reflect.Type, path string, stack []reflect.Type) (*ItemSchema, error) {
	for _, s := range stack {
		if s == t {
			return nil, fmt.Errorf("item type %s contains a list of its own type", t)
		}
	}
	if reflect.PointerTo(t).Implements(valueIface) {
		if isListType(t) {
			return nil, fmt.Errorf("item type %s: a list of lists is not supported, wrap it in a struct", t)
		}
		return &ItemSchema{typ: t, scalar: true, kind: scalarKind(t), idIndex: -1}, nil
	}
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("item type %s must be a struct or a settings value type", t)
	}
	return buildObjectSchema(t, path, stack, true)
}

func scalarKind(t reflect.Type) Kind {
	m := reflect.New(t).MethodByName("SettingKind")
	if !m.IsValid() {
		return KindString
	}
	k, _ := m.Call(nil)[0].Interface().(Kind)
	return k
}

// buildObjectSchema reads the fields of struct t. withID demands exactly one
// identifying field (items); nested groups have none.
func buildObjectSchema(t reflect.Type, path string, stack []reflect.Type, withID bool) (*ItemSchema, error) {
	stack = append(stack[:len(stack):len(stack)], t)
	is := &ItemSchema{typ: t, idIndex: -1, isObject: !withID}
	seen := map[string]bool{}
	for i := range t.NumField() {
		sf := t.Field(i)
		if sf.Anonymous || !sf.IsExported() {
			continue
		}
		f := ItemField{goName: sf.Name}
		f.Key, _, _ = strings.Cut(sf.Tag.Get("key"), ",")
		if f.Key == "" {
			f.Key = toUndersCoreSeparated(sf.Name)
		}
		fpath := path + "." + f.Key
		if seen[f.Key] {
			return nil, fmt.Errorf("%s: item type %s has the key %q twice", path, t, f.Key)
		}
		seen[f.Key] = true
		f.ID = tagBool(sf.Tag, "id")
		f.Desc = sf.Tag.Get("desc")
		f.Secret = tagBool(sf.Tag, "secret")
		if req, ok := sf.Tag.Lookup("required"); ok {
			f.Required = req == "" || req == "true"
		}
		switch sf.Tag.Get("mutation") {
		case "once":
			f.Mutability = SettingOnce
		case "mutable":
			f.Mutability = SettingMutable
		default:
			f.Mutability = SettingImmutable
		}

		ft := sf.Type
		switch {
		case isListType(ft):
			f.Kind = KindList
			it := reflect.New(ft).Interface().(listType).itemType()
			sub, err := buildItemSchema(it, fpath, stack)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", fpath, err)
			}
			f.Item = sub
			mm, err := parseMerge(sf.Tag, sub.scalar)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", fpath, err)
			}
			f.Merge = mm
		case reflect.PointerTo(ft).Implements(settingsIface) && ft.Kind() == reflect.Struct && !reflect.PointerTo(ft).Implements(valueIface):
			f.Kind = KindObject
			sub, err := buildObjectSchema(ft, fpath, stack, false)
			if err != nil {
				return nil, err
			}
			f.Item = sub
		case reflect.PointerTo(ft).Implements(valueIface):
			k := scalarKind(ft)
			f.Kind = k
			f.Default = sf.Tag.Get("default")
			if k == KindBool && f.Default != "" && f.Default != "false" {
				return nil, fmt.Errorf("%s: boolean field can have default value only false", fpath)
			}
			mm, err := parseMerge(sf.Tag, k == KindStringSlice)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", fpath, err)
			}
			f.Merge = mm
			if f.Default != "" {
				if _, err := vars.NewAs(f.Key, f.Default, true, vars.Kind(k)); err != nil {
					return nil, fmt.Errorf("%s: default %q: %w", fpath, f.Default, err)
				}
			}
		default:
			return nil, fmt.Errorf("%s: field type %s must be a settings value, a list or a settings group", fpath, sf.Type)
		}

		if f.ID {
			if !withID {
				return nil, fmt.Errorf("%s: id:\"true\" is only allowed in a list item type", fpath)
			}
			if is.idIndex >= 0 {
				return nil, fmt.Errorf("%s: item type %s has two identity fields (%q and %q)", fpath, t, is.fields[is.idIndex].Key, f.Key)
			}
			if f.Kind == KindList || f.Kind == KindObject || f.Kind == KindStringSlice {
				return nil, fmt.Errorf("%s: identity field of %s must be a scalar, got %s", fpath, t, f.Kind)
			}
			is.idIndex = len(is.fields)
		}
		is.fields = append(is.fields, f)
	}
	if withID && is.idIndex < 0 {
		return nil, fmt.Errorf("%s: item type %s has no identity field (tag one field id:\"true\")", path, t)
	}
	return is, nil
}

// listItemSchema builds the item schema of list field type t at key and
// applies the merge tag.
func listItemSchema(key string, field reflect.StructField) (*ItemSchema, MergeMode, error) {
	it := reflect.New(field.Type).Interface().(listType).itemType()
	is, err := buildItemSchema(it, key, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("list %q: %w", key, err)
	}
	mm, err := parseMerge(field.Tag, is.scalar)
	if err != nil {
		return nil, 0, fmt.Errorf("list %q: %w", key, err)
	}
	return is, mm, nil
}

// scalarTree converts the canonical string form of a scalar to a Tree.
func scalarTree(kind Kind, s string) (Tree, error) {
	switch kind {
	case KindBool:
		b, err := strconv.ParseBool(s)
		if err != nil {
			return Tree{}, err
		}
		return TreeBool(b), nil
	case KindInt:
		i, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return Tree{}, err
		}
		return TreeInt(i), nil
	case KindUint:
		u, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return Tree{}, err
		}
		return TreeUint(u), nil
	}
	return TreeString(s), nil
}

// treeScalarString returns the canonical string form of a scalar Tree.
func treeScalarString(t Tree) (string, bool) {
	switch t.Kind() {
	case KindString:
		s, _ := t.StringValue()
		return s, true
	case KindBool:
		b, _ := t.BoolValue()
		return strconv.FormatBool(b), true
	case KindInt:
		i, _ := t.IntValue()
		return strconv.FormatInt(i, 10), true
	case KindUint:
		u, _ := t.UintValue()
		return strconv.FormatUint(u, 10), true
	}
	return "", false
}

func treeKindName(t Tree) string {
	if t.Kind() == KindObject {
		return "map"
	}
	return t.Kind().String()
}

// valueString returns the canonical string form of the addressable value v.
func valueString(v reflect.Value) (string, error) {
	b, err := v.Addr().Interface().(Marshaller).MarshalSetting()
	return string(b), err
}

func itemToTree(is *ItemSchema, v reflect.Value) (Tree, error) {
	if is.scalar {
		s, err := valueString(v)
		if err != nil {
			return Tree{}, err
		}
		return scalarTree(is.kind, s)
	}
	fields := make([]Field, 0, len(is.fields))
	for _, f := range is.fields {
		fv := v.FieldByName(f.goName)
		var ft Tree
		var err error
		switch f.Kind {
		case KindList:
			ft, err = listToTree(f.Item, listItemsValue(fv))
		case KindObject:
			ft, err = itemToTree(f.Item, fv)
		default:
			var s string
			if fv.IsZero() && f.Default != "" {
				s = f.Default
			} else {
				s, err = valueString(fv)
			}
			if err == nil {
				ft, err = scalarTree(f.Kind, s)
			}
		}
		if err != nil {
			return Tree{}, fmt.Errorf("field %q: %w", f.Key, err)
		}
		fields = append(fields, Field{Key: f.Key, Value: ft})
	}
	return TreeObject(fields...)
}

// listItemsValue returns the items slice of the addressable List[T] value lv
// through the exported Items method.
func listItemsValue(lv reflect.Value) reflect.Value {
	return lv.Addr().MethodByName("Items").Call(nil)[0]
}

func listToTree(is *ItemSchema, items reflect.Value) (Tree, error) {
	out := make([]Tree, 0, items.Len())
	for i := range items.Len() {
		t, err := itemToTree(is, items.Index(i))
		if err != nil {
			return Tree{}, fmt.Errorf("item %d: %w", i, err)
		}
		out = append(out, t)
	}
	return TreeList(out...), nil
}

func itemFromTree(is *ItemSchema, t Tree, v reflect.Value) error {
	if is.scalar {
		s, _ := treeScalarString(t)
		return v.Addr().Interface().(Unmarshaller).UnmarshalSetting([]byte(s))
	}
	for _, f := range is.fields {
		fv := v.FieldByName(f.goName)
		ft, ok := t.Get(f.Key)
		switch f.Kind {
		case KindList:
			if !ok {
				continue
			}
			var data []byte
			if ft.Len() > 0 {
				data = []byte(ft.String())
			}
			if err := fv.Addr().Interface().(Unmarshaller).UnmarshalSetting(data); err != nil {
				return fmt.Errorf("field %q: %w", f.Key, err)
			}
		case KindObject:
			if !ok {
				continue
			}
			if err := itemFromTree(f.Item, ft, fv); err != nil {
				return fmt.Errorf("field %q: %w", f.Key, err)
			}
		default:
			var s string
			if ok {
				s, _ = treeScalarString(ft)
			} else {
				s = f.Default
			}
			if err := fv.Addr().Interface().(Unmarshaller).UnmarshalSetting([]byte(s)); err != nil {
				return fmt.Errorf("field %q: %w", f.Key, err)
			}
		}
	}
	return nil
}

// listFromTree fills slice rv with the items of list tree t.
func listFromTree(is *ItemSchema, t Tree, rv reflect.Value) error {
	items := t.Items()
	out := reflect.MakeSlice(rv.Type(), len(items), len(items))
	for i, it := range items {
		if err := itemFromTree(is, it, out.Index(i)); err != nil {
			return fmt.Errorf("item %d: %w", i, err)
		}
	}
	rv.Set(out)
	return nil
}

func checkScalar(kind Kind, t Tree, path string) error {
	s, ok := treeScalarString(t)
	if !ok {
		return fmt.Errorf("key %q: want %s, got %s", path, kind, treeKindName(t))
	}
	if _, err := vars.NewAs(path, s, true, vars.Kind(kind)); err != nil {
		return fmt.Errorf("key %q: %w", path, err)
	}
	return nil
}

// Validate checks that t is a well formed list of items of this schema:
// known fields, types that parse, required fields and unique non-empty ids.
// Errors name the key path.
func (is *ItemSchema) Validate(t Tree) error {
	return is.validateList(t, "list")
}

func (is *ItemSchema) validateList(t Tree, path string) error {
	if t.Kind() != KindList {
		return fmt.Errorf("key %q: want list, got %s", path, treeKindName(t))
	}
	ids := map[string]bool{}
	for i, it := range t.Items() {
		ipath := fmt.Sprintf("%s[%d]", path, i)
		if !is.scalar && !is.isObject && it.Kind() == KindObject {
			if id, ok := it.Get(is.fields[is.idIndex].Key); ok {
				if s, ok := treeScalarString(id); ok && s != "" {
					ipath = fmt.Sprintf("%s[%s]", path, s)
				}
			}
		}
		if err := is.validateItem(it, ipath); err != nil {
			return err
		}
		if is.scalar {
			continue // the value is its own id; repeated values are allowed
		}
		id, _ := it.Get(is.fields[is.idIndex].Key)
		s, _ := treeScalarString(id)
		if ids[s] {
			return fmt.Errorf("key %q: duplicate id", ipath)
		}
		ids[s] = true
	}
	return nil
}

func (is *ItemSchema) validateItem(t Tree, path string) error {
	if is.scalar {
		return checkScalar(is.kind, t, path)
	}
	if t.Kind() != KindObject {
		return fmt.Errorf("key %q: want map, got %s", path, treeKindName(t))
	}
	for _, f := range t.Fields() {
		if _, ok := is.field(f.Key); !ok {
			return fmt.Errorf("key %q: unknown field", path+"."+f.Key)
		}
	}
	for _, f := range is.fields {
		fpath := path + "." + f.Key
		ft, ok := t.Get(f.Key)
		if !ok {
			if f.ID || (f.Required && f.Default == "" && f.Kind != KindList && f.Kind != KindObject) {
				return fmt.Errorf("key %q: item has no %s %q", path, map[bool]string{true: "id field", false: "required field"}[f.ID], f.Key)
			}
			continue
		}
		switch f.Kind {
		case KindList:
			if err := f.Item.validateList(ft, fpath); err != nil {
				return err
			}
		case KindObject:
			if err := f.Item.validateItem(ft, fpath); err != nil {
				return err
			}
		default:
			if err := checkScalar(f.Kind, ft, fpath); err != nil {
				return err
			}
			if s, _ := treeScalarString(ft); s == "" && (f.ID || f.Required) {
				return fmt.Errorf("key %q: must not be empty", fpath)
			}
		}
	}
	return nil
}

// validateDefault parses s as the default of list key and checks it against
// the item schema.
func (is *ItemSchema) validateDefault(key, s string) error {
	if s == "" {
		return nil
	}
	var t Tree
	if err := t.UnmarshalJSON([]byte(s)); err != nil {
		return fmt.Errorf("%w: list %q: default is not a list: %s", ErrBlueprint, key, err)
	}
	if err := is.validateList(t, key); err != nil {
		return fmt.Errorf("%w: list %q: default does not match the item schema: %s", ErrBlueprint, key, err)
	}
	return nil
}
