// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package settings

import (
	"fmt"
	"iter"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/happy-sdk/happy/pkg/vars"
	"github.com/happy-sdk/happy/pkg/version"
	"golang.org/x/text/language"
)

type Profile struct {
	mu       sync.RWMutex
	name     string
	lang     language.Tag
	schema   Schema
	loaded   bool
	changed  bool
	settings map[string]Setting
	// own is the name of the writable source: values changed on the profile
	// come from it and only they are saved by Preferences.
	own string
	// replace is set for a profile of one source (Schema.Profile): a saved
	// list replaces the default list whole instead of merging with it.
	replace bool
}

// Name returns the profile name.
func (p *Profile) Name() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.name
}

// Lang returns the profile language.
func (p *Profile) Lang() language.Tag {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.lang
}

// All iterates over all settings of the profile.
func (p *Profile) All() iter.Seq[Setting] {
	p.mu.RLock()
	defer p.mu.RUnlock()

	return p.all()
}

// all snapshots and sorts the settings; the caller must hold p.mu.
func (p *Profile) all() iter.Seq[Setting] {
	settings := make([]Setting, 0, len(p.settings))
	for _, setting := range p.settings {
		settings = append(settings, setting)
	}
	sort.Slice(settings, func(i, j int) bool {
		return settings[i].key < settings[j].key
	})
	return func(yield func(Setting) bool) {
		for _, setting := range settings {
			if !yield(setting) {
				return
			}
		}
	}
}

// Loaded reports true when settings profile is loaded
// and optional user preferences are applied.
func (p *Profile) Loaded() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.loaded
}

// Version returns the schema version of the profile.
func (p *Profile) Version() version.Version {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.schema.version
}

// PackageSettingsStructName returns the name of the settings struct of the package.
func (p *Profile) PackageSettingsStructName() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.schema.pkgSettingsStructName
}

// Module returns the module the profile belongs to.
func (p *Profile) Module() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.schema.module
}

// Get returns the setting for key.
func (p *Profile) Get(key string) Setting {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.settings == nil {
		return Setting{}
	}
	s, ok := p.settings[key]
	if ok {
		return s
	}
	return Setting{}
}

// Has reports whether the profile has a setting for key.
func (p *Profile) Has(key string) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.settings == nil {
		return false
	}
	_, ok := p.settings[key]
	return ok
}

// Set validates val and stores it as the value of key.
func (p *Profile) Set(key string, val any) (err error) {
	if !p.Has(key) {
		return fmt.Errorf("setting not found %s", key)
	}
	if p.isList(key) {
		return p.updateList(key, true, func(is *ItemSchema, _ Tree) (Tree, error) {
			return listValueTree(is, key, val)
		})
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	setting := p.settings[key]

	if setting.mutability == SettingImmutable {
		return fmt.Errorf("setting is immutable %s", key)
	} else if setting.isSet && setting.source == p.own && setting.mutability == SettingOnce {
		return fmt.Errorf("setting can only be set once %s", key)
	}
	setting.vv, err = vars.NewAs(key, val, true, vars.Kind(setting.kind))
	if err != nil {
		return fmt.Errorf("%w: key(%s) %s", ErrProfile, key, err.Error())
	}

	if p.schema.settings[key].Required && setting.vv.String() == "" {
		return fmt.Errorf("%w: required setting %s must not be empty", ErrProfile, key)
	}

	for _, v := range p.schema.settings[key].validators {
		if err := v.fn(setting); err != nil {
			return err
		}
	}

	if prev, ok := p.settings[key]; ok {
		if prev.vv.String() != setting.vv.String() {
			p.changed = true
		}
	} else {
		p.changed = true
	}

	setting.isSet = true
	setting.source = p.own

	p.settings[key] = setting
	return nil
}

// Changed reports whether preferences were modified since the profile was loaded.
func (p *Profile) Changed() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.changed
}

// ValidatePreference checks that val is acceptable for key without storing it.
func (p *Profile) ValidatePreference(key string, val any) (err error) {
	if !p.Has(key) {
		return fmt.Errorf("setting not found %s", key)
	}
	if p.isList(key) {
		return p.updateList(key, false, func(is *ItemSchema, _ Tree) (Tree, error) {
			return listValueTree(is, key, val)
		})
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	setting := p.settings[key]

	if !setting.Persistent() {
		return fmt.Errorf("setting is not persistent %s", key)
	}

	if setting.Mutability() == SettingImmutable {
		return fmt.Errorf("setting is immutable %s", key)
	}

	setting.vv, err = vars.NewAs(key, val, true, vars.Kind(setting.kind))
	if err != nil {
		return fmt.Errorf("%w: key(%s) %s", ErrProfile, key, err.Error())
	}

	if p.schema.settings[key].Required && setting.vv.String() == "" {
		return fmt.Errorf("%w: required setting %s must not be empty", ErrProfile, key)
	}

	for _, v := range p.schema.settings[key].validators {
		if err := v.fn(setting); err != nil {
			return err
		}
	}

	return nil
}

// Preferences returns the profile's preferences which can be saved.
func (p *Profile) Preferences() *Preferences {
	p.mu.RLock()
	defer p.mu.RUnlock()

	prefs := NewPreferences(p.schema.version)
	for setting := range p.all() {
		if !setting.IsSet() || !setting.Persistent() {
			continue
		}
		if setting.kind == KindList && setting.item != nil {
			// a list is saved as its value tree, not as its JSON text
			t := setting.Tree()
			if !p.replace {
				var ok bool
				if t, ok = setting.ownTree(p.own, p.schema.settings[setting.key].Merge); !ok {
					continue
				}
			}
			_ = prefs.SetValue(setting.Key(), t)
			continue
		}
		if setting.source != p.own {
			continue
		}
		prefs.Set(setting.Key(), setting.Value().String())
	}

	return prefs
}

func (p *Profile) load(prefs *Preferences) (err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.loaded {
		return fmt.Errorf("%w: already loaded", ErrProfile)
	}
	if err := p.loadDefaults(); err != nil {
		return err
	}
	if prefs != nil {
		if err := p.applyLayer(p.own, prefs); err != nil {
			return err
		}
	}
	if err := p.checkRequired(); err != nil {
		return err
	}
	p.loaded = true
	return nil
}

// loadLayers loads the defaults and applies the sources in order.
func (p *Profile) loadLayers(sources []Source) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.loadDefaults(); err != nil {
		return err
	}
	for _, src := range sources {
		if src.Preferences == nil {
			continue
		}
		if err := p.applyLayer(src.Name, src.Preferences); err != nil {
			return err
		}
	}
	if err := p.checkRequired(); err != nil {
		return err
	}
	p.loaded = true
	return nil
}

// loadDefaults fills the profile with the defaults of the schema. The caller
// must hold p.mu.
func (p *Profile) loadDefaults() error {
	p.settings = make(map[string]Setting)
	for _, spec := range p.schema.settings {
		setting, err := spec.Setting(p.lang)
		if err != nil {
			return fmt.Errorf("%w: %s", ErrProfile, err.Error())
		}
		// Validate all settings when initially loaded, including defaults
		for _, v := range spec.validators {
			if err := v.fn(setting); err != nil {
				return fmt.Errorf("%w: validation failed for %s: %s", ErrProfile, spec.Key, err.Error())
			}
		}
		p.settings[spec.Key] = setting
	}
	return nil
}

// applyLayer applies the values of prefs, which come from the source name,
// over the current ones. The caller must hold p.mu.
func (p *Profile) applyLayer(name string, prefs *Preferences) error {
	keys := make([]string, 0, len(prefs.data))
	for key := range prefs.data {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		val := prefs.data[key]
		lkey := key
		s, ok := p.settings[lkey]
		if !ok && p.schema.migrations != nil {
			if to, has := p.schema.migrations[lkey]; has {
				if _, newSet := prefs.data[to]; newSet {
					// the file holds both keys: the new key wins
					continue
				}
				lkey = to
				s, ok = p.settings[lkey]
			}
		}
		if !ok {
			return fmt.Errorf("%w: preferences provided key(%s) not found", ErrProfile, lkey)
		}
		// A stale or hand-edited file must not override a setting the
		// developer declared immutable, just as Set rejects it.
		if s.mutability == SettingImmutable {
			continue
		}
		if s.kind == KindList && s.item != nil {
			if err := p.applyList(&s, lkey, name, val); err != nil {
				return fmt.Errorf("%w: preferences key(%s) %s", ErrProfile, lkey, err.Error())
			}
		} else {
			str, err := prefScalarString(s.kind, lkey, val)
			if err != nil {
				return fmt.Errorf("%w: preferences key(%s) %s", ErrProfile, lkey, err.Error())
			}
			s.vv, err = vars.NewAs(lkey, str, true, vars.Kind(s.kind))
			if err != nil {
				return fmt.Errorf("%w: preferences key(%s) %s", ErrProfile, lkey, err.Error())
			}
		}
		s.isSet = true
		s.source = name

		for _, v := range p.schema.settings[lkey].validators {
			if err := v.fn(s); err != nil {
				return err
			}
		}
		p.settings[lkey] = s
	}
	return nil
}

// applyList sets the list s from the saved value val of source name: it
// replaces the list in a profile of one source and merges otherwise.
func (p *Profile) applyList(s *Setting, key, name string, val Tree) error {
	if p.replace {
		t, err := prefListTree(s.item, key, val)
		if err != nil {
			return err
		}
		if err := s.setTree(t); err != nil {
			return err
		}
		s.prov = ownProv(s.item, t, name)
		return nil
	}
	over, err := prefListSparse(s.item, key, val)
	if err != nil {
		return err
	}
	t, prov, err := s.item.mergeList(key, p.schema.settings[key].Merge, s.tree, over, name, s.prov)
	if err != nil {
		return err
	}
	if t, err = s.item.normalizeList(t, key); err != nil {
		return err
	}
	if err := s.setTree(t); err != nil {
		return err
	}
	s.prov = prov
	return nil
}

// checkRequired fails when a required setting is empty after defaults and
// preferences are applied. Callers must hold p.mu.
func (p *Profile) checkRequired() error {
	var empty []string
	for _, spec := range p.schema.settings {
		if !spec.Required {
			continue
		}
		if s, ok := p.settings[spec.Key]; ok && s.vv.String() == "" {
			empty = append(empty, spec.Key)
		}
	}
	switch len(empty) {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("%w: required setting %s is empty", ErrProfile, empty[0])
	}
	sort.Strings(empty)
	return fmt.Errorf("%w: required settings %s are empty", ErrProfile, strings.Join(empty, ", "))
}

// prefListTree normalizes a saved list value: canonical JSON text (format 1)
// or a value tree (format 2).
func prefListTree(is *ItemSchema, key string, val Tree) (Tree, error) {
	if str, ok := val.StringValue(); ok {
		return is.listFromString(key, str)
	}
	return is.normalizeList(val, key)
}

// prefScalarString returns the string form of a saved value of a scalar
// setting. A list of plain values is accepted for a StringSlice.
func prefScalarString(kind Kind, key string, val Tree) (string, error) {
	if str, ok := val.StringValue(); ok {
		return str, nil
	}
	if val.Kind() == KindList && kind == KindStringSlice {
		parts := make([]string, 0, val.Len())
		for i, it := range val.Items() {
			str, ok := it.StringValue()
			if !ok {
				return "", fmt.Errorf("element %d: want string, got %s", i, treeKindName(it))
			}
			parts = append(parts, str)
		}
		return strings.Join(parts, "\x1f"), nil
	}
	if str, ok := treeScalarString(val); ok {
		return str, nil
	}
	if f, ok := val.FloatValue(); ok && val.IsScalar() {
		return strconv.FormatFloat(f, 'g', -1, 64), nil
	}
	return "", fmt.Errorf("want a scalar, got %s", treeKindName(val))
}
