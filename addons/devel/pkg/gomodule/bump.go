// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gomodule

import (
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/mod/semver"
)

// tagVersion is the numeric core of a release tag.
type tagVersion struct{ major, minor, patch int }

// parseTag parses a release tag of the form <prefix>vMAJOR.MINOR.PATCH, the
// single parser shared by all bump helpers.
//
// Prerelease policy: a prerelease suffix (-rc.1) and build metadata (+meta)
// are ignored and only the numeric core is used, so bumping v1.2.3-rc.1
// yields v1.2.4 (patch), v1.3.0 (minor) or v2.0.0 (major). Every result is
// strictly greater than the prerelease tag, and a bump never produces a
// prerelease. A patch bump therefore skips the final v1.2.3; release that
// version manually if it is wanted.
//
// Errors name the tag: it must start with prefix+"v", be valid semver and
// carry all three numeric components (the shorthand v1.2 is rejected).
func parseTag(prefix, tag string) (tagVersion, error) {
	rest, ok := strings.CutPrefix(tag, prefix+"v")
	if !ok {
		return tagVersion{}, fmt.Errorf("invalid version: %s: missing prefix %q", tag, prefix+"v")
	}
	if !semver.IsValid("v" + rest) {
		return tagVersion{}, fmt.Errorf("invalid version: %s: not a semantic version", tag)
	}
	core := rest
	if i := strings.IndexAny(core, "-+"); i >= 0 {
		core = core[:i]
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return tagVersion{}, fmt.Errorf("invalid version: %s: want MAJOR.MINOR.PATCH", tag)
	}
	var n [3]int
	for i, s := range parts {
		x, err := strconv.Atoi(s)
		if err != nil {
			return tagVersion{}, fmt.Errorf("invalid version: %s: %w", tag, err)
		}
		n[i] = x
	}
	return tagVersion{n[0], n[1], n[2]}, nil
}

// BumpKind selects which version component a breaking change or Go version
// sync bumps - the release policy equivalent of "is this treated like a
// semver-major event, or does it stay within minor versions".
type BumpKind string

const (
	BumpKindMajor BumpKind = "major"
	BumpKindMinor BumpKind = "minor"
)

// ParseBumpKind validates s as a BumpKind.
func ParseBumpKind(s string) (BumpKind, error) {
	switch k := BumpKind(s); k {
	case BumpKindMajor, BumpKindMinor:
		return k, nil
	default:
		return "", fmt.Errorf("invalid bump kind %q: must be %q or %q", s, BumpKindMajor, BumpKindMinor)
	}
}

// BumpStrategy selects how far a BumpKind bump advances that component.
type BumpStrategy string

const (
	// BumpStrategySingle advances the component by 1, e.g. 55 -> 56.
	BumpStrategySingle BumpStrategy = "single"
	// BumpStrategyHundred advances the component to the next full multiple
	// of 100 strictly greater than its current value, e.g. 55 -> 100,
	// 100 -> 200.
	BumpStrategyHundred BumpStrategy = "hundred"
	// BumpStrategyThousand advances the component to the next full
	// multiple of 1000 strictly greater than its current value, e.g.
	// 55 -> 1000, 1000 -> 2000.
	BumpStrategyThousand BumpStrategy = "thousand"
)

// ParseBumpStrategy validates s as a BumpStrategy.
func ParseBumpStrategy(s string) (BumpStrategy, error) {
	switch st := BumpStrategy(s); st {
	case BumpStrategySingle, BumpStrategyHundred, BumpStrategyThousand:
		return st, nil
	default:
		return "", fmt.Errorf("invalid bump strategy %q: must be %q, %q, or %q", s, BumpStrategySingle, BumpStrategyHundred, BumpStrategyThousand)
	}
}

// nextBumpValue advances current per strategy. Always strictly greater than
// current, even when current already sits exactly on a "hundred"/"thousand"
// boundary, since a bump must always produce a new, higher version.
func nextBumpValue(current int, strategy BumpStrategy) int {
	switch strategy {
	case BumpStrategyHundred:
		return (current/100 + 1) * 100
	case BumpStrategyThousand:
		return (current/1000 + 1) * 1000
	default:
		return current + 1
	}
}

// bumpSignificant bumps tag's major or minor component (per kind), advancing
// it per strategy - the configurable equivalent of bumpMajor/bumpMinor used
// for breaking changes and Go version syncs, where a project may prefer to
// jump straight to the next full hundred/thousand minor instead of just
// incrementing by one (see the compatibility-block release policy).
func bumpSignificant(prefix, tag string, kind BumpKind, strategy BumpStrategy) (string, error) {
	v, err := parseTag(prefix, tag)
	if err != nil {
		return "", err
	}
	major, minor := v.major, v.minor

	if kind == BumpKindMinor {
		return fmt.Sprintf("%sv%d.%d.0", prefix, major, nextBumpValue(minor, strategy)), nil
	}
	return fmt.Sprintf("%sv%d.0.0", prefix, nextBumpValue(major, strategy)), nil
}
