// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package settings

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Decode reads a parsed document into Preferences bound to the schema's
// version, without flattening it to strings first. Nothing is parsed here: tree
// is what a YAML or JSON decoder gives for map[string]any.
//
// Accepted shapes: map[string]any and map[any]any with string keys, []any,
// strings, bools and all Go integer and float types. Floats with an integral
// value (JSON has one number type) are integers.
//
// Nested maps follow groups, so {git: {remote: {name: x}}} is the key
// git.remote.name; a dotted key is accepted at any level as well. Scalars
// are converted to the canonical string of the setting's kind and validated as
// Profile.Set would. A StringSlice takes a list of strings. A List takes a
// list of scalars for plain items or of objects, where a scalar stands for the
// item with only its id set; defaults and validation of the item schema apply.
//
// A null, an unknown key, a value of the wrong type, a key that is given twice
// and a map key that is not a string are errors that wrap ErrProfile and name
// the key path. An unknown key lists the known keys at its level.
func (s *Schema) Decode(tree map[string]any) (*Preferences, error) {
	prefs := NewPreferences(s.version)
	if len(tree) == 0 {
		return prefs, nil
	}
	root, err := decodeNode(tree, "", 0)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrProfile, err)
	}
	if err := s.decodeGroup(prefs, root, ""); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrProfile, err)
	}
	return prefs, nil
}

// decodeNode converts a parsed value to a Tree; path names it in errors.
func decodeNode(v any, path string, depth int) (Tree, error) {
	if depth > maxTreeDepth {
		return Tree{}, fmt.Errorf("key %q: nesting deeper than %d", path, maxTreeDepth)
	}
	switch x := v.(type) {
	case nil:
		return Tree{}, fmt.Errorf("key %q: null is not allowed", path)
	case []any:
		items := make([]Tree, len(x))
		for i, e := range x {
			t, err := decodeNode(e, path+"["+strconv.Itoa(i)+"]", depth+1)
			if err != nil {
				return Tree{}, err
			}
			items[i] = t
		}
		return TreeList(items...), nil
	case map[string]any:
		return decodeMap(x, path, depth)
	case map[any]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			ks, ok := k.(string)
			if !ok {
				return Tree{}, fmt.Errorf("key %q: map key %v has type %T, want string", path, k, k)
			}
			m[ks] = e
		}
		return decodeMap(m, path, depth)
	}
	t, err := NewTree(v)
	if err != nil {
		return Tree{}, fmt.Errorf("key %q: %w", path, err)
	}
	if f, ok := t.FloatValue(); ok && t.Kind() != KindInt && t.Kind() != KindUint &&
		f == math.Trunc(f) && math.Abs(f) < 1<<53 {
		return TreeInt(int64(f)), nil
	}
	return t, nil
}

func decodeMap(m map[string]any, path string, depth int) (Tree, error) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fields := make([]Field, 0, len(keys))
	for _, k := range keys {
		kp := k
		if path != "" {
			kp = path + "." + k
		}
		if k == "" {
			return Tree{}, fmt.Errorf("key %q: empty key", path)
		}
		t, err := decodeNode(m[k], kp, depth+1)
		if err != nil {
			return Tree{}, err
		}
		fields = append(fields, Field{Key: k, Value: t})
	}
	return TreeObject(fields...)
}

// decodeGroup stores the entries of object obj, found under prefix.
func (s *Schema) decodeGroup(prefs *Preferences, obj Tree, prefix string) error {
	for _, f := range obj.Fields() {
		key := prefix + f.Key
		if spec, ok := s.settings[key]; ok {
			if err := s.decodeSetting(prefs, spec, f.Value, key); err != nil {
				return err
			}
			continue
		}
		if to, ok := s.migrations[key]; ok {
			if spec, ok := s.settings[to]; ok {
				if err := s.decodeSetting(prefs, spec, f.Value, key); err != nil {
					return err
				}
				continue
			}
		}
		if s.isGroup(key) {
			if f.Value.Kind() != KindObject {
				return fmt.Errorf("key %q: want map, got %s", key, treeKindName(f.Value))
			}
			if err := s.decodeGroup(prefs, f.Value, key+"."); err != nil {
				return err
			}
			continue
		}
		return fmt.Errorf("unknown key %q (known: %s)", key, strings.Join(s.knownAt(prefix), ", "))
	}
	return nil
}

func (s *Schema) isGroup(key string) bool {
	p := key + "."
	for k := range s.settings {
		if strings.HasPrefix(k, p) {
			return true
		}
	}
	return false
}

// knownAt returns the sorted names that are valid at the level of prefix.
func (s *Schema) knownAt(prefix string) []string {
	seen := map[string]struct{}{}
	for k := range s.settings {
		rest, ok := strings.CutPrefix(k, prefix)
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(rest, ".")
		seen[name] = struct{}{}
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// decodeSetting stores val for spec; key is the key as written in the tree.
func (s *Schema) decodeSetting(prefs *Preferences, spec SettingSpec, val Tree, key string) error {
	if _, dup := prefs.data[key]; dup {
		return fmt.Errorf("key %q: given twice", key)
	}
	if spec.Kind == KindList && spec.Item != nil {
		t, err := spec.Item.normalizeList(val, key)
		if err != nil {
			return err
		}
		prefs.data[key] = t
		return nil
	}
	str, err := decodeScalar(spec, val, key)
	if err != nil {
		return err
	}
	if err := spec.ValidateValue(str); err != nil {
		return fmt.Errorf("key %q: %w", key, err)
	}
	prefs.data[key] = TreeString(str)
	return nil
}

// decodeScalar returns the canonical string of val for a setting that is not
// a List.
func decodeScalar(spec SettingSpec, val Tree, key string) (string, error) {
	switch spec.Kind {
	case KindStringSlice:
		if val.Kind() != KindList {
			return "", fmt.Errorf("key %q: want list, got %s", key, treeKindName(val))
		}
		parts := make([]string, 0, val.Len())
		for i, it := range val.Items() {
			str, ok := it.StringValue()
			if !ok {
				return "", fmt.Errorf("key %q: want string, got %s", key+"["+strconv.Itoa(i)+"]", treeKindName(it))
			}
			parts = append(parts, str)
		}
		return strings.Join(parts, "\x1f"), nil
	case KindString, KindDuration:
		if str, ok := val.StringValue(); ok {
			return str, nil
		}
	case KindBool:
		if _, ok := val.BoolValue(); ok {
			return treeScalarStringOnly(val), nil
		}
	case KindInt:
		if _, ok := val.IntValue(); ok {
			return treeScalarStringOnly(val), nil
		}
	case KindUint:
		if _, ok := val.UintValue(); ok {
			return treeScalarStringOnly(val), nil
		}
	default:
		// custom kinds parse their own text
		if str, ok := treeScalarString(val); ok {
			return str, nil
		}
		if f, ok := val.FloatValue(); ok && val.IsScalar() {
			return strconv.FormatFloat(f, 'g', -1, 64), nil
		}
	}
	if spec.Kind == KindString && isNumberTree(val) {
		return "", fmt.Errorf("key %q: want string, got %s (quote the value, for example \"1.10\")", key, treeKindName(val))
	}
	return "", fmt.Errorf("key %q: want %s, got %s", key, spec.Kind, treeKindName(val))
}

// isNumberTree reports whether t is an integer or a float scalar.
func isNumberTree(t Tree) bool {
	if _, ok := t.FloatValue(); ok && t.IsScalar() {
		return true
	}
	k := t.Kind()
	return k == KindInt || k == KindUint
}

func treeScalarStringOnly(t Tree) string {
	s, _ := treeScalarString(t)
	return s
}
