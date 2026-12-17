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
		name:   name,
		schema: *s,
		lang:   language.English,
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

func (s *Schema) setID() {
	// Generate the ID using SHA-256 on the combined package path and execution mode.
	data := s.pkgSettingsStructName + "-" + s.module + "-" + s.mode.String()
	hash := sha256.Sum256([]byte(data))
	s.id = fmt.Sprintf("%x", hash)
}
