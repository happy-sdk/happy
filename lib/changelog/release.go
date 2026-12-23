// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package changelog

import "slices"

// Release is the set of changes for a single release - either parsed from
// git log (see ParseGitLog/FromCommits) or built up programmatically via
// Add/AddBreakingChange.
type Release struct {
	entries  []Entry
	breaking []Entry
}

// NewRelease returns an empty Release ready for programmatic composition.
func NewRelease() *Release {
	return &Release{}
}

// Entries returns a copy of the regular change entries. Modifying the
// returned slice does not affect the Release. A nil Release has no entries.
func (r *Release) Entries() []Entry {
	if r == nil {
		return nil
	}
	return slices.Clone(r.entries)
}

// Breaking returns a copy of the breaking change entries. Modifying the
// returned slice does not affect the Release. A nil Release has none.
func (r *Release) Breaking() []Entry {
	if r == nil {
		return nil
	}
	return slices.Clone(r.breaking)
}

// Empty reports whether the release has no entries and no breaking changes.
// A nil Release is empty.
func (r *Release) Empty() bool {
	if r == nil {
		return true
	}
	return len(r.entries) == 0 && len(r.breaking) == 0
}

// HasMajorUpdate reports whether the release has a breaking change or an
// entry of major kind. A nil Release reports false.
func (r *Release) HasMajorUpdate() bool {
	if r == nil {
		return false
	}
	if len(r.breaking) > 0 {
		return true
	}
	for _, entry := range r.entries {
		if entry.Typ.Kind == EntryKindMajor {
			return true
		}
	}
	return false
}

// HasMinorUpdate reports whether the release has an entry of minor kind.
// A nil Release reports false.
func (r *Release) HasMinorUpdate() bool {
	if r == nil {
		return false
	}
	for _, entry := range r.entries {
		if entry.Typ.Kind == EntryKindMinor {
			return true
		}
	}
	return false
}

// HasPatchUpdate reports whether the release has an entry of patch kind.
// A nil Release reports false.
func (r *Release) HasPatchUpdate() bool {
	if r == nil {
		return false
	}
	for _, entry := range r.entries {
		if entry.Typ.Kind == EntryKindPatch {
			return true
		}
	}
	return false
}

// AddBreakingChange records a breaking change entry.
func (r *Release) AddBreakingChange(shortHash, longHash, author, subject string) {
	r.AddScopedBreakingChange(shortHash, longHash, author, subject, "")
}

// AddScopedBreakingChange records a breaking change entry that carries the
// scope of the commit it comes from. An empty scope is the same as
// AddBreakingChange.
func (r *Release) AddScopedBreakingChange(shortHash, longHash, author, subject, scope string) {
	typ := breakingChangeType
	typ.Scope = scope
	r.breaking = append(r.breaking, Entry{
		ShortHash: shortHash,
		LongHash:  longHash,
		Author:    author,
		Subject:   subject,
		Typ:       typ,
	})
}

// Add records a regular change entry.
func (r *Release) Add(shortHash, longHash, author, subject string, typ EntryType) {
	r.entries = append(r.entries, Entry{
		ShortHash: shortHash,
		LongHash:  longHash,
		Author:    author,
		Subject:   subject,
		Typ:       typ,
	})
}
