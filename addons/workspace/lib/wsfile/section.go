// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package wsfile

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

// SetSection writes the values of ext into its section of doc. Only the
// values that differ from what the document gives now (the file value, or the
// default for a key the file does not have) are written, each in place, so
// the comments, the order and the keys the file has stay as they are. An
// unchanged ext leaves the document untouched.
//
// Value fields (settings.String, settings.Int, ...) are written as scalars,
// slices as sequences and nested groups as mappings, found by the same
// names Section reads. Any other value is written as the text of its String
// method.
func SetSection[T Extension](doc *Document, ext T) error {
	return writeSection(doc, ext, false)
}

// writeSection writes the changed values of ext, or with all set every value.
func writeSection(doc *Document, ext Extension, all bool) error {
	if isNil(ext) {
		return fmt.Errorf("%w: nil extension", ErrExtension)
	}
	key, err := keyOf(ext)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrExtension, err)
	}
	// Read the values first: building a blueprint writes defaults into ext.
	want, err := sectionLeaves(ext)
	if err != nil {
		return fmt.Errorf("%w: key %q: %w", ErrExtension, key, err)
	}
	var current Extension
	if !all {
		// Section on a copy: building a blueprint writes defaults into its argument.
		// Its values are cleared, as Section keeps a value the file and the
		// defaults do not give.
		target, cp, cerr := copyOf(ext)
		if cerr != nil {
			return fmt.Errorf("%w: key %q: %w", ErrExtension, key, cerr)
		}
		clearValues(target)
		if current, err = Section(doc, cp()); err != nil {
			return err
		}
	}
	var have []leaf
	if current != nil {
		if have, err = sectionLeaves(current); err != nil {
			return fmt.Errorf("%w: key %q: %w", ErrExtension, key, err)
		}
	}
	section := doc.Node(key)
	if section == nil || section.Kind != yaml.MappingNode {
		section = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		doc.Set(key, section)
	}
	for i, l := range want {
		if i < len(have) && equalNodes(have[i].node, l.node) {
			continue
		}
		setPath(section, l.path, l.node)
	}
	return nil
}

type leaf struct {
	path []string
	node *yaml.Node
}

func sectionLeaves(ext Extension) ([]leaf, error) {
	target, _, err := copyOf(ext)
	if err != nil {
		return nil, err
	}
	var out []leaf
	err = walkLeaves(target, nil, &out)
	return out, err
}

func walkLeaves(v reflect.Value, path []string, out *[]leaf) error {
	t := v.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("key"), ",")
		if name == "" {
			name = snake(f.Name)
		}
		fv := v.Field(i)
		p := append(append([]string(nil), path...), name)
		switch {
		case reflect.PointerTo(f.Type).Implements(unmarshallerType) && f.Type.Kind() != reflect.Pointer:
			n, err := scalarNode(fv)
			if err != nil {
				return fmt.Errorf("%s: %w", strings.Join(p, "."), err)
			}
			*out = append(*out, leaf{p, n})
		case f.Type.Kind() == reflect.Struct && reflect.PointerTo(f.Type).Implements(settingsType):
			if err := walkLeaves(fv, p, out); err != nil {
				return err
			}
		}
	}
	return nil
}

func scalarNode(v reflect.Value) (*yaml.Node, error) {
	switch v.Kind() {
	case reflect.Bool:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(v.Bool())}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatInt(v.Int(), 10)}, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatUint(v.Uint(), 10)}, nil
	case reflect.Float32, reflect.Float64:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: strconv.FormatFloat(v.Float(), 'g', -1, 64)}, nil
	case reflect.Slice:
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for i := range v.Len() {
			n, err := scalarNode(v.Index(i))
			if err != nil {
				return nil, err
			}
			seq.Content = append(seq.Content, n)
		}
		return seq, nil
	}
	if s, ok := v.Interface().(fmt.Stringer); ok {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s.String()}, nil
	}
	if v.Kind() == reflect.String {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v.String()}, nil
	}
	return nil, fmt.Errorf("cannot write a value of type %s", v.Type())
}

// setPath sets the value at path below the mapping m, creating the mappings
// on the way. An existing scalar is changed in place.
func setPath(m *yaml.Node, path []string, value *yaml.Node) {
	for len(path) > 1 {
		next := mapValue(m, path[0])
		if next == nil || next.Kind != yaml.MappingNode {
			next = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			setKey(m, path[0], next)
		}
		m, path = next, path[1:]
	}
	if old := mapValue(m, path[0]); old != nil {
		mergeNode(old, value)
		return
	}
	setKey(m, path[0], value)
}

func setKey(m *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = value
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
}

// clearValues sets every setting value field of v, also in nested groups, to
// its zero value.
func clearValues(v reflect.Value) {
	t := v.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		switch {
		case reflect.PointerTo(f.Type).Implements(unmarshallerType) && f.Type.Kind() != reflect.Pointer:
			v.Field(i).SetZero()
		case f.Type.Kind() == reflect.Struct && reflect.PointerTo(f.Type).Implements(settingsType):
			clearValues(v.Field(i))
		}
	}
}
