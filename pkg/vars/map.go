// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package vars

import (
	"encoding/json/v2"
	"fmt"
	"iter"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// Map is collection of Variables safe for concurrent use.
type Map struct {
	mu sync.RWMutex
	db map[string]Variable
}

// NewMap creates a new Map instance.
func NewMap() *Map {
	return &Map{
		db: make(map[string]Variable),
	}
}

// lookupKey normalises key the same way Store does, falling back to the raw
// key when it is not a valid key (such a key can never have been stored).
func lookupKey(key string) string {
	if k, err := parseKey(key); err == nil {
		return k
	}
	return key
}

// Store sets the value for a key.
// The key is normalised with the same rules as New.
// Error is returned when key or value parsing fails
// or variable is already set and is readonly.
func (m *Map) Store(key string, value any) error {
	key, err := parseKey(key)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.db == nil {
		m.db = make(map[string]Variable)
	}

	curr, has := m.db[key]
	if has && curr.ReadOnly() {
		return errorf("%w: can not set value for %s", ErrReadOnly, key)
	}

	if v, ok := value.(Variable); ok && v.Name() == key {
		m.db[key] = v
		return nil
	}

	v, err := New(key, value, false)
	if err != nil {
		return err
	}
	m.db[key] = v
	return nil
}

func (m *Map) StoreReadOnly(key string, value any, ro bool) error {
	v, err := New(key, value, ro)
	if err != nil {
		return err
	}
	return m.Store(key, v)
}

// Get retrieves the value of the variable named by the key.
// It returns the value, which will be empty string if the variable is not set
// or value was empty.
func (m *Map) Get(key string) (v Variable) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.db[lookupKey(key)]
	if !ok {
		return EmptyVariable
	}
	return v
}

// Has reprts whether given variable  exists.
func (m *Map) Has(key string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.db[lookupKey(key)]
	return ok
}

// All returns an iterator that yields all variables in the map.
// The iteration order is deterministic, based on sorted keys.
//
// All creates a snapshot of the map at the time it's called, so concurrent
// modifications to the map during iteration will not affect the yielded values.
// This ensures that nested iterations or concurrent map operations don't
// interfere with each other.
//
// The returned iterator can be used with Go's range-over-func feature:
//
//	for v := range m.All() {
//		fmt.Printf("%s = %s\n", v.Name(), v.String())
//	}
//
// If the iterator's yield function returns false, iteration stops early.
func (m *Map) All() iter.Seq[Variable] {
	return func(yield func(Variable) bool) {
		m.mu.RLock()
		// Create a snapshot of all variables at this moment
		snapshot := make([]Variable, 0, len(m.db))
		keys := make([]string, 0, len(m.db))

		for key := range m.db {
			keys = append(keys, key)
		}

		// Sort keys for consistent iteration order
		sort.Strings(keys)

		// Build snapshot with current values
		for _, key := range keys {
			if v, exists := m.db[key]; exists {
				snapshot = append(snapshot, v)
			}
		}
		m.mu.RUnlock()

		// Iterate over snapshot without holding locks
		for _, v := range snapshot {
			if !yield(v) {
				return
			}
		}
	}
}

// Delete deletes the value for a key.
func (m *Map) Delete(key string) {
	_, _ = m.LoadAndDelete(key)
}

// Load returns the variable stored in the Collection for a key,
// or EmptyVar if no value is present.
// The ok result indicates whether variable was found in the Collection.
func (m *Map) Load(key string) (v Variable, ok bool) {
	if !m.Has(key) {
		return EmptyVariable, false
	}
	return m.Get(key), true
}

// LoadAndDelete deletes the value for a key, returning the previous value if any.
// The loaded result reports whether the key was present.
func (m *Map) LoadAndDelete(key string) (v Variable, loaded bool) {
	key = lookupKey(key)
	m.mu.Lock()
	defer m.mu.Unlock()
	v, loaded = m.db[key]
	if !loaded {
		return EmptyVariable, false
	}
	delete(m.db, key)
	return v, true
}

// LoadOrDefault returns the existing value for the key if present.
// Much like LoadOrStore, but second argument willl be returned as
// Value whithout being stored into Map.
func (m *Map) LoadOrDefault(key string, value any) (v Variable, loaded bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// existing
	if val, ok := m.db[key]; ok {
		return val, true
	}

	if len(key) > 0 {
		if def, ok := value.(Variable); ok {
			return def, false
		}
	}

	v, err := New(key, value, false)
	if err != nil {
		return EmptyVariable, false
	}
	return v, false
}

// LoadOrStore returns the existing value for the key if present.
// Otherwise, it stores and returns the given value.
// The loaded result is true if the value was loaded, false if stored.
func (m *Map) LoadOrStore(key string, value any) (actual Variable, loaded bool) {
	k, err := parseKey(key)
	if err != nil {
		return EmptyVariable, false
	}
	loaded = m.Has(k)
	if !loaded {
		// we can't really handle that error here
		_ = m.Store(k, value)
	}
	return m.Get(k), loaded
}

// Range calls f sequentially for each key and value present in the map.
// If f returns false, range stops the iteration.
//
// Range does not necessarily correspond to any consistent snapshot of the Map's
// contents: no key will be visited more than once, but if the value for any key
// is stored or deleted concurrently, Range may reflect any mapping for that key
// from any point during the Range call.
//
// Range may be O(N) with the number of elements in the map even if f returns
// false after a constant number of calls.
func (m *Map) Range(f func(v Variable) bool) {
	m.mu.RLock()
	// Create a snapshot of all variables at this moment
	snapshot := make([]Variable, 0, len(m.db))
	keys := make([]string, 0, len(m.db))

	for key := range m.db {
		keys = append(keys, key)
	}

	// Sort keys for consistent iteration order
	sort.Strings(keys)

	// Build snapshot with current values
	for _, key := range keys {
		if v, exists := m.db[key]; exists {
			snapshot = append(snapshot, v)
		}
	}
	m.mu.RUnlock()

	// Iterate over snapshot without holding locks
	for _, v := range snapshot {
		if !f(v) {
			break
		}
	}
}

// ToBytes returns a newly allocated []byte containing one
// key=value\n line per variable.
func (m *Map) ToBytes() []byte {
	var buf []byte
	for _, line := range m.ToKeyValSlice() {
		buf = append(buf, line...)
		buf = append(buf, '\n')
	}
	return buf
}

// ToKeyValSlice produces []string slice of strings in format key = "value".
func (m *Map) ToKeyValSlice() []string {
	r := []string{}
	m.Range(func(v Variable) bool {
		// we can do it directly on interface value since they all are Values
		// implementing Stringer
		r = append(r, v.Name()+"="+v.String())
		return true
	})
	return r
}

// Len of collection.
func (m *Map) Len() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.db)
}

// ExtractWithPrefix returns all variables with prefix if any as new Map
// and strips prefix from keys. A variable whose name equals the prefix
// would get an empty key and is skipped.
func (m *Map) ExtractWithPrefix(prfx string) *Map {
	vars := new(Map)
	m.Range(func(v Variable) bool {
		key := v.Name()
		if len(key) > len(prfx) && key[0:len(prfx)] == prfx {
			_ = vars.Store(key[len(prfx):], v)
		}
		return true
	})
	return vars
}

// LoadWithPrefix return all variables with prefix if any as new Map.
func (m *Map) LoadWithPrefix(prfx string) (set *Map, loaded bool) {
	set = new(Map)
	m.Range(func(v Variable) bool {
		key := v.Name()
		if len(key) >= len(prfx) && key[0:len(prfx)] == prfx {
			_ = set.Store(key, v)
			loaded = true
		}
		return true
	})
	return set, loaded
}

// MarshalJSON encodes the map as a JSON object. JSON text must be valid
// UTF-8, so invalid byte sequences in string values are replaced with U+FFFD.
// Keys are always valid UTF-8, Store rejects others.
func (m *Map) MarshalJSON() ([]byte, error) {
	return json.Marshal(jsonObject(m.Range))
}

// jsonObject collects variables from rng into a map ready for JSON encoding.
func jsonObject(rng func(func(Variable) bool)) map[string]any {
	objMap := make(map[string]any)
	rng(func(v Variable) bool {
		val := v.Any()
		if str, ok := val.(string); ok {
			val = strings.ToValidUTF8(str, "\uFFFD")
		}
		objMap[v.Name()] = val
		return true
	})
	return objMap
}

// UnmarshalJSON decodes a JSON object into the map.
//
// JSON null values are skipped: the key is not stored. Arrays and nested
// objects are not supported and cause an error, so data is never lost
// silently. The input is decoded and validated completely before anything is
// stored; on error the Map is left unchanged. Existing read-only variables
// are never overwritten and also cause an error.
func (m *Map) UnmarshalJSON(data []byte) error {
	vs, err := decodeJSONVariables(data, false)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, v := range vs {
		if curr, has := m.db[v.Name()]; has && curr.ReadOnly() {
			return errorf("%w: can not set value for %s", ErrReadOnly, v.Name())
		}
	}
	if m.db == nil {
		m.db = make(map[string]Variable)
	}
	for _, v := range vs {
		m.db[v.Name()] = v
	}
	return nil
}

// decodeJSONVariables decodes a JSON object into validated variables, sorted
// by key. Null values are skipped, arrays and objects are rejected.
func decodeJSONVariables(data []byte, ro bool) ([]Variable, error) {
	var objMap map[string]any
	if err := json.Unmarshal(data, &objMap); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(objMap))
	for k := range objMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	vs := make([]Variable, 0, len(keys))
	seen := make(map[string]string, len(keys))
	for _, key := range keys {
		value := objMap[key]
		switch value.(type) {
		case nil:
			continue
		case []any, map[string]any:
			return nil, errorf("%w: unsupported JSON array or object value for key %q", Error, key)
		}
		v, err := New(key, value, ro)
		if err != nil {
			return nil, err
		}
		if prev, dup := seen[v.Name()]; dup {
			return nil, errorf("%w: keys %q and %q normalise to the same key", Error, prev, key)
		}
		seen[v.Name()] = key
		vs = append(vs, v)
	}
	return vs, nil
}

func (m *Map) ToGoMap() map[string]string {
	mm := make(map[string]string)
	m.Range(func(v Variable) bool {
		mm[v.Name()] = v.String()
		return true
	})
	return mm
}

// ReadOnlyMap is a read-only, concurrency-safe collection of Variables, created with ReadOnlyMapFrom.
type ReadOnlyMap struct {
	mu  sync.RWMutex
	len int64
	db  map[string]Variable
}

func ReadOnlyMapFrom(m *Map) (rom *ReadOnlyMap, err error) {
	rom = new(ReadOnlyMap)
	m.Range(func(v Variable) bool {
		err = rom.storeReadOnly(v.Name(), v, true)
		return err == nil
	})
	return
}

// Get retrieves the value of the variable named by the key.
// It returns the value, which will be empty string if the variable is not set
// or value was empty.
func (m *ReadOnlyMap) Get(key string) (v Variable) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.db[lookupKey(key)]
	if !ok {
		return EmptyVariable
	}
	return v
}

// Has reprts whether given variable  exists.
func (m *ReadOnlyMap) Has(key string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.db[lookupKey(key)]
	return ok
}

func (m *ReadOnlyMap) All() (all []Variable) {
	m.Range(func(v Variable) bool {
		all = append(all, v)
		return true
	})
	return
}

// Load returns the variable stored in the Collection for a key,
// or EmptyVar if no value is present.
// The ok result indicates whether variable was found in the Collection.
func (m *ReadOnlyMap) Load(key string) (v Variable, ok bool) {
	if !m.Has(key) {
		return EmptyVariable, false
	}
	return m.Get(key), true
}

// LoadOrDefault returns the existing value for the key if present.
// Much like LoadOrStore, but second argument willl be returned as
// Value whithout being stored into Map.
func (m *ReadOnlyMap) LoadOrDefault(key string, value any) (v Variable, loaded bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// existing
	if val, ok := m.db[lookupKey(key)]; ok {
		return val, true
	}

	if len(key) > 0 {
		if def, ok := value.(Variable); ok {
			return def, false
		}
	}

	v, err := New(key, value, false)
	if err != nil {
		return EmptyVariable, false
	}
	return v, false
}

// Range calls f sequentially for each key and value present in the map.
// If f returns false, range stops the iteration.
//
// Range does not necessarily correspond to any consistent snapshot of the Map's
// contents: no key will be visited more than once, but if the value for any key
// is stored or deleted concurrently, Range may reflect any mapping for that key
// from any point during the Range call.
//
// Range may be O(N) with the number of elements in the map even if f returns
// false after a constant number of calls.
func (m *ReadOnlyMap) Range(f func(v Variable) bool) {
	m.mu.RLock()
	keys := make([]string, len(m.db))
	i := 0
	for key := range m.db {
		keys[i] = key
		i++
	}
	m.mu.RUnlock()

	sort.Strings(keys)

	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, key := range keys {
		v := m.db[key]
		if !f(v) {
			break
		}
	}
}

// ToBytes returns a newly allocated []byte containing one
// key=value\n line per variable.
func (m *ReadOnlyMap) ToBytes() []byte {
	var buf []byte
	for _, line := range m.ToKeyValSlice() {
		buf = append(buf, line...)
		buf = append(buf, '\n')
	}
	return buf
}

// ToKeyValSlice produces []string slice of strings in format key = "value".
func (m *ReadOnlyMap) ToKeyValSlice() []string {
	r := []string{}
	m.Range(func(v Variable) bool {
		// we can do it directly on interface value since they all are Values
		// implementing Stringer
		r = append(r, v.Name()+"="+v.String())
		return true
	})
	return r
}

// Len of collection.
func (m *ReadOnlyMap) Len() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return int(atomic.LoadInt64(&m.len))
}

// WithPrefix returns all variables with prefix if any as new ReadOnlyMap
// and strips prefix from keys. A variable whose name equals the prefix
// would get an empty key and is skipped, without affecting other entries.
func (m *ReadOnlyMap) WithPrefix(prefix string) (rmap *ReadOnlyMap, err error) {
	rmap = new(ReadOnlyMap)
	// Only m.db is read here; writes happen on the freshly-created rmap,
	// not m, so a write lock on m needlessly serializes this against every
	// other reader of m (every other method on this type uses RLock).
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, v := range m.db {
		key := v.Name()

		if len(key) > len(prefix) && key[0:len(prefix)] == prefix {
			err = rmap.storeReadOnly(key[len(prefix):], v, true)
			if err != nil {
				return
			}
		}
	}
	return
}

// LoadWithPrefix return all variables with prefix if any as new Map.
func (m *ReadOnlyMap) LoadWithPrefix(prefix string) (set *ReadOnlyMap, loaded bool) {
	set, _ = m.WithPrefix(prefix)
	loaded = set.Len() > 0
	return
}

// MarshalJSON encodes the map like Map.MarshalJSON.
func (m *ReadOnlyMap) MarshalJSON() ([]byte, error) {
	return json.Marshal(jsonObject(m.Range))
}

// UnmarshalJSON decodes a JSON object into the map with the same rules as
// Map.UnmarshalJSON: null values are skipped, arrays and objects are rejected
// and on error the map is left unchanged.
func (m *ReadOnlyMap) UnmarshalJSON(data []byte) error {
	vs, err := decodeJSONVariables(data, true)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, v := range vs {
		if curr, has := m.db[v.Name()]; has && curr.ReadOnly() {
			return errorf("%w: can not set value for %s", ErrReadOnly, v.Name())
		}
	}
	if m.db == nil {
		m.db = make(map[string]Variable)
	}
	for _, v := range vs {
		if _, has := m.db[v.Name()]; !has {
			atomic.AddInt64(&m.len, 1)
		}
		m.db[v.Name()] = v
	}
	return nil
}

// Store sets the value for a key.
// Error is returned when key or value parsing fails
// or variable is already set and is readonly.
func (m *ReadOnlyMap) store(key string, value any) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.db == nil {
		m.db = make(map[string]Variable)
	}

	curr, has := m.db[key]
	if has && curr.ReadOnly() {
		return errorf("%w: can not set value for %s", ErrReadOnly, key)
	}

	if v, ok := value.(Variable); ok && v.Name() == key {
		m.db[key] = v
		if !has {
			atomic.AddInt64(&m.len, 1)
		}
		return nil
	}
	return fmt.Errorf("%w: %s", Error, key)
}

func (m *ReadOnlyMap) storeReadOnly(key string, value any, ro bool) error {
	v, err := New(key, value, ro)
	if err != nil {
		return err
	}
	return m.store(key, v)
}
