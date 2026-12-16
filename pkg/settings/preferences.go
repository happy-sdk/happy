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

	"github.com/happy-sdk/happy/pkg/vars"
	"github.com/happy-sdk/happy/pkg/version"
)

type Preferences struct {
	version version.Version
	data    map[string]string
}

// NewPreferences returns empty Preferences bound to schemaVersion.
func NewPreferences(schemaVersion version.Version) *Preferences {
	p := &Preferences{
		data:    make(map[string]string),
		version: schemaVersion,
	}
	return p
}

// Set stores value under key. The zero value of Preferences is ready to use.
func (p *Preferences) Set(key, value string) {
	if p.data == nil {
		p.data = make(map[string]string)
	}
	p.data[key] = value
}

// SchemaVersion returns the schema version the preferences are bound to.
func (p *Preferences) SchemaVersion() version.Version {
	return p.version
}

// GobDecode implements gob.GobDecoder.
func (p *Preferences) GobDecode(data []byte) error {
	var (
		temp []string
	)

	// Handle empty file - return empty preferences
	if len(data) == 0 {
		p.data = make(map[string]string)
		p.version = version.Version("v1.0.0")
		return nil
	}

	// Don't trim data - gob encoding is binary and trimming would corrupt it
	buf := bytes.NewBuffer(data)
	decoder := gob.NewDecoder(buf)
	if err := decoder.Decode(&temp); err != nil {
		if errors.Is(err, io.EOF) {
			// Empty or incomplete file - return empty preferences
			p.data = make(map[string]string)
			p.version = version.Version("v1.0.0")
			return nil
		}
		return fmt.Errorf("%w: failed to decode preferences: %s (data length: %d)", ErrPreferences, err.Error(), len(data))
	}

	// Split at the first "=" and keep both sides verbatim: vars parsing
	// trims values, which would change what the user saved.
	prefsMap := make(map[string]string, len(temp))
	for _, kv := range temp {
		key, val, ok := strings.Cut(kv, "=")
		if !ok || key == "" {
			return fmt.Errorf("%w: invalid preferences entry %q", ErrPreferences, kv)
		}
		prefsMap[key] = val
	}

	p.data = make(map[string]string)

	versionStr := prefsMap["version"]
	if versionStr == "" {
		p.version = version.Version("v1.0.0")
	} else {
		ver, err := version.Parse(versionStr)
		if err != nil {
			return err
		}
		p.version = ver
	}

	for k, v := range prefsMap {
		if k == "version" {
			continue
		}
		p.data[k] = v
	}

	return nil
}

// GobEncode implements gob.GobEncoder.
func (p Preferences) GobEncode() ([]byte, error) {

	data := make([]string, 0, len(p.data)+1)
	for k, v := range p.data {
		// Keys are validated and normalised as vars keys; values are
		// written verbatim.
		key, err := vars.ParseKey(k)
		if err != nil {
			return nil, err
		}
		data = append(data, key+"="+v)
	}
	slices.Sort(data)
	data = append(data, "version="+p.version.String())
	var buf bytes.Buffer
	encoder := gob.NewEncoder(&buf)
	if err := encoder.Encode(data); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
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
	p.data = data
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
