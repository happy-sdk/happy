// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package wsfile

import (
	"bytes"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Document is a YAML file held as a node tree, so that a tool can change the
// keys it owns and write the file back without losing what it does not: the
// comments, the order of the keys and the sections nobody registered.
//
// The workspace file and the project file are both read and written through
// it. Only top-level keys are addressed by name; their values are nodes.
//
// The node API does not keep blank lines between entries, and the writer
// indents by two spaces; everything else of the file survives a rewrite.
type Document struct {
	doc  *yaml.Node // the document node
	root *yaml.Node // its mapping
}

// NewDocument returns an empty document.
func NewDocument() *Document {
	root := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	return &Document{doc: &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}, root: root}
}

// ParseDocument reads a document. Empty input, or input holding only
// comments, is an empty document. The top level must be a mapping.
func ParseDocument(data []byte) (*Document, error) {
	var n yaml.Node
	if err := yaml.Unmarshal(data, &n); err != nil {
		return nil, err
	}
	if n.Kind == 0 {
		return NewDocument(), nil
	}
	if n.Kind != yaml.DocumentNode || len(n.Content) != 1 {
		return nil, fmt.Errorf("not a single YAML document")
	}
	root := n.Content[0]
	if root.Kind == yaml.AliasNode && root.Alias != nil {
		root = root.Alias
	}
	if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
		// A file with only a null value: keep the comments, start empty.
		root.Kind, root.Tag, root.Value, root.Style = yaml.MappingNode, "!!map", "", 0
	}
	if root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("line %d: the top level must be a mapping", root.Line)
	}
	return &Document{doc: &n, root: root}, nil
}

// Keys lists the top-level keys in file order.
func (d *Document) Keys() []string {
	keys := make([]string, 0, len(d.root.Content)/2)
	for i := 0; i+1 < len(d.root.Content); i += 2 {
		keys = append(keys, d.root.Content[i].Value)
	}
	return keys
}

func (d *Document) index(key string) int {
	for i := 0; i+1 < len(d.root.Content); i += 2 {
		if d.root.Content[i].Value == key {
			return i
		}
	}
	return -1
}

// Node returns the value of a top-level key, or nil when it is absent. The
// node belongs to the document: changing it changes the file.
func (d *Document) Node(key string) *yaml.Node {
	if i := d.index(key); i >= 0 {
		return d.root.Content[i+1]
	}
	return nil
}

// Set replaces the value of a top-level key, or adds the key at the end. The
// comments of the replaced value and of the key stay unless the new value has
// its own.
func (d *Document) Set(key string, value *yaml.Node) {
	if i := d.index(key); i >= 0 {
		old := d.root.Content[i+1]
		inheritComments(value, old)
		d.root.Content[i+1] = value
		return
	}
	k := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	d.root.Content = append(d.root.Content, k, value)
}

// Remove deletes a top-level key with its value and reports whether it was there.
func (d *Document) Remove(key string) bool {
	i := d.index(key)
	if i < 0 {
		return false
	}
	d.root.Content = append(d.root.Content[:i], d.root.Content[i+2:]...)
	return true
}

// Decode decodes the whole document into v.
func (d *Document) Decode(v any) error { return d.root.Decode(v) }

// Merge makes the document say what v says for the keys named in owned, and
// leaves every other key alone. v is encoded as a mapping. A key of owned
// that v omits is removed. For a key both have, the existing node is updated
// in place, down to the single changed value, so comments, order and style
// are kept; a value that is equal is not touched at all.
func (d *Document) Merge(v any, owned []string) error {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return err
	}
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("cannot merge a %v into a document", n.Kind)
	}
	isOwned := make(map[string]bool, len(owned))
	for _, k := range owned {
		isOwned[k] = true
	}
	want := make(map[string]bool, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := n.Content[i].Value
		want[key] = true
		if !isOwned[key] {
			return fmt.Errorf("key %q is not owned by the merge", key)
		}
		if old := d.Node(key); old != nil {
			mergeNode(old, n.Content[i+1])
			continue
		}
		d.Set(key, n.Content[i+1])
	}
	for _, key := range owned {
		if !want[key] {
			d.Remove(key)
		}
	}
	return nil
}

// Encode writes the document.
func (d *Document) Encode() ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(d.doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func inheritComments(dst, src *yaml.Node) {
	if dst.HeadComment == "" {
		dst.HeadComment = src.HeadComment
	}
	if dst.LineComment == "" {
		dst.LineComment = src.LineComment
	}
	if dst.FootComment == "" {
		dst.FootComment = src.FootComment
	}
}

// mergeNode updates old to say what want says. Mappings are merged key by
// key (keys of old that want omits are removed: the caller has only handed in
// what it owns), scalars change their value, anything else is replaced.
// Comments of old stay.
func mergeNode(old, want *yaml.Node) {
	if equalNodes(old, want) {
		return
	}
	switch {
	case old.Kind == yaml.MappingNode && want.Kind == yaml.MappingNode:
		mergeMapping(old, want)
	case old.Kind == yaml.ScalarNode && want.Kind == yaml.ScalarNode:
		style := want.Style
		if style == 0 && old.Tag == want.Tag && old.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
			style = old.Style
		}
		old.Value, old.Tag, old.Style = want.Value, want.Tag, style
	default:
		comments := *old
		*old = *want
		inheritComments(old, &comments)
	}
}

func mergeMapping(old, want *yaml.Node) {
	keep := make([]*yaml.Node, 0, len(old.Content))
	for i := 0; i+1 < len(old.Content); i += 2 {
		k, v := old.Content[i], old.Content[i+1]
		if w := mapValue(want, k.Value); w != nil {
			mergeNode(v, w)
			keep = append(keep, k, v)
		}
	}
	for i := 0; i+1 < len(want.Content); i += 2 {
		if mapValue(old, want.Content[i].Value) == nil {
			keep = append(keep, want.Content[i], want.Content[i+1])
		}
	}
	old.Content = keep
}

func mapValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// equalNodes compares meaning, not comments or style.
func equalNodes(a, b *yaml.Node) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case yaml.ScalarNode:
		return a.Value == b.Value && a.ShortTag() == b.ShortTag()
	case yaml.SequenceNode:
		if len(a.Content) != len(b.Content) {
			return false
		}
		for i := range a.Content {
			if !equalNodes(a.Content[i], b.Content[i]) {
				return false
			}
		}
		return true
	case yaml.MappingNode:
		if len(a.Content) != len(b.Content) {
			return false
		}
		for i := 0; i+1 < len(a.Content); i += 2 {
			w := mapValue(b, a.Content[i].Value)
			if w == nil || !equalNodes(a.Content[i+1], w) {
				return false
			}
		}
		return true
	}
	return false
}

// coreKeys are the top-level keys of the workspace file that Config owns.
var coreKeys = []string{"version", "org", "layout", "agents", "repos", "hq"}

// decodeStrict decodes the document into the core Config. A key the core does
// not know, at any depth, is an error naming it.
// Top-level keys of registered extensions are left to the extensions; any
// other key is an error that lists the known ones.
func decodeStrict(d *Document, cnf *Config, reg *Registry) error {
	core := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for i := 0; i+1 < len(d.root.Content); i += 2 {
		k := d.root.Content[i]
		switch {
		case slices.Contains(coreKeys, k.Value):
			core.Content = append(core.Content, k, d.root.Content[i+1])
		case reg != nil && reg.Has(k.Value):
		default:
			known := slices.Clone(coreKeys)
			if reg != nil {
				for _, e := range reg.Extensions() {
					known = append(known, e.Key())
				}
			}
			slices.Sort(known)
			return fmt.Errorf("line %d: unknown key %q (known keys: %s)", k.Line, k.Value, strings.Join(known, ", "))
		}
	}
	if err := checkKeys(core, reflect.TypeOf(*cnf), ""); err != nil {
		return err
	}
	return core.Decode(cnf)
}

// checkKeys walks the node along the struct type and fails on a mapping key
// that no yaml-tagged field has.
func checkKeys(n *yaml.Node, t reflect.Type, path string) error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		n = n.Alias
	}
	switch {
	case t.Kind() == reflect.Struct && n.Kind == yaml.MappingNode:
		fields := map[string]reflect.Type{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")
			if name == "-" || !f.IsExported() {
				continue
			}
			if name == "" {
				name = strings.ToLower(f.Name)
			}
			fields[name] = f.Type
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i].Value
			ft, ok := fields[key]
			full := path + key
			if !ok {
				return fmt.Errorf("line %d: unknown key %q", n.Content[i].Line, full)
			}
			if err := checkKeys(n.Content[i+1], ft, full+"."); err != nil {
				return err
			}
		}
	case (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) && n.Kind == yaml.SequenceNode:
		for i, c := range n.Content {
			if err := checkKeys(c, t.Elem(), fmt.Sprintf("%s[%d].", strings.TrimSuffix(path, "."), i)); err != nil {
				return err
			}
		}
	}
	return nil
}
