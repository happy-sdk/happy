// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package wsfile

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/happy-sdk/happy/pkg/settings"
)

// ErrExtension is wrapped by every error about an extension or the registry.
var ErrExtension = errors.New("wsfile extension")

// Extension is a top-level section of the workspace file or of the project
// file that a binary adds with a Go struct. The struct describes the section
// as settings (see pkg/settings) and names it with Key.
//
// Happy's own keys win: an extension cannot take a key the file already uses,
// nor a key another extension uses. NewRegistry reports it.
type Extension interface {
	settings.Settings
	// Key is the name of the section: one top-level key. It starts with a
	// letter and holds only letters, digits, '_' and '-'.
	Key() string
}

// Reserved lists the keys an extension may not take: the core top-level keys
// of the file (a plain setting counts as well as a group) and any other name
// that must stay free, such as "version".
type Reserved []string

// Registry is the checked set of extensions of one file type. The workspace
// file and the project file each have their own, built with the same code.
// A Registry does not change after NewRegistry; the order in which the
// extensions were given does not change anything it reports.
type Registry struct {
	core []string
	exts []Extension // sorted by key
}

// NewRegistry checks the extensions against core and against each other.
// Every error names the key. It fails on a nil extension, an empty or
// malformed key, a key that is in core, two extensions with one key, and a
// blueprint that does not build. All problems are returned together.
func NewRegistry(core Reserved, exts ...Extension) (*Registry, error) {
	r := &Registry{core: slices.Sorted(slices.Values(core))}
	r.core = slices.Compact(r.core)
	var errs []error
	seen := make(map[string]bool, len(exts))
	for i, ext := range exts {
		if isNil(ext) {
			errs = append(errs, fmt.Errorf("%w: extension %d is nil", ErrExtension, i))
			continue
		}
		key, err := keyOf(ext)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: extension %d (%T): %w", ErrExtension, i, ext, err))
			continue
		}
		if err := validKey(key); err != nil {
			errs = append(errs, fmt.Errorf("%w: key %q: %w", ErrExtension, key, err))
			continue
		}
		if slices.Contains(r.core, key) {
			errs = append(errs, fmt.Errorf("%w: key %q is used by the file itself or reserved", ErrExtension, key))
			continue
		}
		if seen[key] {
			errs = append(errs, fmt.Errorf("%w: key %q is defined by more than one extension", ErrExtension, key))
			continue
		}
		seen[key] = true
		if _, err := buildSchema(ext, key); err != nil {
			errs = append(errs, fmt.Errorf("%w: key %q: %w", ErrExtension, key, err))
			continue
		}
		r.exts = append(r.exts, ext)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	slices.SortFunc(r.exts, func(a, b Extension) int { return strings.Compare(a.Key(), b.Key()) })
	return r, nil
}

// Keys lists every key the file may have, sorted: the core keys and the
// extension keys. Loaders use it for the unknown-key error.
func (r *Registry) Keys() []string {
	keys := slices.Clone(r.core)
	for _, e := range r.exts {
		keys = append(keys, e.Key())
	}
	slices.Sort(keys)
	return keys
}

// Has reports whether key is the key of a registered extension.
func (r *Registry) Has(key string) bool {
	return r.Extension(key) != nil
}

// Extension returns the extension for key, or nil.
func (r *Registry) Extension(key string) Extension {
	for _, e := range r.exts {
		if e.Key() == key {
			return e
		}
	}
	return nil
}

// Extensions returns the extensions sorted by key.
func (r *Registry) Extensions() []Extension {
	return slices.Clone(r.exts)
}

// extensionRoot is the empty settings struct the sections hang from.
type extensionRoot struct{}

func (extensionRoot) Blueprint() (*settings.Blueprint, error) { return settings.New(extensionRoot{}) }

// Blueprint builds a blueprint that holds only the extension sections, each a
// group named by its key. A loader decodes the extension part of a settings
// file with the schema compiled from it.
func (r *Registry) Blueprint() (*settings.Blueprint, error) {
	bp, err := extensionRoot{}.Blueprint()
	if err != nil {
		return nil, err
	}
	for _, e := range r.exts {
		if err := bp.Extend(e.Key(), e); err != nil {
			return nil, fmt.Errorf("%w: key %q: %w", ErrExtension, e.Key(), err)
		}
	}
	return bp, nil
}

func isNil(ext Extension) bool {
	if ext == nil {
		return true
	}
	v := reflect.ValueOf(ext)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

func keyOf(ext Extension) (key string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("Key panicked: %v", r)
		}
	}()
	return ext.Key(), nil
}

func validKey(key string) error {
	if key == "" {
		return errors.New("the key is empty")
	}
	for i, r := range key {
		letter := r < unicode.MaxASCII && unicode.IsLetter(r)
		switch {
		case letter:
		case i > 0 && (r >= '0' && r <= '9' || r == '_' || r == '-'):
		default:
			return fmt.Errorf("malformed: want a letter, then letters, digits, '_' or '-' (a section is one top-level name), got %q at %d", r, i)
		}
	}
	return nil
}

// buildSchema compiles the blueprint of ext as a group named key, recovering
// from a panic in Blueprint.
func buildSchema(ext Extension, key string) (schema settings.Schema, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("blueprint panicked: %v", r)
		}
	}()
	bp, err := extensionRoot{}.Blueprint()
	if err != nil {
		return schema, err
	}
	if err := bp.Extend(key, ext); err != nil {
		return schema, err
	}
	return bp.Schema("wsfile", "v0.0.0")
}

// Section decodes the section of doc that ext names into a copy of ext and
// returns it. Settings the file does not give have the default of the
// blueprint; a section that is absent gives all defaults. A key the
// blueprint does not know, or a value of the wrong type, is an error that
// names the key path.
//
// T is a struct or a pointer to one. The fields that are setting values
// (settings.String, settings.Bool, settings.Int, ...) are filled, also those
// of nested groups; unexported fields are copied from ext as they are (a
// struct that holds its Key there keeps it). A field is
// found by its `key` tag or, without one, by its name in snake_case, as
// pkg/settings does.
//
// pkg/settings ignores a file value for a setting that is immutable, so the
// fields of a section need mutation:"mutable" or mutation:"once" to be set
// from the file. Building the blueprint may write the defaults into ext
// itself, as settings.New does.
func Section[T Extension](doc *Document, ext T) (T, error) {
	var zero T
	if isNil(ext) {
		return zero, fmt.Errorf("%w: nil extension", ErrExtension)
	}
	key, err := keyOf(ext)
	if err != nil {
		return zero, fmt.Errorf("%w: %w", ErrExtension, err)
	}
	schema, err := buildSchema(ext, key)
	if err != nil {
		return zero, fmt.Errorf("%w: key %q: %w", ErrExtension, key, err)
	}
	tree := map[string]any{}
	if n := doc.Node(key); n != nil {
		var section any
		if err := n.Decode(&section); err != nil {
			return zero, fmt.Errorf("%w: key %q: %w", ErrExtension, key, err)
		}
		if section != nil {
			tree[key] = section
		}
	}
	prefs, err := schema.Decode(tree)
	if err != nil {
		return zero, fmt.Errorf("%w: key %q: %w", ErrExtension, key, err)
	}
	profile, err := schema.LayeredProfile(key, settings.Source{Name: "file", Preferences: prefs})
	if err != nil {
		return zero, fmt.Errorf("%w: key %q: %w", ErrExtension, key, err)
	}

	target, result, err := copyOf(ext)
	if err != nil {
		return zero, fmt.Errorf("%w: key %q: %w", ErrExtension, key, err)
	}
	if err := fill(profile, key+".", target); err != nil {
		return zero, fmt.Errorf("%w: key %q: %w", ErrExtension, key, err)
	}
	return result().(T), nil
}

// copyOf returns the struct value inside a copy of ext that can be filled,
// and a function that returns the copy as the dynamic type of ext.
func copyOf(ext Extension) (reflect.Value, func() Extension, error) {
	rv := reflect.ValueOf(ext)
	if rv.Kind() == reflect.Pointer {
		cp := reflect.New(rv.Type().Elem())
		cp.Elem().Set(rv.Elem())
		if cp.Elem().Kind() != reflect.Struct {
			return reflect.Value{}, nil, fmt.Errorf("%T is not a struct", ext)
		}
		return cp.Elem(), func() Extension { return cp.Interface().(Extension) }, nil
	}
	if rv.Kind() != reflect.Struct {
		return reflect.Value{}, nil, fmt.Errorf("%T is not a struct", ext)
	}
	cp := reflect.New(rv.Type())
	cp.Elem().Set(rv)
	return cp.Elem(), func() Extension { return cp.Elem().Interface().(Extension) }, nil
}

var (
	unmarshallerType = reflect.TypeFor[settings.Unmarshaller]()
	settingsType     = reflect.TypeFor[settings.Settings]()
)

func fill(p *settings.Profile, prefix string, v reflect.Value) error {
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
		ft := f.Type
		switch {
		case reflect.PointerTo(ft).Implements(unmarshallerType) && ft.Kind() != reflect.Pointer:
			if !p.Has(prefix + name) {
				continue
			}
			u := fv.Addr().Interface().(settings.Unmarshaller)
			if err := u.UnmarshalSetting([]byte(p.Get(prefix + name).String())); err != nil {
				return fmt.Errorf("%s%s: %w", prefix, name, err)
			}
		case ft.Kind() == reflect.Struct && reflect.PointerTo(ft).Implements(settingsType):
			if err := fill(p, prefix+name+".", fv); err != nil {
				return err
			}
		}
	}
	return nil
}

// snake mirrors the default key of pkg/settings: an underscore goes before
// each word start and an acronym stays one word.
func snake(s string) string {
	runes := []rune(s)
	out := make([]rune, 0, len(runes)+4)
	for i, r := range runes {
		if unicode.IsUpper(r) && i > 0 {
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if !unicode.IsUpper(runes[i-1]) || nextLower {
				out = append(out, '_')
			}
		}
		out = append(out, unicode.ToLower(r))
	}
	return string(out)
}
