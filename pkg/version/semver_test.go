// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package version

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// The expectations match golang.org/x/mod/semver (v0.44.0), which the
// package used before. They were also cross-checked against it with a
// randomised differential run.
func TestSemverValidity(t *testing.T) {
	tests := []struct {
		in         string
		valid      bool
		build, pre string
	}{
		{"v1.2.3", true, "", ""},
		{"v0.0.0", true, "", ""},
		{"v1.2", true, "", ""}, // shorthand
		{"v1", true, "", ""},   // shorthand
		{"v1.2.3-alpha.1", true, "", "-alpha.1"},
		{"v1.2.3-alpha.1+build.5", true, "+build.5", "-alpha.1"},
		{"v1.2.3+build", true, "+build", ""},
		{"v1.2.3+001", true, "+001", ""},
		{"v1.2.3-0.a-b", true, "", "-0.a-b"},
		{"v1.2-alpha", false, "", ""}, // pre-release needs full version
		{"v1-alpha", false, "", ""},
		{"v1.2+build", false, "", ""},
		{"1.2.3", false, "", ""}, // no v prefix
		{"", false, "", ""},
		{"v", false, "", ""},
		{"v01.2.3", false, "", ""},
		{"v1.02.3", false, "", ""},
		{"v1.2.03", false, "", ""},
		{"v1.2.3.4", false, "", ""},
		{"v1.2.", false, "", ""},
		{"v1..3", false, "", ""},
		{"v1.2.3-", false, "", ""},
		{"v1.2.3-01", false, "", ""},
		{"v1.2.3-a..b", false, "", ""},
		{"v1.2.3-a_b", false, "", ""},
		{"v1.2.3+", false, "", ""},
		{"v1.2.3+a..b", false, "", ""},
		{"v1.2.3+a+b", false, "", ""},
		{"v1.x.3", false, "", ""},
		{"v1.2.3 ", false, "", ""},
	}
	for _, tt := range tests {
		testutils.Equal(t, tt.valid, IsValid(tt.in), tt.in)
		testutils.Equal(t, tt.build, semverBuild(tt.in), tt.in)
		testutils.Equal(t, tt.pre, semverPrerelease(tt.in), tt.in)
	}
}

func TestSemverCompare(t *testing.T) {
	// Each row is ordered: every version is lower than the ones after it.
	ordered := []string{
		"invalid",
		"v0.0.0",
		"v1.0.0-alpha",
		"v1.0.0-alpha.1",
		"v1.0.0-alpha.beta",
		"v1.0.0-beta",
		"v1.0.0-beta.2",
		"v1.0.0-beta.11",
		"v1.0.0-rc.1",
		"v1.0.0",
		"v1.0.1",
		"v1.2.0",
		"v1.10.0",
		"v2.0.0",
		"v10.0.0",
		"v99999999999999999999.0.0",
	}
	for i, a := range ordered {
		for j, b := range ordered {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			testutils.Equal(t, want, semverCompare(a, b), a+" vs "+b)
		}
	}

	equal := [][2]string{
		{"v1", "v1.0.0"},
		{"v1.2", "v1.2.0"},
		{"v1.2.3+a", "v1.2.3+b"}, // build metadata ignored
		{"v1.2.3-rc.1+a", "v1.2.3-rc.1"},
		{"bad", "worse"}, // invalid versions are equal
		{"", "v"},
	}
	for _, p := range equal {
		testutils.Equal(t, 0, semverCompare(p[0], p[1]), p[0]+" vs "+p[1])
		testutils.Equal(t, 0, Compare(Version(p[0]), Version(p[1])), p[0]+" vs "+p[1])
	}
}
