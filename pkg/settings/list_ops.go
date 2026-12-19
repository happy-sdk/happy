// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package settings

import (
	"fmt"
	"strings"

	"github.com/happy-sdk/happy/pkg/vars"
)

// Item is one item of a list setting. It is a copy: changing the profile does
// not change it.
type Item struct {
	id   string
	tree Tree
	prov itemProv
}

// ID returns the identity of the item: the value of its id field, or the
// value itself for a list of plain values.
func (i Item) ID() string { return i.id }

// Tree returns the item as a value tree, a copy.
func (i Item) Tree() Tree { return i.tree.Clone() }

// Field returns the value of the field key of an object item, a copy.
func (i Item) Field(key string) (Tree, bool) {
	t, ok := i.tree.Get(key)
	return t.Clone(), ok
}

// Tree returns the value of the setting as a value tree, a copy. A list is a
// list Tree; any other setting is its scalar value.
func (s Setting) Tree() Tree {
	if s.kind == KindList {
		return s.tree.Clone()
	}
	t, err := scalarTree(s.kind, s.vv.String())
	if err != nil {
		return TreeString(s.vv.String())
	}
	return t
}

// Items returns the items of a list setting, as copies; nil for any other kind.
func (s Setting) Items() []Item {
	if s.kind != KindList || s.item == nil {
		return nil
	}
	items := s.tree.Items()
	out := make([]Item, len(items))
	for i, t := range items {
		id, _ := s.item.itemID(t)
		out[i] = Item{id: id, tree: t, prov: s.prov[id]}
	}
	return out
}

// Item returns the item of a list setting with the given id.
func (s Setting) Item(id string) (Item, bool) {
	for _, it := range s.Items() {
		if it.id == id {
			return it, true
		}
	}
	return Item{}, false
}

// ItemSchema returns the schema of the items of a list setting, with the
// descriptions of their fields; nil for any other kind.
func (s Setting) ItemSchema() *ItemSchema { return s.item }

// setTree stores t as the value of the list setting.
func (s *Setting) setTree(t Tree) error {
	str := ""
	if t.Len() > 0 {
		str = t.String()
	}
	vv, err := vars.NewAs(s.key, str, true, vars.KindString)
	if err != nil {
		return err
	}
	s.tree, s.vv = t, vv
	return nil
}

// itemID returns the identity of item t.
func (is *ItemSchema) itemID(t Tree) (string, bool) {
	if is.scalar {
		return treeScalarString(t)
	}
	if is.isObject || is.idIndex < 0 {
		return "", false
	}
	id, ok := t.Get(is.fields[is.idIndex].Key)
	if !ok {
		return "", false
	}
	return treeScalarString(id)
}

func (is *ItemSchema) indexOf(list Tree, id string) int {
	for i, it := range list.Items() {
		if s, ok := is.itemID(it); ok && s == id {
			return i
		}
	}
	return -1
}

// expand turns a bare scalar where an object item is expected into the item
// with only its id set; nested lists are expanded too.
func (is *ItemSchema) expand(list Tree) Tree {
	if list.Kind() != KindList || is.scalar {
		return list
	}
	items := list.Items()
	for i, it := range items {
		items[i] = is.expandItem(it)
	}
	return TreeList(items...)
}

func (is *ItemSchema) expandItem(it Tree) Tree {
	if it.IsScalar() && !is.isObject && is.idIndex >= 0 {
		o, err := TreeObject(Field{Key: is.fields[is.idIndex].Key, Value: it})
		if err != nil {
			return it
		}
		return o
	}
	if it.Kind() != KindObject {
		return it
	}
	fields := it.Fields()
	for i, f := range fields {
		sf, ok := is.field(f.Key)
		if !ok || sf.Item == nil {
			continue
		}
		switch sf.Kind {
		case KindList:
			fields[i].Value = sf.Item.expand(f.Value)
		case KindObject:
			fields[i].Value = sf.Item.expandItem(f.Value)
		}
	}
	o, err := TreeObject(fields...)
	if err != nil {
		return it
	}
	return o
}

// scalarOrDefault returns the value of a scalar field: the tree when given,
// else the default, else the zero value of the kind.
func scalarOrDefault(f ItemField, t Tree, ok bool) (Tree, error) {
	var s string
	if ok {
		s, _ = treeScalarString(t)
	} else {
		s = f.Default
	}
	if s == "" && !ok {
		switch f.Kind {
		case KindBool:
			s = "false"
		case KindInt, KindUint:
			s = "0"
		case KindDuration:
			s = "0s"
		}
	}
	return scalarTree(f.Kind, s)
}

// fill returns the valid list tree with defaults applied: every field of every
// item present, in schema order, scalars in their canonical type.
func (is *ItemSchema) fill(list Tree) (Tree, error) {
	items := list.Items()
	for i, it := range items {
		var err error
		if is.scalar {
			s, _ := treeScalarString(it)
			items[i], err = scalarTree(is.kind, s)
		} else {
			items[i], err = is.fillItem(it)
		}
		if err != nil {
			return Tree{}, err
		}
	}
	return TreeList(items...), nil
}

func (is *ItemSchema) fillItem(it Tree) (Tree, error) {
	fields := make([]Field, 0, len(is.fields))
	for _, f := range is.fields {
		ft, ok := it.Get(f.Key)
		var err error
		switch f.Kind {
		case KindList:
			if !ok {
				ft = TreeList()
			} else {
				ft, err = f.Item.fill(ft)
			}
		case KindObject:
			if !ok {
				ft = Tree{kind: KindObject}
			}
			ft, err = f.Item.fillItem(ft)
		default:
			ft, err = scalarOrDefault(f, ft, ok)
		}
		if err != nil {
			return Tree{}, fmt.Errorf("field %q: %w", f.Key, err)
		}
		fields = append(fields, Field{Key: f.Key, Value: ft})
	}
	return TreeObject(fields...)
}

// normalizeList validates t as the list at key path and returns it with
// shorthand items expanded and defaults applied.
func (is *ItemSchema) normalizeList(t Tree, path string) (Tree, error) {
	t = is.expand(t)
	if err := is.validateList(t, path); err != nil {
		return Tree{}, err
	}
	return is.fill(t)
}

// checkChange enforces the mutation rules of item fields for the step from
// the normalized list old to nw. A new item is compared with the item made of
// defaults; its immutable fields must keep them.
func (is *ItemSchema) checkChange(old, nw Tree, path string) error {
	if is.scalar {
		return nil
	}
	for _, it := range nw.Items() {
		id, _ := is.itemID(it)
		ipath := path + "[" + id + "]"
		var (
			prev   Tree
			exists bool
		)
		if i := is.indexOf(old, id); i >= 0 {
			prev, exists = old.Items()[i], true
		} else {
			idKey := is.fields[is.idIndex].Key
			seed, err := TreeObject(Field{Key: idKey, Value: it.fieldOrZero(idKey)})
			if err != nil {
				return err
			}
			if prev, err = is.fillItem(seed); err != nil {
				return err
			}
		}
		if err := is.checkItemChange(prev, exists, it, ipath); err != nil {
			return err
		}
	}
	return nil
}

func (t Tree) fieldOrZero(key string) Tree {
	v, _ := t.Get(key)
	return v
}

func (is *ItemSchema) checkItemChange(prev Tree, exists bool, nw Tree, path string) error {
	for _, f := range is.fields {
		if f.ID {
			continue
		}
		nf, _ := nw.Get(f.Key)
		pf, _ := prev.Get(f.Key)
		if nf.Equal(pf) {
			continue
		}
		fpath := path + "." + f.Key
		switch f.Mutability {
		case SettingImmutable:
			return fmt.Errorf("key %q: field is immutable", fpath)
		case SettingOnce:
			if exists {
				return fmt.Errorf("key %q: field can only be set when the item is added", fpath)
			}
		}
		switch f.Kind {
		case KindList:
			if err := f.Item.checkChange(pf, nf, fpath); err != nil {
				return err
			}
		case KindObject:
			if err := f.Item.checkItemChange(pf, exists, nf, fpath); err != nil {
				return err
			}
		}
	}
	return nil
}

// listValueTree converts val, given to Profile.Set for a list, to a Tree.
func listValueTree(is *ItemSchema, key string, val any) (Tree, error) {
	switch v := val.(type) {
	case string:
		if v == "" {
			return TreeList(), nil
		}
		var t Tree
		if err := t.UnmarshalJSON([]byte(v)); err != nil {
			return Tree{}, fmt.Errorf("key %q: %w", key, err)
		}
		return t, nil
	case listType:
		if v.itemType() != is.typ {
			return Tree{}, fmt.Errorf("key %q: value has item type %s, want %s", key, v.itemType(), is.typ)
		}
		if tr, ok := val.(interface{ Tree() (Tree, error) }); ok {
			return tr.Tree()
		}
	}
	t, err := NewTree(val)
	if err != nil {
		return Tree{}, fmt.Errorf("key %q: %w", key, err)
	}
	return t, nil
}

// leafTree converts val for a field of kind: strings are parsed for the
// scalar kinds so command line input can be given as text.
func leafTree(f ItemField, path string, val any) (Tree, error) {
	t, err := NewTree(val)
	if err != nil {
		return Tree{}, fmt.Errorf("key %q: %w", path, err)
	}
	if s, ok := t.StringValue(); ok && f.Kind != KindList && f.Kind != KindObject {
		if tt, err := scalarTree(f.Kind, s); err == nil {
			return tt, nil
		}
		return Tree{}, fmt.Errorf("key %q: want %s, got %q", path, f.Kind, s)
	}
	return t, nil
}

// withField returns the object it with the field named by parts set to val.
func (is *ItemSchema) withField(it Tree, parts []string, path string, val any) (Tree, error) {
	f, ok := is.field(parts[0])
	path += "." + parts[0]
	if !ok {
		return Tree{}, fmt.Errorf("key %q: unknown field", path)
	}
	if f.ID {
		return Tree{}, fmt.Errorf("key %q: the id of an item can not be changed", path)
	}
	var nv Tree
	if len(parts) > 1 {
		if f.Kind != KindObject {
			return Tree{}, fmt.Errorf("key %q: not an object, has no field %q", path, parts[1])
		}
		cur, ok := it.Get(f.Key)
		if !ok {
			cur = Tree{kind: KindObject}
		}
		var err error
		if nv, err = f.Item.withField(cur, parts[1:], path, val); err != nil {
			return Tree{}, err
		}
	} else {
		var err error
		if nv, err = leafTree(f, path, val); err != nil {
			return Tree{}, err
		}
	}
	fields := it.Fields()
	replaced := false
	for i := range fields {
		if fields[i].Key == f.Key {
			fields[i].Value, replaced = nv, true
		}
	}
	if !replaced {
		fields = append(fields, Field{Key: f.Key, Value: nv})
	}
	return TreeObject(fields...)
}

// SetItemField sets the field of the item of list key whose id is id. A field
// of a nested group is addressed with dots (group.field). Text given for a
// number or bool field is parsed. The mutation rules of the list and of the
// field apply, and errors name the key, the id and the field, for example
// deps.rules[acme/x].version.
func (p *Profile) SetItemField(key, id, field string, val any) error {
	return p.updateList(key, true, func(is *ItemSchema, cur Tree) (Tree, error) {
		path := key + "[" + id + "]"
		if is.scalar {
			return Tree{}, fmt.Errorf("key %q: items of a list of plain values have no fields", key)
		}
		i := is.indexOf(cur, id)
		if i < 0 {
			return Tree{}, fmt.Errorf("key %q: no such item", path)
		}
		items := cur.Items()
		nit, err := is.withField(items[i], strings.Split(field, "."), path, val)
		if err != nil {
			return Tree{}, err
		}
		items[i] = nit
		return TreeList(items...), nil
	})
}

// AddItem appends item to list key. For a list of objects item is a map of
// field values (or a Tree) holding at least the id field; a bare scalar is the
// item with only its id set. Defaults are applied, required fields checked and
// an id that is already in the list is refused.
func (p *Profile) AddItem(key string, item any) error {
	return p.updateList(key, true, func(is *ItemSchema, cur Tree) (Tree, error) {
		t, err := NewTree(item)
		if err != nil {
			return Tree{}, fmt.Errorf("key %q: %w", key, err)
		}
		if !is.scalar && t.Kind() == KindObject {
			// text for numbers and bools is parsed, as in SetItemField
			fields := t.Fields()
			for i, f := range fields {
				if sf, ok := is.field(f.Key); ok {
					if fields[i].Value, err = leafTree(sf, key+"."+f.Key, f.Value); err != nil {
						return Tree{}, err
					}
				}
			}
			if t, err = TreeObject(fields...); err != nil {
				return Tree{}, err
			}
		}
		return TreeList(append(cur.Items(), t)...), nil
	})
}

// RemoveItem removes the item of list key whose id is id.
func (p *Profile) RemoveItem(key, id string) error {
	return p.updateList(key, true, func(is *ItemSchema, cur Tree) (Tree, error) {
		i := is.indexOf(cur, id)
		if i < 0 {
			return Tree{}, fmt.Errorf("key %q: no such item", key+"["+id+"]")
		}
		items := cur.Items()
		return TreeList(append(items[:i], items[i+1:]...)...), nil
	})
}

// isList reports whether key is a list setting.
func (p *Profile) isList(key string) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	s, ok := p.settings[key]
	return ok && s.kind == KindList
}

// updateList computes the new value of list key with fn from the current one
// and checks it: shape, defaults, mutation rules, required and validators. It
// is stored when store is true.
func (p *Profile) updateList(key string, store bool, fn func(is *ItemSchema, cur Tree) (Tree, error)) error {
	if store {
		p.mu.Lock()
		defer p.mu.Unlock()
	} else {
		p.mu.RLock()
		defer p.mu.RUnlock()
	}
	setting, ok := p.settings[key]
	if !ok {
		return fmt.Errorf("setting not found %s", key)
	}
	spec := p.schema.settings[key]
	if setting.kind != KindList || spec.Item == nil {
		return fmt.Errorf("%w: setting %s is not a list", ErrProfile, key)
	}
	if !store && !setting.Persistent() {
		return fmt.Errorf("setting is not persistent %s", key)
	}
	if setting.mutability == SettingImmutable {
		return fmt.Errorf("setting is immutable %s", key)
	} else if store && setting.isSet && setting.source == p.own && setting.mutability == SettingOnce {
		return fmt.Errorf("setting can only be set once %s", key)
	}
	is := spec.Item
	nt, err := fn(is, setting.tree)
	if err == nil {
		nt, err = is.normalizeList(nt, key)
	}
	if err == nil {
		err = is.checkChange(setting.tree, nt, key)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrProfile, err)
	}
	same := nt.Equal(setting.tree)
	prov, err := nextProv(is, spec.Merge, p.replace, p.own, key, setting.tree, setting.prov, nt)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrProfile, err)
	}
	if err := setting.setTree(nt); err != nil {
		return fmt.Errorf("%w: key(%s) %s", ErrProfile, key, err.Error())
	}
	if spec.Required && setting.vv.String() == "" {
		return fmt.Errorf("%w: required setting %s must not be empty", ErrProfile, key)
	}
	for _, v := range spec.validators {
		if err := v.fn(setting); err != nil {
			return err
		}
	}
	if !store {
		return nil
	}
	if !same {
		p.changed = true
	}
	setting.isSet = true
	setting.source = p.own
	setting.prov = prov
	p.settings[key] = setting
	return nil
}

// listFromString parses the canonical form of a list, as saved in
// preferences, and returns the normalized tree.
func (is *ItemSchema) listFromString(key, s string) (Tree, error) {
	t, err := listValueTree(is, key, s)
	if err != nil {
		return Tree{}, err
	}
	return is.normalizeList(t, key)
}
