// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package settings

import (
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/happy-sdk/happy/pkg/version"
	"golang.org/x/text/language"
)

var (
	ErrSchema = errors.New("schema")
)

type Schema struct {
	id                    string
	pkgSettingsStructName string
	module                string
	mode                  ExecutionMode
	version               version.Version
	settings              map[string]SettingSpec
	migrations            map[string]string
}

func (s *Schema) set(key string, spec SettingSpec) error {
	if s.settings == nil {
		s.settings = make(map[string]SettingSpec)
	}
	if err := spec.Validate(); err != nil {
		return err
	}
	s.settings[key] = spec
	return nil
}

// Profile creates the profile name from the schema, applying pref when not nil.
//
// Keys in pref that name an immutable setting are ignored, as Profile.Set
// would reject them: the declared default is kept. Non-persistent settings
// that are mutable or settable once are still applied.
// Keys that match no setting (after migrations) still return an error
// wrapping ErrProfile.
//
// pref is not modified: preferences without a schema version are accepted
// as if bound to the schema's version, but keep their empty version.
func (s *Schema) Profile(name string, pref *Preferences) (*Profile, error) {
	profile := &Profile{
		name:    name,
		schema:  *s,
		lang:    language.English,
		own:     name,
		replace: true,
	}

	if pref != nil {
		prefVersion := pref.version
		if prefVersion == "" {
			prefVersion = s.version
		}
		if version.Compare(prefVersion, s.version) != 0 {
			return nil, fmt.Errorf("%w: schema supports version %s, provided preferences version %s", ErrPreferences, s.version.String(), prefVersion.String())
		}
	}

	if err := profile.load(pref); err != nil {
		return nil, err
	}

	return profile, nil
}

// Source is a named set of saved values. Sources are layered by
// Schema.LayeredProfile.
type Source struct {
	Name        string
	Preferences *Preferences
}

// SourceDefault is the name of the implicit first source: the defaults of
// the schema.
const SourceDefault = "default"

// LayeredProfile creates the profile name from the schema and the sources,
// ordered from the lowest to the highest priority. The defaults of the schema
// are the implicit first source, named "default". The last source is the
// writable one of the profile: values changed on it come from it and only they
// are saved by Profile.Preferences. Without sources the profile name is the
// name of the writable source.
//
// Per key a scalar is taken from the last source that sets it; a list of
// objects is merged by the id field of its items, an item field by field; a
// list of plain values follows its merge tag. A source cannot remove an item of
// a lower one. Setting.Source tells where a value came from. Keys of an
// immutable setting are ignored and unknown keys are errors, as in Profile.
func (s *Schema) LayeredProfile(name string, sources ...Source) (*Profile, error) {
	seen := map[string]bool{SourceDefault: true}
	for i, src := range sources {
		if src.Name == "" {
			return nil, fmt.Errorf("%w: source %d has no name", ErrProfile, i)
		}
		if seen[src.Name] {
			return nil, fmt.Errorf("%w: source name %q is used twice or reserved", ErrProfile, src.Name)
		}
		seen[src.Name] = true
		if pref := src.Preferences; pref != nil && pref.version != "" && version.Compare(pref.version, s.version) != 0 {
			return nil, fmt.Errorf("%w: schema supports version %s, source %q has preferences version %s", ErrPreferences, s.version.String(), src.Name, pref.version.String())
		}
	}
	profile := &Profile{name: name, schema: *s, lang: language.English, own: name}
	if len(sources) > 0 {
		profile.own = sources[len(sources)-1].Name
	}
	if err := profile.loadLayers(sources); err != nil {
		return nil, err
	}
	return profile, nil
}

func (s *Schema) setID() {
	// Generate the ID using SHA-256 on the combined package path and execution mode.
	data := s.pkgSettingsStructName + "-" + s.module + "-" + s.mode.String()
	hash := sha256.Sum256([]byte(data))
	s.id = fmt.Sprintf("%x", hash)
}
