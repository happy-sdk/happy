// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gomodule

import (
	"errors"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/session"
	"golang.org/x/mod/modfile"
)

// withFakeShowGoModAt substitutes showGoModAt for the duration of the test
// with fn, so SyncOwnGoVersion's decision logic can be exercised without a
// real session or git repository.
func withFakeShowGoModAt(t *testing.T, fn func(rootPath, ref string) (string, error)) {
	t.Helper()
	orig := showGoModAt
	showGoModAt = func(_ *session.Context, rootPath, ref string) (string, error) {
		return fn(rootPath, ref)
	}
	t.Cleanup(func() { showGoModAt = orig })
}

func newTestPackage(t *testing.T, goVersion, tagPrefix, lastReleaseTag string, internal bool) *Package {
	t.Helper()
	mf, err := modfile.Parse("go.mod", []byte("module example.com/mod\n\ngo "+goVersion+"\n"), nil)
	if !testutils.NoError(t, err, "failed to parse fixture go.mod") {
		t.FailNow()
	}
	return &Package{
		Import:         "example.com/mod",
		TagPrefix:      tagPrefix,
		Modfile:        mf,
		IsInternal:     internal,
		LastReleaseTag: lastReleaseTag,
	}
}

func TestPackage_SyncGoVersion(t *testing.T) {
	t.Run("no-op when already in sync", func(t *testing.T) {
		p := newTestPackage(t, "1.25.0", "pkg/mod/", "pkg/mod/v1.2.3", false)
		if !testutils.NoError(t, p.SyncGoVersion("1.25.0", BumpKindMajor, BumpStrategySingle)) {
			return
		}
		testutils.Assert(t, !p.NeedsRelease, "expected NeedsRelease to stay false when go version already matches")
		testutils.Equal(t, "1.25.0", p.Modfile.Go.Version, "go version")
	})

	t.Run("updates and bumps major when out of sync", func(t *testing.T) {
		p := newTestPackage(t, "1.25.0", "pkg/mod/", "pkg/mod/v1.2.3", false)
		if !testutils.NoError(t, p.SyncGoVersion("1.26.4", BumpKindMajor, BumpStrategySingle)) {
			return
		}
		testutils.Assert(t, p.NeedsRelease, "expected NeedsRelease to become true when go version differs from root")
		testutils.Equal(t, "1.26.4", p.Modfile.Go.Version, "go version")
		testutils.Equal(t, "pkg/mod/v2.0.0", p.NextReleaseTag, "next release tag")
	})

	t.Run("bumps minor to the next full hundred when configured", func(t *testing.T) {
		p := newTestPackage(t, "1.25.0", "pkg/mod/", "pkg/mod/v1.55.3", false)
		if !testutils.NoError(t, p.SyncGoVersion("1.27.0", BumpKindMinor, BumpStrategyHundred)) {
			return
		}
		testutils.Equal(t, "pkg/mod/v1.100.0", p.NextReleaseTag, "next release tag")
	})

	t.Run("does not override an already-set next release tag that is already higher", func(t *testing.T) {
		p := newTestPackage(t, "1.25.0", "pkg/mod/", "pkg/mod/v1.2.3", false)
		p.NextReleaseTag = "pkg/mod/v2.0.0" // e.g. already bumped minor/major by changelog
		if !testutils.NoError(t, p.SyncGoVersion("1.26.4", BumpKindMajor, BumpStrategySingle)) {
			return
		}
		testutils.Equal(t, "pkg/mod/v2.0.0", p.NextReleaseTag, "next release tag")
	})

	// Regression: a package with ordinary (non-breaking) commits since its
	// last tag gets an ordinary +1 minor bump from getChangelog before
	// SyncGoVersion ever runs. SyncGoVersion used to only apply its own
	// bump when NextReleaseTag was still unset/unchanged, so that smaller
	// ordinary bump silently won even when the Go version sync's bump
	// (e.g. a "hundred" jump) was actually larger. It must compare the two
	// and take whichever is bigger.
	t.Run("overrides an already-set next release tag that is lower", func(t *testing.T) {
		p := newTestPackage(t, "1.25.0", "pkg/mod/", "pkg/mod/v1.55.3", false)
		p.NextReleaseTag = "pkg/mod/v1.56.0" // e.g. ordinary minor bump from a feat commit
		if !testutils.NoError(t, p.SyncGoVersion("1.27.0", BumpKindMinor, BumpStrategyHundred)) {
			return
		}
		testutils.Equal(t, "pkg/mod/v1.100.0", p.NextReleaseTag, "next release tag")
	})

	t.Run("skips internal modules", func(t *testing.T) {
		p := newTestPackage(t, "1.25.0", "pkg/mod/", "pkg/mod/v1.2.3", true)
		if !testutils.NoError(t, p.SyncGoVersion("1.26.4", BumpKindMajor, BumpStrategySingle)) {
			return
		}
		testutils.Assert(t, !p.NeedsRelease, "expected internal modules to be skipped")
		testutils.Equal(t, "1.25.0", p.Modfile.Go.Version, "go version")
	})

	t.Run("no-op when root version is unknown", func(t *testing.T) {
		p := newTestPackage(t, "1.25.0", "pkg/mod/", "pkg/mod/v1.2.3", false)
		if !testutils.NoError(t, p.SyncGoVersion("", BumpKindMajor, BumpStrategySingle)) {
			return
		}
		testutils.Assert(t, !p.NeedsRelease, "expected no-op when root go version could not be determined")
	})
}

// TestPackage_SyncOwnGoVersion covers SyncGoVersion's counterpart for the
// root module: it has no external target to sync to, so it must instead
// notice its own go directive changed since its own last release tag.
func TestPackage_SyncOwnGoVersion(t *testing.T) {
	t.Run("no-op for internal modules", func(t *testing.T) {
		p := newTestPackage(t, "1.26.4", "", "v1.7.3", true)
		withFakeShowGoModAt(t, func(rootPath, ref string) (string, error) {
			t.Fatal("expected no git show call for an internal module")
			return "", nil
		})
		if !testutils.NoError(t, p.SyncOwnGoVersion(nil, "/repo", BumpKindMinor, BumpStrategyHundred)) {
			return
		}
	})

	t.Run("no-op for a first release", func(t *testing.T) {
		p := newTestPackage(t, "1.26.4", "", "v0.0.0", false)
		p.FirstRelease = true
		withFakeShowGoModAt(t, func(rootPath, ref string) (string, error) {
			t.Fatal("expected no git show call for a first release")
			return "", nil
		})
		if !testutils.NoError(t, p.SyncOwnGoVersion(nil, "/repo", BumpKindMinor, BumpStrategyHundred)) {
			return
		}
	})

	t.Run("no-op when the module has no go directive", func(t *testing.T) {
		mf, err := modfile.Parse("go.mod", []byte("module example.com/mod\n"), nil)
		if !testutils.NoError(t, err, "failed to parse fixture go.mod") {
			return
		}
		p := &Package{Import: "example.com/mod", Modfile: mf, LastReleaseTag: "v1.7.3"}
		withFakeShowGoModAt(t, func(rootPath, ref string) (string, error) {
			t.Fatal("expected no git show call when there's no go directive to compare")
			return "", nil
		})
		if !testutils.NoError(t, p.SyncOwnGoVersion(nil, "/repo", BumpKindMinor, BumpStrategyHundred)) {
			return
		}
	})

	t.Run("no-op when the last release tag doesn't resolve", func(t *testing.T) {
		p := newTestPackage(t, "1.27.0", "", "v1.7.3", false)
		withFakeShowGoModAt(t, func(rootPath, ref string) (string, error) {
			return "", errors.New("unknown revision")
		})
		if !testutils.NoError(t, p.SyncOwnGoVersion(nil, "/repo", BumpKindMinor, BumpStrategyHundred)) {
			return
		}
		testutils.Assert(t, !p.NeedsRelease, "expected no-op when the last release tag's go.mod can't be read")
	})

	t.Run("no-op when the go version is unchanged", func(t *testing.T) {
		p := newTestPackage(t, "1.27.0", "", "v1.7.3", false)
		withFakeShowGoModAt(t, func(rootPath, ref string) (string, error) {
			return "module example.com/mod\n\ngo 1.27.0\n", nil
		})
		if !testutils.NoError(t, p.SyncOwnGoVersion(nil, "/repo", BumpKindMinor, BumpStrategyHundred)) {
			return
		}
		testutils.Assert(t, !p.NeedsRelease, "expected no-op when the go version hasn't changed since the last release")
	})

	t.Run("bumps significant when the go version changed", func(t *testing.T) {
		p := newTestPackage(t, "1.27.0", "", "v1.7.3", false)
		withFakeShowGoModAt(t, func(rootPath, ref string) (string, error) {
			testutils.Equal(t, "v1.7.3", ref, "expected to look up go.mod at v1.7.3")
			return "module example.com/mod\n\ngo 1.26.4\n", nil
		})
		if !testutils.NoError(t, p.SyncOwnGoVersion(nil, "/repo", BumpKindMinor, BumpStrategyHundred)) {
			return
		}
		testutils.Assert(t, p.NeedsRelease, "expected NeedsRelease to become true when the go version changed")
		testutils.Equal(t, "v1.100.0", p.NextReleaseTag, "next release tag")
	})

	t.Run("keeps an already-pending bump that's higher", func(t *testing.T) {
		p := newTestPackage(t, "1.27.0", "", "v1.7.3", false)
		p.NextReleaseTag = "v2.0.0" // e.g. already bumped major by a breaking change
		withFakeShowGoModAt(t, func(rootPath, ref string) (string, error) {
			return "module example.com/mod\n\ngo 1.26.4\n", nil
		})
		if !testutils.NoError(t, p.SyncOwnGoVersion(nil, "/repo", BumpKindMinor, BumpStrategyHundred)) {
			return
		}
		testutils.Equal(t, "v2.0.0", p.NextReleaseTag, "next release tag")
	})

	t.Run("no-op when the historical go.mod is unparseable", func(t *testing.T) {
		p := newTestPackage(t, "1.27.0", "", "v1.7.3", false)
		withFakeShowGoModAt(t, func(rootPath, ref string) (string, error) {
			return "not a go.mod", nil
		})
		if !testutils.NoError(t, p.SyncOwnGoVersion(nil, "/repo", BumpKindMinor, BumpStrategyHundred)) {
			return
		}
		testutils.Assert(t, !p.NeedsRelease, "expected no-op when the historical go.mod can't be parsed")
	})
}

func TestOwnTags(t *testing.T) {
	tests := []struct {
		name, prefix, out string
		want              []string
	}{
		{"only nested", "lib/", "lib/sub/v1.0.0\nlib/sub/v1.1.0\n", nil},
		{"root only nested", "", "sdk/v1.0.0\n", nil},
		{"empty", "lib/", "", nil},
		{"mixed", "lib/", "lib/v1.2.0\nlib/sub/v9.0.0\nlib/v1.10.0\nlib/v1.9.0\n", []string{"v1.2.0", "v1.9.0", "v1.10.0"}},
		{"blank lines", "lib/", "\nlib/v1.0.0\n\n  \nlib/v1.1.0\n", []string{"v1.0.0", "v1.1.0"}},
		{"non semver ignored", "", "v1.0.0\nfoo\n", []string{"v1.0.0"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ownTags(tt.prefix, tt.out)
			if !testutils.Len(t, got, len(tt.want), "got %v, want %v", got, tt.want) {
				return
			}
			for i := range got {
				if !testutils.Equal(t, tt.want[i], got[i], "got %v, want %v", got, tt.want) {
					return
				}
			}
		})
	}
}
