// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

// Package options provides a flexible framework for defining and managing
// configuration options for application components in the Happy SDK or
// custom libraries. It supports type-safe option storage (each value backed
// by vars.Value), validation, parsing, and sealing, with features like
// read-only options, default values, wildcard-accepted keys, and merging
// option sets together via Spec.Extend (which namespaces the merged-in
// spec's keys under its own name, e.g. "other.key").
package options

import (
	"errors"
	"fmt"
	"iter"
	"sort"
	"strings"
	"sync"

	"github.com/happy-sdk/happy/pkg/vars"
)

type (
	// Spec is the mutable definition phase of an option set. Options are
	// added and set on a Spec until Seal is called. Spec is safe for
	// concurrent use. Create one with New.
	Spec struct {
		mu     sync.RWMutex
		sealed bool
		opts   *Options
	}

	// Value is the value type stored by options, an alias of vars.Value.
	Value = vars.Value

	// ValueValidator validates an option value. It is called by Set with a
	// copy of the option that already holds the new (parsed) value, so
	// opt.Value() is the value being validated. A non-nil error rejects the
	// value and leaves the stored option unchanged.
	ValueValidator func(opt Option) error
	// ValueParser converts or normalises a new option value before it is
	// validated and stored. It is called by Set with the option as currently
	// stored (opt.Value() is still the previous value) and the new value; the
	// returned Value is what the validator sees and what gets stored. A
	// non-nil error rejects the value.
	ValueParser func(opt Option, newval Value) (parsed Value, err error)

	// Flag is a bitmask for option kind. It defines option behavior.
	Flag uint
	// Flags is an alias of Flag, used where several flags are combined.
	Flags = Flag
)

const (
	// Mutable marks an option that can be set repeatedly. It is the default
	// when no flags are given.
	Mutable Flag = 1 << iota
	// ReadOnly marks an option whose value can not be changed after it is
	// defined; Set returns ErrOptionReadOnly.
	ReadOnly
	// Once marks an option that can be set only one time; further Set calls
	// return ErrOptionOnce.
	Once
)

// UndefinedOptionDescription is the description reported for options that
// are not defined, e.g. by Options.Describe and for the Option returned by
// Options.Get for an unknown key.
const UndefinedOptionDescription = "undefined"

// Errors returned by this package. All of them wrap ErrOptions, and the
// option-specific ones also wrap ErrOption, so they can be matched with
// errors.Is.
var (
	// ErrOptions is the root error of the package.
	ErrOptions = errors.New("option error")
	// ErrOption is the base error for failures concerning a single option.
	ErrOption = fmt.Errorf("%w", ErrOptions)
	// ErrOptionNotExists is returned by Set for a key that is not defined and
	// not accepted by a wildcard.
	ErrOptionNotExists = fmt.Errorf("%w: no such option", ErrOption)
	// ErrOptionReadOnly is returned by Set for a ReadOnly option.
	ErrOptionReadOnly = fmt.Errorf("%w: readonly option", ErrOption)
	// ErrOptionOnce is returned by Set for a Once option that is already set.
	ErrOptionOnce = fmt.Errorf("%w: already set", ErrOption)
	// ErrOptionValidation indicates that an option value failed validation.
	ErrOptionValidation = fmt.Errorf("%w: validation failed", ErrOption)
)

type noCopy struct{}

func (*noCopy) Lock()   {}
func (*noCopy) Unlock() {}

// OptionNoopValueValidator is a ValueValidator that accepts any value.
var OptionNoopValueValidator ValueValidator = func(opt Option) error {
	return nil
}

// OptionValidatorNotEmpty is a ValueValidator that rejects an empty value.
// The validator is called with the option already holding the new value.
var OptionValidatorNotEmpty ValueValidator = func(opt Option) error {
	if opt.Value().Empty() {
		return fmt.Errorf("%w: %s value can not be empty", ErrOption, opt.Key())
	}
	return nil
}

// New creates a Spec named name with the given option specs. The name must be
// a valid key according to vars.ParseKey and is used to namespace the Spec's
// keys when it is merged with Spec.Extend. It returns an error wrapping
// ErrOptions if the name is invalid or any option spec is rejected by Add.
func New(name string, opts ...*OptionSpec) (spec *Spec, err error) {
	parsed, err := vars.ParseKey(name)
	if err != nil {
		return nil, fmt.Errorf("%w: name %q is invalid, err: %w", ErrOptions, name, err)
	}
	name = parsed
	spec = &Spec{
		opts: &Options{
			name:       name,
			db:         make(map[string]*Option),
			parsers:    make(map[string]ValueParser),
			validators: make(map[string]ValueValidator),
		},
	}
	if err := spec.Add(opts...); err != nil {
		return nil, err
	}
	return spec, nil
}

// NewValue creates a Value from v using vars.NewValue. Errors wrap ErrOption.
func NewValue(v any) (Value, error) {
	val, err := vars.NewValue(v)
	if err != nil {
		return vars.EmptyValue, fmt.Errorf("%w: %s", ErrOption, err)
	}
	return val, nil
}

// Add adds option specs to the Spec. It returns an error if the Spec is sealed
// or an option is invalid; in that case none of the options is added.
func (spec *Spec) Add(opts ...*OptionSpec) error {
	spec.mu.Lock()
	defer spec.mu.Unlock()

	if spec.sealed {
		return fmt.Errorf("%w(%s): sealed, can not add options", ErrOption, spec.opts.name)
	}

	// Reject nil specs up front so a nil entry leaves the Spec unchanged.
	for i, opt := range opts {
		if opt == nil {
			return fmt.Errorf("%w(%s): option spec at index %d is nil", ErrOption, spec.opts.name, i)
		}
	}

	// Add is all-or-nothing: on error every option added by this call is
	// removed again, so the Spec is left as it was.
	spec.opts.mu.Lock()
	defer spec.opts.mu.Unlock()
	added := make([]string, 0, len(opts))
	for _, opt := range opts {
		key, err := spec.add(opt)
		if err != nil {
			for _, k := range added {
				delete(spec.opts.db, k)
				delete(spec.opts.parsers, k)
				delete(spec.opts.validators, k)
			}
			return err
		}
		added = append(added, key)
	}
	return nil
}

// add adds a new option to the Options set and returns its normalised key.
// The caller holds spec.mu and spec.opts.mu.
func (spec *Spec) add(opt *OptionSpec) (string, error) {

	key, err := vars.ParseKey(opt.key)
	if err != nil {
		return "", errors.Join(fmt.Errorf("%w(%s): invalid key %s", ErrOption, spec.opts.name, opt.key), err)
	}

	if _, set := spec.opts.db[key]; set {
		return "", fmt.Errorf("%w(%s): duplicated key %s", ErrOption, spec.opts.name, key)
	}

	// Do not modify opt: it may be added to more than one spec.
	hasDefault := opt.value != nil
	var def any = opt.value
	if !hasDefault {
		def = ""
	}
	value, err := vars.NewValue(def)
	if err != nil {
		return "", fmt.Errorf("%w(%s): failed to create value for key %s: %s", ErrOption, spec.opts.name, key, err.Error())
	}

	variable, err := vars.New(key, value, opt.flags&ReadOnly != 0)
	if err != nil {
		return "", fmt.Errorf("%w(%s): failed to create default variable for key %s: %s", ErrOption, spec.opts.name, key, err.Error())
	}

	option := newOption(variable, variable, false, opt.flags, opt.desc)

	if hasDefault && opt.parser != nil {
		value, err = opt.parser(*option, value)
		if err != nil {
			return "", fmt.Errorf("%w(%s): parser failed for key %s: %w", ErrOption, spec.opts.name, key, err)
		}
		variable, err = vars.New(key, value, opt.flags&ReadOnly != 0)
		if err != nil {
			return "", fmt.Errorf("%w(%s): failed to create default parsed variable for key %s: %s", ErrOption, spec.opts.name, key, err.Error())
		}
	}

	// The validator must see the parsed default, as it does in Set.
	option.def = variable
	option.v = variable
	if hasDefault && opt.validator != nil {
		if err := opt.validator(*option); err != nil {
			return "", fmt.Errorf("%w(%s): failed to validate default value for key %s: %w", ErrOption, spec.opts.name, key, err)
		}
	}
	spec.opts.db[key] = option
	// Register hooks only once add can no longer fail, and regardless of
	// whether a default was given.
	if opt.parser != nil {
		spec.opts.parsers[key] = opt.parser
	}
	if opt.validator != nil {
		spec.opts.validators[key] = opt.validator
	}

	return key, nil
}

// Extend merges others into spec under their names: every key, parser,
// validator and wildcard prefix of other is added to spec as "<other name>.<key>".
// It returns an error wrapping
// ErrOptions if spec is extended with itself, with nil, with a sealed
// spec, or if spec is sealed.
//
// Lock order: every other spec is snapshotted first, holding only that spec's
// own locks, and spec.mu is taken only afterwards. No goroutine ever holds two
// spec locks at once, so specs extending each other cannot deadlock.
func (spec *Spec) Extend(others ...*Spec) error {
	type snapshot struct {
		name       string
		db         map[string]Option
		parsers    map[string]ValueParser
		validators map[string]ValueValidator
		wildcards  []string
	}

	snaps := make([]snapshot, 0, len(others))
	for _, other := range others {
		if other == nil {
			return fmt.Errorf("%w: attempt to extend %s with nil spec", ErrOptions, spec.opts.name)
		}
		if other == spec {
			return fmt.Errorf("%w: %s cannot extend itself", ErrOptions, spec.opts.name)
		}

		// Hold other.mu while copying so that Seal, which rewrites the
		// option values under other.mu, cannot run concurrently. Order:
		// other.mu, then other.opts.mu.
		other.mu.RLock()
		if other.sealed {
			other.mu.RUnlock()
			return fmt.Errorf("%w: %s already sealed", ErrOptions, other.opts.name)
		}

		other.opts.mu.RLock()
		snap := snapshot{
			name:       other.opts.name,
			db:         make(map[string]Option, len(other.opts.db)),
			parsers:    make(map[string]ValueParser, len(other.opts.parsers)),
			validators: make(map[string]ValueValidator, len(other.opts.validators)),
			wildcards:  append([]string(nil), other.opts.wildcards...),
		}
		for k, v := range other.opts.db {
			snap.db[k] = *v
		}
		for k, v := range other.opts.parsers {
			snap.parsers[k] = v
		}
		for k, v := range other.opts.validators {
			snap.validators[k] = v
		}
		other.opts.mu.RUnlock()
		other.mu.RUnlock()
		snaps = append(snaps, snap)
	}

	spec.mu.Lock()
	defer spec.mu.Unlock()
	if spec.sealed {
		return fmt.Errorf("%w: %s already sealed", ErrOptions, spec.opts.name)
	}
	// Order: spec.mu, then spec.opts.mu (as in Seal); readers of the maps
	// hold opts.mu only.
	spec.opts.mu.Lock()
	defer spec.opts.mu.Unlock()

	// Build the merge in scratch maps and commit only once every other
	// spec merged cleanly, so a failed Extend leaves the receiver untouched.
	newDB := make(map[string]*Option)
	newParsers := make(map[string]ValueParser)
	newValidators := make(map[string]ValueValidator)
	var newWildcards []string

	for _, snap := range snaps {
		otherName := snap.name

		for key, o := range snap.db {
			opt := o
			skey := strings.Join([]string{otherName, key}, ".")

			_, inNew := newDB[skey]
			if _, ok := spec.opts.db[skey]; ok || inNew {
				return fmt.Errorf("%w(%s): key %s already exists", ErrOption, spec.opts.name, skey)
			}

			newDB[skey] = opt.withKey(skey)
		}

		for key, parser := range snap.parsers {
			skey := strings.Join([]string{otherName, key}, ".")
			_, inNew := newParsers[skey]
			if _, ok := spec.opts.parsers[skey]; ok || inNew {
				return fmt.Errorf("%w(%s): parser for key %s already exists", ErrOption, spec.opts.name, skey)
			}
			newParsers[skey] = parser
		}

		for key, validator := range snap.validators {
			skey := strings.Join([]string{otherName, key}, ".")
			_, inNew := newValidators[skey]
			if _, ok := spec.opts.validators[skey]; ok || inNew {
				return fmt.Errorf("%w(%s): validator for key %s already exists", ErrOption, spec.opts.name, skey)
			}
			newValidators[skey] = validator
		}

		for _, wildcard := range snap.wildcards {
			newWildcards = append(newWildcards, strings.Join([]string{otherName, wildcard}, "."))
		}
	}

	for k, v := range newDB {
		spec.opts.db[k] = v
	}
	for k, v := range newParsers {
		spec.opts.parsers[k] = v
	}
	for k, v := range newValidators {
		spec.opts.validators[k] = v
	}
	spec.opts.wildcards = append(spec.opts.wildcards, newWildcards...)

	return nil
}

// Set sets option value by key before the Spec is sealed. It returns an error
// if the Spec is sealed, or if Options.Set rejects the value.
func (spec *Spec) Set(key string, val any) error {
	spec.mu.Lock()
	defer spec.mu.Unlock()
	if spec.sealed {
		return fmt.Errorf("%w(%s): %s already sealed", ErrOptions, spec.opts.name, key)
	}
	return spec.opts.Set(key, val)
}

// Accepts reports whether key is accepted by the Spec: it is a defined option
// or matches a wildcard. The key is normalised with vars.ParseKey first; an
// invalid key is never accepted.
func (spec *Spec) Accepts(key string) bool {
	spec.mu.RLock()
	defer spec.mu.RUnlock()
	return spec.opts.Accepts(key)
}

// AllowWildcard makes the Spec accept any key. It is a no-op once the Spec
// is sealed, since the sealed Options share the same state.
func (spec *Spec) AllowWildcard() {
	spec.mu.Lock()
	defer spec.mu.Unlock()
	if spec.sealed {
		return
	}
	spec.opts.mu.Lock()
	defer spec.opts.mu.Unlock()
	spec.opts.wildcards = append(spec.opts.wildcards, "")
}

// Get returns the Option for key, or an empty Option with the
// UndefinedOptionDescription description if the key is not defined. The key
// is matched exactly, it is not normalised (keys are case-sensitive).
func (spec *Spec) Get(key string) Option {
	spec.mu.RLock()
	defer spec.mu.RUnlock()
	return spec.opts.Get(key)
}

// Seal finalizes the Spec and returns Options. The returned *Options shares
// its state with the Spec (it is not a copy), so Spec.Get and Spec.Accepts
// observe the same options. Options not set get their default value. After Seal, Add and Set fail; sealing twice is an error.
func (spec *Spec) Seal() (*Options, error) {
	spec.mu.Lock()
	defer spec.mu.Unlock()

	if spec.sealed {
		return nil, fmt.Errorf("%w: %s already sealed", ErrOptions, spec.opts.name)
	}

	spec.sealed = true

	// Order: spec.mu, then spec.opts.mu (as in Extend).
	spec.opts.mu.Lock()
	defer spec.opts.mu.Unlock()
	for _, opt := range spec.opts.db {
		if opt.set {
			continue
		}
		opt.v = opt.def
	}

	return spec.opts, nil
}

// Options is a set of options created by Spec.Seal. Keys are case-sensitive
// and validated by vars.ParseKey when defined or set. Options is safe for
// concurrent use.
type Options struct {
	mu         sync.RWMutex
	name       string
	db         map[string]*Option
	parsers    map[string]ValueParser
	validators map[string]ValueValidator
	wildcards  []string
}

// Name returns name for this Option collection.
// It is alias for String().
func (opts *Options) Name() string {
	return opts.String()
}

// String returns name and satisfies fmt.Stringer interface.
func (opts *Options) String() string {
	opts.mu.RLock()
	defer opts.mu.RUnlock()
	return opts.name
}

// IsSet reports whether the option key was explicitly set with Set. Options
// left at their default value are not set. The key is looked up exactly as
// given, it is not normalised.
func (opts *Options) IsSet(key string) bool {
	opts.mu.RLock()
	defer opts.mu.RUnlock()
	opt, ok := opts.db[key]
	return ok && opt.IsSet()
}

// Accepts reports whether given option key is accepted by Options: it is a
// defined option or matches a wildcard. The key is normalised with
// vars.ParseKey first; an invalid key is never accepted.
func (opts *Options) Accepts(key string) bool {
	pkey, err := vars.ParseKey(key)
	if err != nil {
		return false
	}
	key = pkey
	opts.mu.RLock()
	defer opts.mu.RUnlock()
	if _, ok := opts.db[key]; ok {
		return true
	}
	for _, wildcard := range opts.wildcards {
		if wildcard == "" || strings.HasPrefix(key, wildcard) {
			return true
		}
	}
	return false
}

// Describe returns the description of option key, or
// UndefinedOptionDescription if it is not defined. The key is looked up
// exactly as given, it is not normalised.
func (opts *Options) Describe(key string) string {
	opts.mu.RLock()
	defer opts.mu.RUnlock()
	if opt, ok := opts.db[key]; ok {
		return opt.Description()
	}
	return UndefinedOptionDescription
}

// Get returns the Option stored in the Options for a key. The key is looked
// up exactly as given, it is not normalised. It returns an empty Option if
// key is not found.
// Use Load to check if Option by key was found in the Options.
func (opts *Options) Get(key string) Option {
	opt, _ := opts.Load(key)
	return opt
}

// Load returns the Option stored in the Options for a key. The key is looked
// up exactly as given, it is not normalised. The loaded result indicates whether Option by key was found in the Options.
func (opts *Options) Load(key string) (opt Option, loaded bool) {
	opts.mu.RLock()
	defer opts.mu.RUnlock()
	opt, loaded = opts.load(key)
	return
}

func (opts *Options) load(key string) (opt Option, loaded bool) {
	o, ok := opts.db[key]
	if !ok {
		opt.v = vars.EmptyVariable
		opt.desc = UndefinedOptionDescription
		return
	}

	opt = *o
	return opt, true
}

// snapshot returns copies of all options sorted by key, taken under a single
// read lock.
func (opts *Options) snapshot() []Option {
	opts.mu.RLock()
	defer opts.mu.RUnlock()
	keys := make([]string, 0, len(opts.db))
	for k := range opts.db {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	snap := make([]Option, 0, len(keys))
	for _, k := range keys {
		opt, _ := opts.load(k)
		snap = append(snap, opt)
	}
	return snap
}

// Range calls cb for each Option sorted by key, until cb returns false.
// Options are snapshotted before the first call and the lock is released, so
// cb may safely call other Options methods, including Set. Changes made during
// iteration are not reflected in the remaining Options passed to cb.
func (opts *Options) Range(cb func(opt Option) bool) {
	for _, opt := range opts.snapshot() {
		if !cb(opt) {
			return
		}
	}
}

// All returns an iterator over Options sorted by key. It has the same
// semantics as Range: the snapshot is taken when All is called.
func (opts *Options) All() iter.Seq[Option] {
	snap := opts.snapshot()
	return func(yield func(Option) bool) {
		for _, opt := range snap {
			if !yield(opt) {
				return
			}
		}
	}
}

// Set parses, validates and stores the value of option key. The key is
// normalised with vars.ParseKey (keys are case-sensitive). The option's
// parser runs first, then its validator, which sees the option already
// holding the parsed value; the stored option changes only if both succeed.
// It fails with
// ErrOptionNotExists for unknown keys (unless a wildcard matches),
// ErrOptionReadOnly for ReadOnly options, ErrOptionOnce when a Once option is
// already set, or the parser or validator error.
func (opts *Options) Set(key string, val any) error {
	pkey, err := vars.ParseKey(key)
	if err != nil {
		return errors.Join(fmt.Errorf("%w(%s): invalid key %q", ErrOption, opts.name, key), err)
	}
	key = pkey

	opts.mu.Lock()
	defer opts.mu.Unlock()

	mut, loaded := opts.db[key]
	if !loaded {
		matched := false
		for _, wildcard := range opts.wildcards {
			if wildcard == "" || strings.HasPrefix(key, wildcard) {
				mut = newOption(vars.EmptyVariable, vars.EmptyVariable, false, 0, "")
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("%w: %s", ErrOptionNotExists, key)
		}
	}

	if mut.ReadOnly() {
		return fmt.Errorf("%w: %s", ErrOptionReadOnly, key)
	}

	if mut.set && mut.flags&Once != 0 {
		return fmt.Errorf("%w: for %s can not mutate", ErrOptionOnce, key)
	}

	value, err := NewValue(val)
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}

	opt := *mut

	variable, err := vars.New(key, value, opt.flags&ReadOnly != 0)
	if err != nil {
		return fmt.Errorf("%w(%s): failed to create variable for key %s: %s", ErrOption, opts.name, key, err.Error())
	}

	if parser, exists := opts.parsers[key]; exists {
		value, err = parser(opt, value)
		if err != nil {
			return fmt.Errorf("%w: parser failed for key %s: %w", ErrOption, key, err)
		}
		variable, err = vars.New(key, value, mut.flags&ReadOnly != 0)
		if err != nil {
			return fmt.Errorf("%w(%s): failed to create parsed variable for key %s: %s", ErrOption, opts.name, key, err.Error())
		}
	}

	opt.v = variable

	if validator, exists := opts.validators[key]; exists {
		if err := validator(opt); err != nil {
			return fmt.Errorf("%w: %s: %w", ErrOptionValidation, key, err)
		}
	}
	opt.set = true
	opts.db[key] = &opt

	return nil
}

// Len returns the number of options in the set, including keys stored through
// a wildcard by Set.
func (opts *Options) Len() int {
	opts.mu.RLock()
	defer opts.mu.RUnlock()
	return len(opts.db)
}

func newOption(v vars.Variable, def vars.Variable, set bool, flags Flags, desc string) *Option {
	if flags == 0 {
		flags = Mutable
	}
	return &Option{
		v:     v,
		def:   def,
		set:   set,
		flags: flags,
		desc:  desc,
	}
}

// Option is an immutable copy of an option's state: its key, value, default,
// description and flags. Options.Get, Load, Range and All return copies, so
// later Set calls do not change an Option already obtained.
type Option struct {
	v     vars.Variable
	def   vars.Variable
	set   bool
	desc  string
	flags Flags
}

// Key returns the key of the option.
func (o Option) Key() string {
	return o.v.Name()
}

// Value returns the value of the option.
func (o Option) Value() Value {
	return o.v.Value()
}

// Default returns the default value of the option (the parsed default, if the
// option has a parser).
func (o Option) Default() Value {
	return o.def.Value()
}

// ReadOnly returns true if the option is read-only.
func (o Option) ReadOnly() bool {
	return o.flags&ReadOnly != 0
}

// Description returns the description of the option.
func (o Option) Description() string {
	return o.desc
}

// Variable returns the option as a vars.Variable: the current one if the
// option was set, otherwise the default.
func (o Option) Variable() vars.Variable {
	if o.set {
		return o.v
	}
	return o.def
}

// IsSet reports whether the option was explicitly set with Set.
func (o Option) IsSet() bool {
	return o.set
}

// HasFlag reports whether flag is set on the option.
func (o Option) HasFlag(flag Flag) bool {
	return o.flags&flag != 0
}

// String returns the string form of the option's value.
func (o Option) String() string {
	return o.v.String()
}

func (o *Option) withKey(key string) *Option {
	var err error
	opt := *o
	opt.v, err = opt.v.WithName(key)
	if err != nil {
		return o
	}
	opt.def, err = opt.def.WithName(key)
	if err != nil {
		return o
	}
	return &opt
}

// OptionSpec describes an option to be added to a Spec. Create one with
// NewOption and configure it with the chaining methods. It must not be copied.
type OptionSpec struct {
	_         noCopy
	key       string
	desc      string
	value     any
	flags     Flags
	validator ValueValidator
	parser    ValueParser
}

// NewOption returns an OptionSpec for key with default value defval. The key is
// validated by vars.ParseKey when added to a Spec. A nil defval means no
// default: the option starts empty and its parser and validator are not run
// on it when added.
func NewOption(key string, defval any) *OptionSpec {
	return &OptionSpec{
		key:   key,
		value: defval,
	}
}

// Description sets the option description and returns o.
func (o *OptionSpec) Description(desc string) *OptionSpec {
	o.desc = desc
	return o
}

// Parser sets the ValueParser, run by Set (and on the default value) before
// validation, and returns o.
func (o *OptionSpec) Parser(parser ValueParser) *OptionSpec {
	o.parser = parser
	return o
}

// Validator sets the ValueValidator, run by Set (and on the default value)
// after parsing, and returns o.
func (o *OptionSpec) Validator(validator ValueValidator) *OptionSpec {
	o.validator = validator
	return o
}

// Flags sets option behavior flags (Mutable, ReadOnly or Once) and returns o.
func (o *OptionSpec) Flags(flags Flags) *OptionSpec {
	o.flags = flags
	return o
}

// Arg is a key and value pair, used to pass option values to be set later,
// e.g. on an application.
type Arg struct {
	key   string
	value any
}

// NewArg returns an Arg for key and value.
func NewArg(key string, value any) *Arg {
	return &Arg{
		key:   key,
		value: value,
	}
}

// Key returns the key of the Arg.
func (arg *Arg) Key() string {
	return arg.key
}

// Value returns the value of the Arg.
func (arg *Arg) Value() any {
	return arg.value
}
