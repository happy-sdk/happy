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
	"maps"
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

	prefsMap, err := vars.ParseMapFromSlice(temp)
	if err != nil {
		return err
	}

	p.data = make(map[string]string)

	versionStr := prefsMap.Get("version").String()
	if versionStr == "" {
		p.version = version.Version("v1.0.0")
	} else {
		ver, err := version.Parse(versionStr)
		if err != nil {
			return err
		}
		p.version = ver
	}

	for v := range prefsMap.All() {
		if v.Name() == "version" {
			continue
		}
		p.data[v.Name()] = v.String()
	}

	return nil
}

// GobEncode implements gob.GobEncoder.
func (p Preferences) GobEncode() ([]byte, error) {

	dataMap := vars.NewMap()
	for k, v := range p.data {
		if err := dataMap.Store(k, v); err != nil {
			return nil, err
		}
	}
	if err := dataMap.Store("version", p.version.String()); err != nil {
		return nil, err
	}

	data := dataMap.ToKeyValSlice()
	var buf bytes.Buffer
	encoder := gob.NewEncoder(&buf)
	if err := encoder.Encode(data); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// UnmarshalJSON implements json.Unmarshaler.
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
	p.version = ver
	p.data = make(map[string]string)

	for rootKey, rootRawValue := range prefs {
		if rootKey == "version" {
			continue
		}

		var rootValueAny any
		if err := json.Unmarshal(rootRawValue, &rootValueAny); err != nil {
			return err
		}

		if obj, ok := rootValueAny.(map[string]any); ok {
			data, err := parseNested(rootKey, obj)
			if err != nil {
				return err
			}
			maps.Copy(p.data, data)
			continue
		}
		s, err := jsonValueToString(rootValueAny)
		if err != nil {
			return fmt.Errorf("%w: %s: %w", ErrPreferences, rootKey, err)
		}
		p.data[rootKey] = s
	}

	return nil
}

func parseNested(key string, obj map[string]any) (map[string]string, error) {
	data := make(map[string]string)
	for k, v := range obj {
		subKey := fmt.Sprintf("%s.%s", key, k)
		if sub, ok := v.(map[string]any); ok {
			// keys returned are already fully qualified with subKey.
			sdata, err := parseNested(subKey, sub)
			if err != nil {
				return nil, err
			}
			maps.Copy(data, sdata)
			continue
		}
		s, err := jsonValueToString(v)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrPreferences, subKey, err)
		}
		data[subKey] = s
	}
	return data, nil
}

// jsonValueToString converts a decoded JSON scalar or array of scalars to its
// string form. Arrays use the StringSlice encoding (elements joined by "\x1f").
func jsonValueToString(v any) (string, error) {
	arr, ok := v.([]any)
	if !ok {
		val, err := vars.NewValue(v)
		if err != nil {
			return "", err
		}
		return val.String(), nil
	}
	elems := make([]string, len(arr))
	for i, e := range arr {
		switch e.(type) {
		case string, float64, bool:
		default:
			return "", fmt.Errorf("unsupported array element %d of type %T", i, e)
		}
		val, err := vars.NewValue(e)
		if err != nil {
			return "", err
		}
		elems[i] = val.String()
	}
	return strings.Join(elems, "\x1f"), nil
}
