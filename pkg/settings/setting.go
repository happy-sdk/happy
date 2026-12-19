// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package settings

import (
	"fmt"
	"reflect"

	"github.com/happy-sdk/happy/pkg/i18n"
	"github.com/happy-sdk/happy/pkg/vars"
	"golang.org/x/text/language"
)

type Mutability uint8

const (
	// SettingImmutable can not be changed on runtime.
	SettingImmutable Mutability = 254
	// SettingOnce can be set only once on runtime.
	// When changed typically requires a reload of application.
	SettingOnce Mutability = 253
	// SettingMutable can be changed on runtime.
	SettingMutable Mutability = 252
)

// String returns the name of the mutability.
func (m Mutability) String() string {
	switch m {
	case SettingImmutable:
		return "immutable"
	case SettingOnce:
		return "once"
	case SettingMutable:
		return "mutable"
	}
	return "unknown"
}

type SettingSpec struct {
	IsSet      bool
	Kind       Kind
	Key        string
	Default    string
	Mutability Mutability
	Value      string
	Required   bool
	Persistent bool
	// Unmarchaler and Marchaler are misspelled (Unmarshaler/Marshaler) but are
	// public API and kept for compatibility.
	Unmarchaler Unmarshaller
	Marchaler   Marshaller
	Settings    *Blueprint
	Secret      bool // true if field has secret:"true" tag
	// Item describes the items of a list (Kind == KindList); nil otherwise.
	Item *ItemSchema
	// Merge tells how sources of a list of plain values merge.
	Merge      MergeMode
	validators []validator
	i18n       map[language.Tag]string
	isI18n     bool   // true if field has i18n:"true" tag
	i18nKey    string // the i18n key to use for translation
}

// Validate reports whether the spec itself is well formed.
func (s SettingSpec) Validate() error {
	if s.Mutability > SettingImmutable || s.Mutability < SettingMutable {
		return fmt.Errorf("%w: invalid mutability setting %d for %s", ErrSpec, s.Mutability, s.Key)
	}
	if s.Kind == KindList && s.Item == nil {
		return fmt.Errorf("%w: list %s has no item schema", ErrSpec, s.Key)
	}
	return nil
}

// specListFromField sets the list parts of spec from field: the item schema
// of a List and the merge mode of a list of plain values.
func specListFromField(spec *SettingSpec, field reflect.StructField) error {
	switch spec.Kind {
	case KindList:
		is, mm, err := listItemSchema(spec.Key, field)
		if err != nil {
			return fmt.Errorf("%w: %s", ErrBlueprint, err)
		}
		spec.Item, spec.Merge = is, mm
	case KindStringSlice:
		mm, err := parseMerge(field.Tag, true)
		if err != nil {
			return fmt.Errorf("%w: setting %q: %s", ErrBlueprint, spec.Key, err)
		}
		spec.Merge = mm
	default:
		_, err := parseMerge(field.Tag, false)
		return fmt.Errorf("%w: setting %q: %s", ErrBlueprint, spec.Key, err)
	}
	return nil
}

// checkListDefault refuses a default of another item type for a list; a nil
// value is not checked here.
func (s SettingSpec) checkListDefault(key string, value Value) error {
	if s.Item == nil || value == nil {
		return nil
	}
	if lt, ok := value.(listType); ok && lt.itemType() != s.Item.typ {
		return fmt.Errorf("%w: list %q: default has item type %s, want %s", ErrBlueprint, key, lt.itemType(), s.Item.typ)
	}
	if err := s.Item.validateDefault(key, value.String()); err != nil {
		return err
	}
	return nil
}

// ValidateValue checks value against the spec's kind and validators.
func (s SettingSpec) ValidateValue(value string) error {
	s.Value = value
	setting, err := s.setting()
	if err != nil {
		return err
	}
	for _, v := range s.validators {
		if err := v.fn(setting); err != nil {
			return fmt.Errorf("%s: %s", v.desc, err.Error())
		}
	}
	return nil
}

// Setting builds a Setting from the spec, using lang for i18n lookups.
func (s SettingSpec) Setting(lang language.Tag) (Setting, error) {
	setting, err := s.setting()
	if err != nil {
		return setting, err
	}
	if s.i18n != nil {

		if desc, ok := s.i18n[lang]; ok {
			setting.desc = desc
		}
	}
	return setting, nil
}

func (s SettingSpec) setting() (Setting, error) {
	setting := Setting{
		key:        s.Key,
		kind:       s.Kind,
		isSet:      s.IsSet,
		mutability: s.Mutability,
		persistent: s.Persistent,
		desc:       s.i18n[language.English],
		isI18n:     s.isI18n,
		i18nKey:    s.i18nKey,
		isSecret:   s.Secret,
		source:     SourceDefault,
	}

	var err error
	vk := vars.Kind(s.Kind)
	if s.Kind == KindList {
		vk = vars.KindString // held as canonical JSON until lists are typed in Setting
	}
	setting.vv, err = vars.NewAs(s.Key, s.Value, true, vk)
	if err != nil {
		return Setting{}, fmt.Errorf("%w: key(%s)  %s", ErrProfile, s.Key, err.Error())
	}
	if s.Kind == KindList && s.Item != nil {
		setting.item = s.Item
		t, err := s.Item.listFromString(s.Key, s.Value)
		if err != nil {
			return Setting{}, fmt.Errorf("%w: %s", ErrProfile, err.Error())
		}
		if err := setting.setTree(t); err != nil {
			return Setting{}, fmt.Errorf("%w: key(%s)  %s", ErrProfile, s.Key, err.Error())
		}
	}
	setting.dvv, err = vars.NewAs(s.Key, s.Default, true, vk)
	if err != nil {
		return Setting{}, fmt.Errorf("%w: key(%s)  %s", ErrProfile, s.Key, err.Error())
	}
	return setting, nil
}

type Setting struct {
	key        string
	vv         vars.Variable
	tree       Tree        // value of a list, never changed in place
	item       *ItemSchema // item schema of a list
	dvv        vars.Variable
	source     string              // name of the winning source
	prov       map[string]itemProv // provenance of list items by id, never changed in place
	kind       Kind
	isSet      bool
	mutability Mutability
	persistent bool
	desc       string
	isI18n     bool   // true if this setting uses i18n
	i18nKey    string // the i18n key to use for translation
	isSecret   bool   // true if this setting is marked as secret via struct tag
}

// String returns the setting value as a string.
func (s Setting) String() string {
	return s.vv.String()
}

// Display returns the translated value for display purposes.
// If the setting uses i18n and i18n is initialized, it returns the translated string.
// Otherwise, it returns the raw value (same as String()).
// For Persistent settings that are user-defined (isSet=true), i18n is not applied.
func (s Setting) Display() string {
	if !s.isI18n || s.i18nKey == "" {
		return s.vv.Display()
	}

	// Don't apply i18n to user-defined Persistent settings
	if s.persistent && s.isSet {
		return s.vv.Display()
	}

	// Try to resolve via i18n if available
	// This uses a build-tagged helper function
	translated := resolveI18n(s.i18nKey)
	// If translation was found (different from key), use it
	// Otherwise, if the value itself is the i18n key, return the translation attempt
	// (which might be the key if not found, but i18n.T() will try fallback)
	if translated != s.i18nKey {
		return translated
	}

	// If translation not found and value is the i18n key, return the translation attempt
	// (i18n.T() already tried fallback, so this is the best we can do)
	rawValue := s.vv.String()
	if rawValue == s.i18nKey {
		return translated
	}

	return s.vv.Display()
}

// Key returns the setting key.
func (s Setting) Key() string {
	return s.key
}

// IsSet reports whether the value was set explicitly rather than defaulted.
func (s Setting) IsSet() bool {
	return s.isSet
}

// Value returns the current value.
func (s Setting) Value() vars.Variable {
	return s.vv
}

// Default returns the default value.
func (s Setting) Default() vars.Variable {
	return s.dvv
}

// Kind returns the value kind of the setting.
func (s Setting) Kind() Kind {
	return s.kind
}

// Persistent reports whether the setting is saved in preferences.
func (s Setting) Persistent() bool {
	return s.persistent
}

// Mutability returns when the setting may be changed.
func (s Setting) Mutability() Mutability {
	return s.mutability
}

// Description returns the setting description.
func (s Setting) Description() string {
	return s.desc
}

// IsSecret reports whether this setting has been marked as secret via struct tag.
// Secrets are intended to be redacted by higher-level tooling (e.g. CLI config commands).
func (s Setting) IsSecret() bool {
	return s.isSecret
}

// IsI18n returns true if this setting uses i18n translation.
func (s Setting) IsI18n() bool {
	return s.isI18n
}

// I18nKey returns the i18n key for this setting, or empty string if not using i18n.
func (s Setting) I18nKey() string {
	return s.i18nKey
}

// resolveI18n resolves an i18n key to a translated string using the i18n package.
func resolveI18n(key string) string {
	return i18n.T(key)
}

// UnmarshalValue decodes data into v using v's UnmarshalSetting.
func UnmarshalValue[T Value](data []byte, v T) error {
	return v.UnmarshalSetting(data)
}
