// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package version

import "strings"

// semver is a minimal semantic version parser and comparator. It follows the
// semantics of golang.org/x/mod/semver: versions must start with "v", the
// minor and patch parts may be omitted ("v1", "v1.2"), pre-release and build
// metadata are allowed only on a full vMAJOR.MINOR.PATCH, and build metadata is
// ignored when comparing.
type semver struct {
	major, minor, patch string
	prerelease          string // including leading "-"
	build               string // including leading "+"
}

func parseSemver(v string) (p semver, ok bool) {
	if v == "" || v[0] != 'v' {
		return
	}
	p.major, v, ok = parseSemverInt(v[1:])
	if !ok {
		return p, false
	}
	if v == "" {
		p.minor, p.patch = "0", "0"
		return p, true
	}
	if v[0] != '.' {
		return p, false
	}
	p.minor, v, ok = parseSemverInt(v[1:])
	if !ok {
		return p, false
	}
	if v == "" {
		p.patch = "0"
		return p, true
	}
	if v[0] != '.' {
		return p, false
	}
	p.patch, v, ok = parseSemverInt(v[1:])
	if !ok {
		return p, false
	}
	if v != "" && v[0] == '-' {
		i := strings.IndexByte(v, '+')
		if i < 0 {
			i = len(v)
		}
		if !validSemverIdents(v[1:i], true) {
			return p, false
		}
		p.prerelease, v = v[:i], v[i:]
	}
	if v != "" && v[0] == '+' {
		if !validSemverIdents(v[1:], false) {
			return p, false
		}
		p.build, v = v, ""
	}
	return p, v == ""
}

// parseSemverInt consumes a leading non-negative decimal integer without
// leading zeros and returns it with the remainder.
func parseSemverInt(v string) (num, rest string, ok bool) {
	i := 0
	for i < len(v) && v[i] >= '0' && v[i] <= '9' {
		i++
	}
	if i == 0 || (v[0] == '0' && i > 1) {
		return "", "", false
	}
	return v[:i], v[i:], true
}

// validSemverIdents reports whether s is a non-empty dot separated list of
// non-empty identifiers of [0-9A-Za-z-]. When noLeadingZero is set, numeric
// identifiers must not have leading zeros (pre-release rule).
func validSemverIdents(s string, noLeadingZero bool) bool {
	if s == "" {
		return false
	}
	for _, id := range strings.Split(s, ".") {
		if id == "" {
			return false
		}
		numeric := true
		for i := 0; i < len(id); i++ {
			c := id[i]
			switch {
			case c >= '0' && c <= '9':
			case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '-':
				numeric = false
			default:
				return false
			}
		}
		if noLeadingZero && numeric && len(id) > 1 && id[0] == '0' {
			return false
		}
	}
	return true
}

func semverIsValid(v string) bool {
	_, ok := parseSemver(v)
	return ok
}

// semverBuild returns the build metadata including the leading "+", or "".
func semverBuild(v string) string {
	p, ok := parseSemver(v)
	if !ok {
		return ""
	}
	return p.build
}

// semverPrerelease returns the pre-release including the leading "-", or "".
func semverPrerelease(v string) string {
	p, ok := parseSemver(v)
	if !ok {
		return ""
	}
	return p.prerelease
}

// semverCompare returns -1, 0 or +1. Invalid versions are equal to each other
// and less than any valid version.
func semverCompare(v, w string) int {
	pv, okv := parseSemver(v)
	pw, okw := parseSemver(w)
	switch {
	case !okv && !okw:
		return 0
	case !okv:
		return -1
	case !okw:
		return +1
	}
	if c := compareSemverInt(pv.major, pw.major); c != 0 {
		return c
	}
	if c := compareSemverInt(pv.minor, pw.minor); c != 0 {
		return c
	}
	if c := compareSemverInt(pv.patch, pw.patch); c != 0 {
		return c
	}
	return compareSemverPrerelease(pv.prerelease, pw.prerelease)
}

func compareSemverInt(x, y string) int {
	if x == y {
		return 0
	}
	if len(x) != len(y) {
		if len(x) < len(y) {
			return -1
		}
		return +1
	}
	if x < y {
		return -1
	}
	return +1
}

func compareSemverPrerelease(x, y string) int {
	if x == y {
		return 0
	}
	// A version without pre-release has higher precedence.
	if x == "" {
		return +1
	}
	if y == "" {
		return -1
	}
	xs := strings.Split(x[1:], ".")
	ys := strings.Split(y[1:], ".")
	for i := 0; i < len(xs) && i < len(ys); i++ {
		a, b := xs[i], ys[i]
		if a == b {
			continue
		}
		an, bn := isNumericIdent(a), isNumericIdent(b)
		switch {
		case an && bn:
			return compareSemverInt(a, b)
		case an:
			return -1
		case bn:
			return +1
		case a < b:
			return -1
		default:
			return +1
		}
	}
	switch {
	case len(xs) < len(ys):
		return -1
	case len(xs) > len(ys):
		return +1
	}
	return 0
}

func isNumericIdent(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}
