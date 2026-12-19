// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package settings

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"math"
	"slices"

	"github.com/happy-sdk/happy/pkg/vars"
	"github.com/happy-sdk/happy/pkg/version"
)

// Format 2 is the marker followed by one byte, the format number, followed by
// a gob encoded prefsFile. The marker starts with a zero byte: a gob stream
// starts with the non-zero length of its first message, so format 1 data never
// starts with it and the formats are told apart without decoding.
const (
	prefsMarker       = "\x00happy-preferences\n"
	prefsFormat2 byte = 2
)

func hasMarker(data []byte) bool {
	n := min(len(data), len(prefsMarker))
	return bytes.Equal(data[:n], []byte(prefsMarker[:n]))
}

// prefsFile is the gob struct of format 2. Changing it needs a new format number.
type prefsFile struct {
	Version string
	Entries []prefsEntry
}

type prefsEntry struct {
	Key   string
	Value prefsNode
}

// prefsNode is the saved form of a Tree. Kind is the Kind of the Tree.
type prefsNode struct {
	Kind   uint
	Str    string
	Bool   bool
	Int    int64
	Uint   uint64
	Float  float64
	List   []prefsNode
	Fields []prefsField
}

type prefsField struct {
	Key   string
	Value prefsNode
}

func nodeFromTree(t Tree) prefsNode {
	n := prefsNode{Kind: uint(t.kind), Str: t.str, Bool: t.b, Int: t.i, Uint: t.u, Float: t.f}
	for _, it := range t.list {
		n.List = append(n.List, nodeFromTree(it))
	}
	for _, f := range t.fields {
		n.Fields = append(n.Fields, prefsField{Key: f.Key, Value: nodeFromTree(f.Value)})
	}
	return n
}

func (n prefsNode) tree(path string, depth int) (Tree, error) {
	if depth > maxTreeDepth {
		return Tree{}, fmt.Errorf("%s: nesting deeper than %d", path, maxTreeDepth)
	}
	switch Kind(n.Kind) {
	case KindString:
		return TreeString(n.Str), nil
	case KindBool:
		return TreeBool(n.Bool), nil
	case KindInt:
		return TreeInt(n.Int), nil
	case KindUint:
		if n.Uint <= math.MaxInt64 {
			return Tree{}, fmt.Errorf("%s: unsigned value %d is not in normal form", path, n.Uint)
		}
		return TreeUint(n.Uint), nil
	case Kind(vars.KindFloat64):
		return TreeFloat(n.Float)
	case KindList:
		items := make([]Tree, len(n.List))
		for i, e := range n.List {
			t, err := e.tree(fmt.Sprintf("%s[%d]", path, i), depth+1)
			if err != nil {
				return Tree{}, err
			}
			items[i] = t
		}
		return TreeList(items...), nil
	case KindObject:
		fields := make([]Field, len(n.Fields))
		for i, f := range n.Fields {
			t, err := f.Value.tree(path+"."+f.Key, depth+1)
			if err != nil {
				return Tree{}, err
			}
			fields[i] = Field{Key: f.Key, Value: t}
		}
		return TreeObject(fields...)
	}
	return Tree{}, fmt.Errorf("%s: unknown value kind %d", path, n.Kind)
}

func encodeFormat2(ver version.Version, data map[string]Tree) ([]byte, error) {
	file := prefsFile{Version: ver.String(), Entries: make([]prefsEntry, 0, len(data))}
	for k, v := range data {
		// Keys are validated and normalised as vars keys.
		key, err := vars.ParseKey(k)
		if err != nil {
			return nil, err
		}
		if v.kind == KindInvalid {
			return nil, fmt.Errorf("%w: key %q has an invalid value", ErrPreferences, k)
		}
		file.Entries = append(file.Entries, prefsEntry{Key: key, Value: nodeFromTree(v)})
	}
	slices.SortFunc(file.Entries, func(a, b prefsEntry) int {
		switch {
		case a.Key < b.Key:
			return -1
		case a.Key > b.Key:
			return 1
		}
		return 0
	})
	var buf bytes.Buffer
	buf.WriteString(prefsMarker)
	buf.WriteByte(prefsFormat2)
	if err := gob.NewEncoder(&buf).Encode(file); err != nil {
		return nil, fmt.Errorf("%w: failed to encode preferences (format 2): %s", ErrPreferences, err)
	}
	return buf.Bytes(), nil
}

func decodeFormat2(data []byte) (version.Version, map[string]Tree, error) {
	if len(data) <= len(prefsMarker) {
		return "", nil, fmt.Errorf("%w: truncated preferences: marker is followed by no format number (data length: %d)", ErrPreferences, len(data))
	}
	if n := data[len(prefsMarker)]; n != prefsFormat2 {
		return "", nil, fmt.Errorf("%w: unknown preferences format %d (this version reads formats 1 and %d)", ErrPreferences, n, prefsFormat2)
	}
	var file prefsFile
	body := data[len(prefsMarker)+1:]
	if err := gob.NewDecoder(bytes.NewReader(body)).Decode(&file); err != nil {
		// err text only: a wrapped io.EOF must not read as an empty file.
		return "", nil, fmt.Errorf("%w: failed to decode preferences (format 2): %s (data length: %d)", ErrPreferences, err, len(data))
	}
	if file.Version == "" {
		return "", nil, fmt.Errorf("%w: invalid preferences (format 2): schema version is missing", ErrPreferences)
	}
	ver, err := version.Parse(file.Version)
	if err != nil {
		return "", nil, fmt.Errorf("%w: invalid preferences (format 2): schema version %q: %s", ErrPreferences, file.Version, err)
	}
	vals := make(map[string]Tree, len(file.Entries))
	for _, e := range file.Entries {
		if e.Key == "" {
			return "", nil, fmt.Errorf("%w: invalid preferences (format 2): entry with an empty key", ErrPreferences)
		}
		if _, dup := vals[e.Key]; dup {
			return "", nil, fmt.Errorf("%w: invalid preferences (format 2): duplicate key %q", ErrPreferences, e.Key)
		}
		t, err := e.Value.tree("key "+e.Key, 0)
		if err != nil {
			return "", nil, fmt.Errorf("%w: invalid preferences (format 2): %s", ErrPreferences, err)
		}
		vals[e.Key] = t
	}
	return ver, vals, nil
}
