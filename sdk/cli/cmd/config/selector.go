// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package config

import (
	"fmt"
	"strings"
)

// selector addresses a setting, one item of a list setting, or one field of
// such an item: key, key[id] or key[id].field. The field may be a dotted path
// into nested objects of the item.
type selector struct {
	// Key is the setting key; it may contain dots (git.remote.name).
	Key string
	// ID is the identity of the list item; valid when HasID is true.
	ID    string
	HasID bool
	// Field is the path of a field inside the item, empty for the whole item.
	Field string
}

// parseSelector parses key, key[id] and key[id].field. The id is everything
// between the first "[" and the first "]" after it, so it may contain dots and
// slashes (rules[acme/x].version). Errors name the selector text.
func parseSelector(s string) (selector, error) {
	open := strings.IndexByte(s, '[')
	if open < 0 {
		if s == "" || strings.ContainsAny(s, "]") {
			return selector{}, fmt.Errorf("invalid selector %q: want key, key[id] or key[id].field", s)
		}
		return selector{Key: s}, nil
	}
	if open == 0 {
		return selector{}, fmt.Errorf("invalid selector %q: missing key before %q", s, "[")
	}
	sel := selector{Key: s[:open], HasID: true}
	rest := s[open+1:]
	end := strings.IndexByte(rest, ']')
	if end < 0 {
		return selector{}, fmt.Errorf("invalid selector %q: key %q has an unterminated %q", s, sel.Key, "[")
	}
	sel.ID = rest[:end]
	if sel.ID == "" {
		return selector{}, fmt.Errorf("invalid selector %q: key %q has an empty item id", s, sel.Key)
	}
	rest = rest[end+1:]
	switch {
	case rest == "":
		return sel, nil
	case rest[0] != '.':
		return selector{}, fmt.Errorf("invalid selector %q: key %q has %q after the item id, want .field", s, sel.Key, rest)
	}
	sel.Field = rest[1:]
	if sel.Field == "" || strings.HasPrefix(sel.Field, ".") || strings.HasSuffix(sel.Field, ".") ||
		strings.Contains(sel.Field, "..") || strings.ContainsAny(sel.Field, "[]") {
		return selector{}, fmt.Errorf("invalid selector %q: key %q has an invalid field path %q", s, sel.Key, sel.Field)
	}
	return sel, nil
}

// String returns the selector in the form it is parsed from.
func (s selector) String() string {
	if !s.HasID {
		return s.Key
	}
	out := s.Key + "[" + s.ID + "]"
	if s.Field != "" {
		out += "." + s.Field
	}
	return out
}
