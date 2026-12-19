// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package settings

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"runtime"
	"strings"

	"github.com/happy-sdk/happy/pkg/version"
	"golang.org/x/text/language"
)

var (
	ErrBlueprint = errors.New("settings blueprint")
)

type Blueprint struct {
	name                  string
	mode                  ExecutionMode
	pkgSettingsStructName string
	// module string
	// lang   language.Tag // default language
	specs      map[string]SettingSpec
	errs       []error
	groups     map[string]*Blueprint
	migrations map[string]string
}

type groupSettings struct{}

// Blueprint returns the blueprint built from the settings group.
func (g groupSettings) Blueprint() (*Blueprint, error) {
	return New(g)
}

// PackageSettingsStructName returns the name of the settings struct used for the package.
func (b *Blueprint) PackageSettingsStructName() string {
	return b.pkgSettingsStructName
}

// AddSpec adds spec to the blueprint.
func (b *Blueprint) AddSpec(spec SettingSpec) error {
	if b.specs == nil {
		b.specs = make(map[string]SettingSpec)
	}
	if b.groups == nil {
		b.groups = make(map[string]*Blueprint)
	}
	if err := spec.Validate(); err != nil {
		return err
	}
	if strings.Contains(spec.Key, ".") {
		group, skey, _ := strings.Cut(spec.Key, ".")
		g, ok := b.groups[group]
		if !ok {
			if err := b.Extend(group, groupSettings{}); err != nil {
				return fmt.Errorf("%w: extending %s %s", ErrBlueprint, b.pkgSettingsStructName, err.Error())
			}
			return b.AddSpec(spec)
		}
		spec.Key = skey
		return g.AddSpec(spec)
	}
	if spec.Settings != nil {
		if _, ok := b.groups[spec.Key]; ok {
			return fmt.Errorf("%w: group %s already exists", ErrBlueprint, spec.Key)
		}
		b.groups[spec.Key] = spec.Settings
	}
	b.specs[spec.Key] = spec
	return nil
}

// Migrate maps the old key keyfrom to keyto.
func (b *Blueprint) Migrate(keyfrom, keyto string) error {
	if b.migrations == nil {
		b.migrations = make(map[string]string)
	}
	if to, ok := b.migrations[keyfrom]; ok {
		return fmt.Errorf("%w: adding migration from %s to %s. from %s to %s already exists", ErrBlueprint, keyfrom, keyto, keyfrom, to)
	}
	b.migrations[keyfrom] = keyto
	return nil
}

func settingSpecFromField(field reflect.StructField, value reflect.Value) (SettingSpec, error) {
	spec := SettingSpec{}

	var persistent string
	spec.Key, persistent, _ = strings.Cut(field.Tag.Get("key"), ",")

	if persistent == "save" {
		spec.Persistent = true
	}

	// Use struct field name converted to dot.separated.format if 'key' tag is not present
	if spec.Key == "" {
		spec.Key = toUndersCoreSeparated(field.Name)
	}

	if fieldImplementsSettings(field) {
		spec.Mutability = SettingImmutable
		spec.IsSet = true
		spec.Kind = KindSettings

		// Handle nested settings
		var (
			err    error
			nested Settings
		)
		if value.Kind() == reflect.Pointer {
			// If the value is a nil pointer, initialize it
			if value.IsNil() {
				value.Set(reflect.New(value.Type().Elem()))
			}
			nested = value.Interface().(Settings)
		} else {
			nested = value.Addr().Interface().(Settings)
		}
		// The group's own Blueprint defines its validators, migrations and
		// defaults. A group whose Blueprint returns nothing is built from its fields.
		spec.Settings, err = nested.Blueprint()
		if err == nil && spec.Settings == nil {
			spec.Settings, err = New(nested)
		}

		if err != nil {
			return spec, err
		}
	} else if fieldImplementsSetting(field) {
		// Required only when the tag is present and empty or "true".
		if req, ok := field.Tag.Lookup("required"); ok {
			spec.Required = req == "" || req == "true"
		}

		mutation := field.Tag.Get("mutation")
		switch mutation {
		case "once":
			spec.Mutability = SettingOnce
		case "mutable":
			spec.Mutability = SettingMutable
		default:
			if spec.Persistent {
				spec.Mutability = SettingOnce
			} else {
				spec.Mutability = SettingImmutable
				spec.IsSet = true
			}
		}

		kindGetterMethod := value.MethodByName("SettingKind")
		if kindGetterMethod.IsValid() {
			results := kindGetterMethod.Call(nil)
			if len(results) != 1 {
				return spec, fmt.Errorf("field %q must implement either Setting or Settings interface", spec.Key)
			}
			spec.Kind = results[0].Interface().(Kind)
		} else {
			spec.Kind = KindString
		}

		desc := field.Tag.Get("desc")
		if desc != "" {
			if spec.i18n == nil {
				spec.i18n = make(map[language.Tag]string)
			}
			spec.i18n[language.English] = desc
		}

		// Check for i18n tag
		if field.Tag.Get("i18n") == "true" {
			spec.isI18n = true
		}

		// Check for secret tag
		if field.Tag.Get("secret") == "true" {
			spec.Secret = true
		}

		if _, ok := field.Tag.Lookup("merge"); ok || spec.Kind == KindList {
			if err := specListFromField(&spec, field); err != nil {
				return spec, err
			}
		}

		spec.Default = field.Tag.Get("default")
		if spec.Kind == KindList && spec.Default != "" {
			return spec, fmt.Errorf("%w: list %q: the default of a list comes from Go (the field value or Blueprint.SetDefault), not from a tag", ErrBlueprint, spec.Key)
		}
		if spec.Kind == KindBool && (spec.Default != "" && spec.Default != "false") {
			return spec, fmt.Errorf("boolean field %q can have default value only false", spec.Key)
		}

		if isFieldSet(value) {
			// if the field is set by the developer, then set it as the default value
			val := getStringValue(value)
			spec.Value = val
			spec.Default = val
		} else {
			spec.Value = spec.Default
		}

		if spec.Item != nil {
			if err := spec.Item.validateDefault(spec.Key, spec.Default); err != nil {
				return spec, err
			}
		}

		// A zero value is a legitimate unset state: numeric kinds cannot parse
		// the empty string, so store the marshalled zero value instead.
		if spec.Value == "" && value.CanAddr() &&
			(spec.Kind == KindInt || spec.Kind == KindUint || spec.Kind == KindDuration) {
			if m, ok := value.Addr().Interface().(Marshaller); ok {
				zero, err := m.MarshalSetting()
				if err != nil {
					return spec, fmt.Errorf("field %q: marshal zero value: %w", spec.Key, err)
				}
				spec.Value = string(zero)
				spec.Default = spec.Value
				spec.IsSet = false
			}
		}

		// Determine i18n key if this field uses i18n
		if spec.isI18n {
			// If value/default is explicitly set and non-empty, use it as i18n key
			// Otherwise, infer from the resolved settings key
			if spec.Value != "" && spec.Value != "0" {
				spec.i18nKey = spec.Value
			} else if spec.Default != "" && spec.Default != "0" {
				spec.i18nKey = spec.Default
			} else {
				// Infer i18n key from resolved settings key
				spec.i18nKey = spec.Key
			}
		}

		// Check if value implements Marshaller and Unmarshaller
		if value.CanAddr() {
			ptr := value.Addr().Interface()
			if unmarshaller, ok := ptr.(Unmarshaller); ok {
				spec.Unmarchaler = unmarshaller
			}
			if marshaller, ok := ptr.(Marshaller); ok {
				spec.Marchaler = marshaller
			}
		}
		if spec.Unmarchaler == nil || spec.Marchaler == nil {
			return spec, fmt.Errorf("field %q must implement settings.Value interface (both UnmarshalSetting and MarshalSetting methods required)", spec.Key)
		}
	} else {
		err := fmt.Errorf("field %q must implement either settings.Settings or settings.Value interface", spec.Key)
		return spec, err
	}

	return spec, nil
}

type validator struct {
	desc string
	fn   func(s Setting) error
}

// AddValidator registers fn to validate values of key; desc prefixes its errors.
func (b *Blueprint) AddValidator(key, desc string, fn func(s Setting) error) {
	spec, ok := b.specs[key]
	if !ok {
		gname, skey, found := strings.Cut(key, ".")
		if found {
			group, ok := b.groups[gname]
			if ok {
				group.AddValidator(skey, desc, fn)
				return
			}
		}

		b.errs = append(b.errs, fmt.Errorf("%w: %s not found to add validator", ErrBlueprint, key))
		return
	}
	if len(desc) == 0 {
		desc = fmt.Sprintf("%s validator", key)
	}
	spec.validators = append(b.specs[key].validators, validator{
		desc: desc,
		fn:   fn,
	})
	b.specs[key] = spec
}

// Describe sets the description of key for lang.
func (b *Blueprint) Describe(key string, lang language.Tag, description string) {

	spec, ok := b.specs[key]
	if !ok {
		gname, skey, found := strings.Cut(key, ".")
		if found {
			group, ok := b.groups[gname]
			if ok {
				group.Describe(skey, lang, description)
				return
			}
		}
		b.errs = append(b.errs, fmt.Errorf("%w: %s not found to add description", ErrBlueprint, key))
		return
	}

	if spec.i18n == nil {
		spec.i18n = make(map[language.Tag]string)
	}

	// check does language exist already
	if v, ok := spec.i18n[lang]; ok {
		b.errs = append(b.errs, fmt.Errorf("%w: %s already described in %s: %s", ErrBlueprint, key, lang, v))
		return
	}
	spec.i18n[lang] = description
	b.specs[key] = spec
}

// GetSpec returns the spec for key. Nested keys use dot notation ("group.key").
// The key of a nested settings group itself ("group") returns the spec stored
// for the group, with Kind == KindSettings. A missing group or key returns an
// error naming the key and the blueprint.
func (b *Blueprint) GetSpec(key string) (SettingSpec, error) {
	if group, skey, nested := strings.Cut(key, "."); nested {
		g, ok := b.groups[group]
		if !ok {
			return SettingSpec{}, fmt.Errorf("%w: no settings group %q found in %s (key %q)", ErrBlueprint, group, b.describe(), key)
		}
		spec, err := g.GetSpec(skey)
		if err != nil {
			return spec, fmt.Errorf("group %q: %w", group, err)
		}
		return spec, nil
	}

	spec, ok := b.specs[key]
	if !ok {
		return spec, fmt.Errorf("%w: no settings group or key %q found in %s", ErrBlueprint, key, b.describe())
	}
	return spec, nil
}

// describe returns a printable identity of the blueprint without empty parts.
func (b *Blueprint) describe() string {
	switch {
	case b.name != "" && b.pkgSettingsStructName != "":
		return fmt.Sprintf("%s (%s)", b.name, b.pkgSettingsStructName)
	case b.name != "":
		return b.name
	case b.pkgSettingsStructName != "":
		return b.pkgSettingsStructName
	}
	return "settings blueprint"
}

// SetDefault sets the default of key from value.
func (b *Blueprint) SetDefault(key string, value Value) error {
	if strings.Contains(key, ".") {
		group, skey, _ := strings.Cut(key, ".")
		g, ok := b.groups[group]
		if !ok {
			return fmt.Errorf("%w: SetDefault group %s not found", ErrBlueprint, group)
		}
		return g.SetDefault(skey, value)
	}
	spec, ok := b.specs[key]
	if !ok {
		return fmt.Errorf("%w: SetDefault key %s not found", ErrBlueprint, key)
	}
	if err := spec.checkListDefault(key, value); err != nil {
		return err
	}
	spec.Default = value.String()
	if spec.Value == "" || spec.Value == "0" {
		spec.Value = value.String()
	}
	b.specs[key] = spec
	return nil
}

// SetDefaultFromString sets the default of key from a string.
func (b *Blueprint) SetDefaultFromString(key string, value string) error {
	if strings.Contains(key, ".") {
		group, skey, _ := strings.Cut(key, ".")
		g, ok := b.groups[group]
		if !ok {
			return fmt.Errorf("%w: SetDefault group %s not found", ErrBlueprint, group)
		}
		return g.SetDefaultFromString(skey, value)
	}
	spec, ok := b.specs[key]
	if !ok {
		return fmt.Errorf("%w: SetDefault key %s not found", ErrBlueprint, key)
	}
	if err := spec.checkListDefault(key, nil); err != nil {
		return err
	}
	if spec.Item != nil {
		if err := spec.Item.validateDefault(key, value); err != nil {
			return err
		}
	}
	spec.Default = value
	if spec.Value == "" || spec.Value == "0" {
		spec.Value = value
	}
	b.specs[key] = spec

	return nil
}

// Extend adds ext as nested settings group.
func (b *Blueprint) Extend(group string, ext Settings) (err error) {

	if ext == nil {
		return fmt.Errorf("%w: extending %s with nil", ErrBlueprint, group)
	}

	var exptbp *Blueprint
	var berr error

	// Attempt to call Blueprint with panic recovery
	func() {
		defer func() {
			if r := recover(); r != nil {
				// Panic occurred, treat it as Blueprint being not safely callable
				berr = fmt.Errorf("failed to call Blueprint safely: %v", r)
			}
		}()

		exptbp, err = ext.Blueprint()
	}()

	// Check if there was an error or panic during Blueprint call
	if err != nil {
		return fmt.Errorf("%w: extending %s with error: %s", ErrBlueprint, b.pkgSettingsStructName, err)
	}

	// Check if there was an error or panic during Blueprint call
	if berr != nil {
		exptbp, err = New(ext)
		if err != nil {
			return fmt.Errorf("%w: extending %s with error: %s", ErrBlueprint, b.pkgSettingsStructName, err)
		}
	}
	if exptbp == nil {
		// Handle the case where Blueprint does not return an expected value
		return fmt.Errorf("%w: Blueprint returned a nil value for group %s", ErrBlueprint, group)
	}

	if group == "" {
		return b.merge(exptbp)
	}

	exptbp.name = group
	if b.groups == nil {
		b.groups = make(map[string]*Blueprint)
	}
	if _, ok := b.groups[group]; ok {
		return fmt.Errorf("%w: group %s already exists, cannot extend with %s", ErrBlueprint, group, exptbp.pkgSettingsStructName)
	}
	b.groups[group] = exptbp

	return nil
}

// merge adds the settings, groups and migrations of other to b under their
// own keys. A key or group b already has is an error and leaves b unchanged.
func (b *Blueprint) merge(other *Blueprint) error {
	for k := range other.specs {
		if _, ok := b.specs[k]; ok {
			return fmt.Errorf("%w: setting %s already exists, cannot extend with %s", ErrBlueprint, k, other.pkgSettingsStructName)
		}
	}
	for g := range other.groups {
		if _, ok := b.groups[g]; ok {
			return fmt.Errorf("%w: group %s already exists, cannot extend with %s", ErrBlueprint, g, other.pkgSettingsStructName)
		}
	}
	if b.specs == nil {
		b.specs = make(map[string]SettingSpec, len(other.specs))
	}
	if b.groups == nil {
		b.groups = make(map[string]*Blueprint, len(other.groups))
	}
	if b.migrations == nil && len(other.migrations) > 0 {
		b.migrations = make(map[string]string, len(other.migrations))
	}
	for k, spec := range other.specs {
		b.specs[k] = spec
	}
	for g, group := range other.groups {
		b.groups[g] = group
	}
	for from, to := range other.migrations {
		b.migrations[from] = to
	}
	b.errs = append(b.errs, other.errs...)
	return nil
}

// Schema compiles the blueprint into a Schema for module at version.
func (b *Blueprint) Schema(module string, version version.Version) (Schema, error) {

	if b.errs != nil {
		return Schema{}, fmt.Errorf("%w: %s", ErrBlueprint, errors.Join(b.errs...))
	}
	s := Schema{
		version:               version,
		mode:                  b.mode,
		pkgSettingsStructName: b.pkgSettingsStructName,
		module:                module,
		settings:              make(map[string]SettingSpec),
		migrations:            make(map[string]string, len(b.migrations)),
	}
	maps.Copy(s.migrations, b.migrations)
	s.setID()

	for k, v := range b.specs {
		if v.Settings != nil {
			sschema, err := v.Settings.Schema(module, version)
			if err != nil {
				return s, err
			}
			for sk, sv := range sschema.settings {
				key := fmt.Sprintf("%s.%s", k, sk)
				sv.Key = key
				if err := s.set(key, sv); err != nil {
					return s, err
				}
			}
			s.addMigrations(k, sschema.migrations)

		} else {
			if err := s.set(k, v); err != nil {
				return s, err
			}
		}
	}

	if b.groups != nil {
		for gname, group := range b.groups {
			gshema, err := group.Schema(module, version)
			if err != nil {
				return s, err
			}
			for k, v := range gshema.settings {
				key := fmt.Sprintf("%s.%s", gname, k)
				v.Key = key
				if err := s.set(key, v); err != nil {
					return s, err
				}
			}
			s.addMigrations(gname, gshema.migrations)
		}
	}
	return s, nil
}

// addMigrations adds the migrations of a group or nested settings under its
// prefix, on both the old and the new key. Migrations declared on the
// blueprint itself take precedence.
func (s *Schema) addMigrations(prefix string, migrations map[string]string) {
	for from, to := range migrations {
		from = prefix + "." + from
		if _, ok := s.migrations[from]; ok {
			continue
		}
		s.migrations[from] = prefix + "." + to
	}
}

func setPKG(mode ExecutionMode) string {
	pc, _, _, ok := runtime.Caller(2)
	if !ok {
		return "unknown"
	}

	fn := runtime.FuncForPC(pc)
	if fn == nil {
		return "unknown"
	}

	fnName := fn.Name()
	var pkgPath string

	lastDotIndex := strings.LastIndex(fnName, ".")
	if lastDotIndex == -1 {
		pkgPath = fnName
	} else {
		pkgPath = fnName[:lastDotIndex]
	}

	// In test mode, the path may include "_test" suffix, which we should strip.
	if mode == ModeTesting {
		pkgPath, _, _ = strings.Cut(pkgPath, "_test")
	}

	return pkgPath
}
