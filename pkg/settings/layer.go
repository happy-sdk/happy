// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package settings

import (
	"fmt"
	"maps"
)

// itemProv tells which source gave an item of a list: src is the source that
// defined the item, fields the source of each field that a source other than
// the default set. A field that is absent comes from the default.
type itemProv struct {
	src    string
	fields map[string]string
}

func (p itemProv) source() string {
	if p.src == "" {
		return SourceDefault
	}
	return p.src
}

func (p itemProv) fieldSource(key string) string {
	if s, ok := p.fields[key]; ok {
		return s
	}
	return SourceDefault
}

// foreign reports whether anything of the item comes from a source other
// than own.
func (p itemProv) foreign(own string) bool {
	if p.source() != own {
		return true
	}
	for _, s := range p.fields {
		if s != own {
			return true
		}
	}
	return false
}

// objectKeys returns the keys of the fields of t, nil for a non-object.
func objectKeys(t Tree) []string {
	var keys []string
	for _, f := range t.Fields() {
		keys = append(keys, f.Key)
	}
	return keys
}

func fieldsFrom(keys []string, name string) map[string]string {
	m := make(map[string]string, len(keys))
	for _, k := range keys {
		m[k] = name
	}
	return m
}

// ownProv gives every item of list t, and every field, to the source name.
func ownProv(is *ItemSchema, t Tree, name string) map[string]itemProv {
	out := make(map[string]itemProv, t.Len())
	for _, it := range t.Items() {
		id, ok := is.itemID(it)
		if !ok {
			continue
		}
		out[id] = itemProv{src: name, fields: fieldsFrom(objectKeys(it), name)}
	}
	return out
}

// prefListSparse returns the saved value of a list as given, with shorthand
// items expanded but without defaults: only what the source says.
func prefListSparse(is *ItemSchema, key string, val Tree) (Tree, error) {
	if str, ok := val.StringValue(); ok {
		t, err := listValueTree(is, key, str)
		if err != nil {
			return Tree{}, err
		}
		val = t
	}
	if val.Kind() != KindList {
		return Tree{}, fmt.Errorf("key %q: want list, got %s", key, treeKindName(val))
	}
	return is.expand(val), nil
}

// mergeList merges the list over of source name into base. base is the
// normalized list so far and over is sparse. It returns the merged list, not
// yet normalized, and the provenance of its items.
func (is *ItemSchema) mergeList(key string, mode MergeMode, base, over Tree, name string, prov map[string]itemProv) (Tree, map[string]itemProv, error) {
	if over.Kind() != KindList {
		return Tree{}, nil, fmt.Errorf("key %q: want list, got %s", key, treeKindName(over))
	}
	out := maps.Clone(prov)
	if out == nil {
		out = map[string]itemProv{}
	}
	if is.scalar {
		return is.mergePlain(key, mode, base, over, name, out)
	}
	items := base.Items()
	seen := map[string]bool{}
	for _, oi := range over.Items() {
		id, ok := is.itemID(oi)
		ipath := key + "[" + id + "]"
		if !ok || oi.Kind() != KindObject {
			return Tree{}, nil, fmt.Errorf("key %q: want map with an id, got %s", key, treeKindName(oi))
		}
		if seen[id] {
			return Tree{}, nil, fmt.Errorf("key %q: duplicate id", ipath)
		}
		seen[id] = true
		idKey := is.fields[is.idIndex].Key
		if i := is.indexOf(TreeList(items...), id); i >= 0 {
			merged, err := is.mergeObject(items[i], oi, ipath)
			if err != nil {
				return Tree{}, nil, err
			}
			items[i] = merged
			pv := out[id]
			pv.src = pv.source()
			pv.fields = maps.Clone(pv.fields)
			if pv.fields == nil {
				pv.fields = map[string]string{}
			}
			for _, k := range objectKeys(oi) {
				if k != idKey {
					pv.fields[k] = name
				}
			}
			out[id] = pv
			continue
		}
		for _, k := range objectKeys(oi) {
			if _, ok := is.field(k); !ok {
				return Tree{}, nil, fmt.Errorf("key %q: unknown field", ipath+"."+k)
			}
		}
		items = append(items, oi)
		out[id] = itemProv{src: name, fields: fieldsFrom(objectKeys(oi), name)}
	}
	return TreeList(items...), out, nil
}

func (is *ItemSchema) mergePlain(key string, mode MergeMode, base, over Tree, name string, out map[string]itemProv) (Tree, map[string]itemProv, error) {
	for i, it := range over.Items() {
		if _, ok := treeScalarString(it); !ok {
			return Tree{}, nil, fmt.Errorf("key %q: want string, got %s", fmt.Sprintf("%s[%d]", key, i), treeKindName(it))
		}
	}
	if mode == MergeReplace {
		return over, ownProv(is, over, name), nil
	}
	items := base.Items()
	have := map[string]bool{}
	for _, it := range items {
		s, _ := treeScalarString(it)
		have[s] = true
	}
	for _, it := range over.Items() {
		s, _ := treeScalarString(it)
		if have[s] {
			continue
		}
		have[s] = true
		items = append(items, it)
		out[s] = itemProv{src: name}
	}
	return TreeList(items...), out, nil
}

// mergeObject merges the fields of over into the object base: a field of a
// plain kind is taken from over, an object and a list are merged.
func (is *ItemSchema) mergeObject(base, over Tree, path string) (Tree, error) {
	if over.Kind() != KindObject {
		return Tree{}, fmt.Errorf("key %q: want map, got %s", path, treeKindName(over))
	}
	fields := base.Fields()
	for _, of := range over.Fields() {
		sf, ok := is.field(of.Key)
		fpath := path + "." + of.Key
		if !ok {
			return Tree{}, fmt.Errorf("key %q: unknown field", fpath)
		}
		idx := -1
		for i, f := range fields {
			if f.Key == of.Key {
				idx = i
			}
		}
		val := of.Value
		if idx >= 0 {
			switch sf.Kind {
			case KindList:
				if val.Kind() != KindList {
					return Tree{}, fmt.Errorf("key %q: want list, got %s", fpath, treeKindName(val))
				}
				merged, _, err := sf.Item.mergeList(fpath, sf.Merge, fields[idx].Value, sf.Item.expand(val), "", nil)
				if err != nil {
					return Tree{}, err
				}
				val = merged
			case KindObject:
				merged, err := sf.Item.mergeObject(fields[idx].Value, val, fpath)
				if err != nil {
					return Tree{}, err
				}
				val = merged
			}
			fields[idx].Value = val
			continue
		}
		if sf.Kind == KindList {
			val = sf.Item.expand(val)
		}
		fields = append(fields, Field{Key: of.Key, Value: val})
	}
	return TreeObject(fields...)
}

// ownTree returns the part of list setting s that comes from the source own:
// the items it defined, and of the others the fields it set, each with its id.
// It reports false when there is none.
func (s Setting) ownTree(own string, mode MergeMode) (Tree, bool) {
	if s.item == nil {
		return Tree{}, false
	}
	if s.item.scalar {
		if mode == MergeReplace {
			return s.tree.Clone(), s.source == own && s.isSet
		}
		var out []Tree
		for _, it := range s.tree.Items() {
			id, _ := treeScalarString(it)
			if s.prov[id].src == own {
				out = append(out, it)
			}
		}
		return TreeList(out...), len(out) > 0
	}
	idKey := s.item.fields[s.item.idIndex].Key
	var out []Tree
	for _, it := range s.tree.Items() {
		id, _ := s.item.itemID(it)
		pv := s.prov[id]
		var fields []Field
		for _, f := range it.Fields() {
			if f.Key == idKey || pv.fieldSource(f.Key) == own {
				fields = append(fields, f)
			}
		}
		if len(fields) == 1 && pv.source() != own {
			continue
		}
		o, err := TreeObject(fields...)
		if err != nil {
			continue
		}
		out = append(out, o)
	}
	return TreeList(out...), len(out) > 0
}

// nextProv returns the provenance of the list nt that replaces old, changed by
// the source own. An item keeps the source of every field that did not
// change; a new item and a changed field belong to own. Removing an item that
// has anything from another source is an error.
func nextProv(is *ItemSchema, mode MergeMode, replace bool, own, key string, old Tree, oldProv map[string]itemProv, nt Tree) (map[string]itemProv, error) {
	if replace || (is.scalar && mode == MergeReplace) {
		return ownProv(is, nt, own), nil
	}
	out := make(map[string]itemProv, nt.Len())
	for _, it := range nt.Items() {
		id, _ := is.itemID(it)
		i := is.indexOf(old, id)
		if i < 0 {
			out[id] = itemProv{src: own, fields: fieldsFrom(objectKeys(it), own)}
			continue
		}
		prev := oldProv[id]
		pv := itemProv{src: prev.source()}
		if !is.scalar {
			pv.fields = map[string]string{}
			oldItem := old.Items()[i]
			for _, f := range it.Fields() {
				of, had := oldItem.Get(f.Key)
				if had && of.Equal(f.Value) {
					if s, ok := prev.fields[f.Key]; ok {
						pv.fields[f.Key] = s
					}
					continue
				}
				pv.fields[f.Key] = own
			}
		}
		out[id] = pv
	}
	for _, it := range old.Items() {
		id, _ := is.itemID(it)
		if is.indexOf(nt, id) >= 0 {
			continue
		}
		if pv := oldProv[id]; pv.foreign(own) {
			return nil, fmt.Errorf("key %q: item comes from source %q and cannot be removed", key+"["+id+"]", pv.source())
		}
	}
	return out, nil
}

// Source returns the name of the source the value of the setting came from:
// the last source that set it, or "default". For a list it is the last source
// that set the list; see Item.Source for its items.
func (s Setting) Source() string {
	if s.source == "" {
		return SourceDefault
	}
	return s.source
}

// Source returns the name of the source that defined the item.
func (i Item) Source() string { return i.prov.source() }

// FieldSource returns the name of the source the field key of the item came
// from; a field no source set comes from "default".
func (i Item) FieldSource(key string) string { return i.prov.fieldSource(key) }
