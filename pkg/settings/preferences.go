// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package settings

import (
	"bytes"
	"encoding/gob"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/happy-sdk/happy/pkg/version"
)

// Preferences are the saved values of a profile, by setting key. A value is a
// string for a scalar setting or a Tree for a structured one. See the package
// documentation for the saved format.
type Preferences struct {
	version version.Version
	data    map[string]Tree
}

// NewPreferences returns empty Preferences bound to schemaVersion.
func NewPreferences(schemaVersion version.Version) *Preferences {
	p := &Preferences{
		data:    make(map[string]Tree),
		version: schemaVersion,
	}
	return p
}

// Set stores the string value under key. The zero value of Preferences is
// ready to use.
func (p *Preferences) Set(key, value string) {
	if p.data == nil {
		p.data = make(map[string]Tree)
	}
	p.data[key] = TreeString(value)
}

// SetValue stores value under key. value is converted with NewTree, so
// strings, numbers, bools, lists and maps are accepted; anything else, and nil,
// is an error naming the key. On error the preferences are unchanged.
func (p *Preferences) SetValue(key string, value any) error {
	t, err := NewTree(value)
	if err != nil {
		return fmt.Errorf("%w: key %q: %w", ErrPreferences, key, err)
	}
	if p.data == nil {
		p.data = make(map[string]Tree)
	}
	p.data[key] = t
	return nil
}

// Value returns a copy of the value stored under key.
func (p *Preferences) Value(key string) (Tree, bool) {
	t, ok := p.data[key]
	return t.Clone(), ok
}

// Keys returns the keys that hold a value, sorted.
func (p *Preferences) Keys() []string {
	keys := make([]string, 0, len(p.data))
	for k := range p.data {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// SchemaVersion returns the schema version the preferences are bound to.
func (p *Preferences) SchemaVersion() version.Version {
	return p.version
}

// GobDecode implements gob.GobDecoder. It reads the typed format (format 2,
// detected by its leading marker) and the key=value list of earlier versions
// (format 1). Empty input gives empty preferences. On error p is unchanged.
func (p *Preferences) GobDecode(data []byte) error {
	if len(data) == 0 {
		p.data = make(map[string]Tree)
		p.version = version.Version("v1.0.0")
		return nil
	}
	var (
		ver  version.Version
		vals map[string]Tree
		err  error
	)
	if hasMarker(data) {
		ver, vals, err = decodeFormat2(data)
	} else {
		ver, vals, err = decodeFormat1(data)
	}
	if err != nil {
		return err
	}
	p.version, p.data = ver, vals
	return nil
}

// decodeFormat1 reads the gob []string of key=value entries.
func decodeFormat1(data []byte) (version.Version, map[string]Tree, error) {
	empty := func() (version.Version, map[string]Tree, error) {
		return version.Version("v1.0.0"), make(map[string]Tree), nil
	}
	var temp []string
	// Don't trim data - gob encoding is binary and trimming would corrupt it
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&temp); err != nil {
		if errors.Is(err, io.EOF) {
			// Empty or incomplete file - return empty preferences
			return empty()
		}
		return "", nil, fmt.Errorf("%w: failed to decode preferences (format 1): %s (data length: %d)", ErrPreferences, err.Error(), len(data))
	}

	// Split at the first "=" and keep both sides verbatim: vars parsing
	// trims values, which would change what the user saved.
	prefsMap := make(map[string]string, len(temp))
	for _, kv := range temp {
		key, val, ok := strings.Cut(kv, "=")
		if !ok || key == "" {
			return "", nil, fmt.Errorf("%w: invalid preferences entry %q", ErrPreferences, kv)
		}
		prefsMap[key] = val
	}

	ver := version.Version("v1.0.0")
	if versionStr := prefsMap["version"]; versionStr != "" {
		v, err := version.Parse(versionStr)
		if err != nil {
			return "", nil, err
		}
		ver = v
	}
	vals := make(map[string]Tree, len(prefsMap))
	for k, v := range prefsMap {
		if k == "version" {
			continue
		}
		vals[k] = TreeString(v)
	}
	return ver, vals, nil
}

// GobEncode implements gob.GobEncoder. It always writes format 2.
func (p Preferences) GobEncode() ([]byte, error) {
	return encodeFormat2(p.version, p.data)
}

// UnmarshalJSON implements json.Unmarshaler. Numbers are kept as their literal
// JSON text, so integers are never turned into floating point strings. A null
// value is an error naming the key. On error p is left unchanged.
func (p *Preferences) UnmarshalJSON(b []byte) error {
	prefs := make(map[string]jsontext.Value)
	if err := json.Unmarshal(b, &prefs); err != nil {
		return err
	}

	versionStr, ok := prefs["version"]
	if !ok {
		return ErrPreferences
	}

	var ver version.Version
	if err := json.Unmarshal(versionStr, &ver); err != nil {
		return err
	}
	data := make(map[string]string)

	for rootKey, rootRawValue := range prefs {
		if rootKey == "version" {
			continue
		}
		if err := flattenJSON(data, rootKey, rootRawValue); err != nil {
			return err
		}
	}

	p.version = ver
	p.data = make(map[string]Tree, len(data))
	for k, v := range data {
		p.data[k] = TreeString(v)
	}
	return nil
}

// flattenJSON stores raw under key in data; objects are flattened to dotted keys.
func flattenJSON(data map[string]string, key string, raw jsontext.Value) error {
	if raw.Kind() == '{' {
		var obj map[string]jsontext.Value
		if err := json.Unmarshal(raw, &obj); err != nil {
			return err
		}
		for k, v := range obj {
			if err := flattenJSON(data, key+"."+k, v); err != nil {
				return err
			}
		}
		return nil
	}
	s, err := jsonValueToString(raw)
	if err != nil {
		return fmt.Errorf("%w: %s: %w", ErrPreferences, key, err)
	}
	data[key] = s
	return nil
}

// jsonScalarToString converts a JSON scalar to its string form. Numbers keep
// their literal text.
func jsonScalarToString(raw jsontext.Value) (string, error) {
	switch raw.Kind() {
	case '"':
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", err
		}
		return s, nil
	case '0', 't', 'f':
		return string(raw), nil
	case 'n':
		return "", errors.New("null is not a valid value")
	default:
		return "", fmt.Errorf("unsupported value %q", raw.Kind())
	}
}

// jsonValueToString converts a JSON scalar or array of scalars to its
// string form. Arrays use the StringSlice encoding (elements joined by "\x1f").
func jsonValueToString(raw jsontext.Value) (string, error) {
	if raw.Kind() != '[' {
		return jsonScalarToString(raw)
	}
	var arr []jsontext.Value
	if err := json.Unmarshal(raw, &arr); err != nil {
		return "", err
	}
	elems := make([]string, len(arr))
	for i, e := range arr {
		s, err := jsonScalarToString(e)
		if err != nil {
			return "", fmt.Errorf("array element %d: %w", i, err)
		}
		elems[i] = s
	}
	return strings.Join(elems, "\x1f"), nil
}
