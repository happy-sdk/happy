// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package version

import (
	"errors"
	"os"
	"os/exec"
	"regexp"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestParse(t *testing.T) {
	tests := []struct {
		input    string
		expected string
		wantErr  bool
	}{
		{"v1.2.3", "v1.2.3", false},
		{"1.2.3", "v1.2.3", false}, // Should add "v" prefix
		{"v0.0.1-alpha", "v0.0.1-alpha", false},
		{"invalid", "", true},   // Invalid version
		{"v1.2", "v1.2", false}, // Shorthand is valid
		{"1.x.3", "", true},     // Invalid characters
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			v, err := Parse(tt.input)
			if tt.wantErr {
				testutils.ErrorIs(t, err, Error)
			} else {
				testutils.NoError(t, err)
			}
			testutils.Equal(t, tt.expected, v.String())
		})
	}
}

func TestVersionString(t *testing.T) {
	testutils.Equal(t, "v1.2.3+build.123", Version("v1.2.3+build.123").String())
}

func TestIsValid(t *testing.T) {
	for _, s := range []string{"v1", "v1.2", "v1.2.3", "v1.2.3-rc.1+b"} {
		testutils.Assert(t, IsValid(s), s)
		testutils.Assert(t, Version(s).IsValid(), s)
	}
	for _, s := range []string{"", "1.2.3", "v", "vx", "v1.2.3.4", "v01.2.3", "v1.2-rc"} {
		testutils.Assert(t, !IsValid(s), s)
		testutils.Assert(t, !Version(s).IsValid(), s)
	}
}

func TestBuildMetadata(t *testing.T) {
	tests := []struct {
		input    Version
		expected string
	}{
		{"v1.2.3+build.123", "build.123"},
		{"v1.2.3", ""},
		{"v0.0.1-dev+git.abc123", "git.abc123"},
		{"v1.2.3-rc.1+b.1", "b.1"},
		{"v1.2", ""},
		{"", ""},
		{"garbage+x", ""},
	}

	for _, tt := range tests {
		testutils.Equal(t, tt.expected, tt.input.Build(), string(tt.input))
	}
}

func TestCurrentVersionFormat(t *testing.T) {
	v := Current().String()

	validVersion := regexp.MustCompile(`^v(?P<major>0|[1-9]\d*)\.(?P<minor>0|[1-9]\d*)\.(?P<patch>0|[1-9]\d*)(?:-(?P<prerelease>(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?(?:\+(?P<buildmetadata>[0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$`)
	testutils.Assert(t, validVersion.MatchString(v), v)
	testutils.Assert(t, IsValid(v), v)
}

func TestPrerelease(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"v1.2.3-alpha", "alpha"},
		{"v1.2.3", ""},
		{"v0.0.1-dev", "dev"},
		{"v1.2.3-rc.1+build", "rc.1"},
		{"v1.2.3-a-b", "a-b"},
		{"v1.0.0-rc-", "rc-"},
		{"v1.0.0--", "-"},
		{"v1.0.0-a-b-", "a-b-"},
		{"v1.2.3+build", ""},
		{"v1.2", ""},
		{"", ""},
		{"nonsense-alpha", ""},
	}

	for _, tt := range tests {
		testutils.Equal(t, tt.expected, Prerelease(tt.input), tt.input)
	}
}

func TestIsDev(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"v0.0.1-devel", true},
		{"v0.0.1-devel+git.abc", true},
		{"v1.2.3-alpha", false},
		{"v1.2.3-develop", false},
		{"v1.2.3-devel.1", false},
		{"v1.0.0-devel-", false},
		{"v1.2.3", false},
		{"", false},
		{"devel", false},
	}

	for _, tt := range tests {
		testutils.Equal(t, tt.expected, IsDev(tt.input), tt.input)
	}
}

func TestCompare(t *testing.T) {
	tests := []struct {
		v, w Version
		want int
	}{
		{"v1.2.3", "v1.2.3", 0},
		{"v1.2.3", "v1.2.4", -1},
		{"v1.3.0", "v1.2.9", 1},
		{"v2.0.0", "v10.0.0", -1},
		{"v1.2.3-alpha", "v1.2.3", -1},
		{"v1.2.3-alpha", "v1.2.3-beta", -1},
		{"v1.2.3-rc.2", "v1.2.3-rc.10", -1},
		{"v1.2.3+a", "v1.2.3+b", 0},
		{"v1.2", "v1.2.0", 0},
		{"v1", "v1.0.0", 0},
		{"invalid", "v1.0.0", -1},
		{"v1.0.0", "invalid", 1},
		{"invalid", "other", 0},
	}
	for _, tt := range tests {
		testutils.Equal(t, tt.want, Compare(tt.v, tt.w), string(tt.v)+" vs "+string(tt.w))
	}
}

func TestSetting(t *testing.T) {
	var s Setting
	b, err := (new(Setting)).MarshalSetting()
	testutils.NoError(t, err)
	testutils.Equal(t, 0, len(b))

	in := Setting("v1.2.3-rc.1+b")
	b, err = in.MarshalSetting()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "v1.2.3-rc.1+b", string(b))

	if !testutils.NoError(t, s.UnmarshalSetting(b)) {
		return
	}
	testutils.Equal(t, in, s)
	testutils.Equal(t, "v1.2.3-rc.1+b", s.String())
	testutils.Equal(t, Version("v1.2.3-rc.1+b"), Version(s))
}

func TestIncrementPatchVersion(t *testing.T) {
	tests := []struct{ in, want string }{
		{"v1.2.3", "v1.2.4"},
		{"v0.0.0", "v0.0.1"},
		{"v1.2.9", "v1.2.10"},
		{"1.2.3", "1.2.3"},       // no prefix: unchanged
		{"v1.2", "v1.2"},         // shorthand: unchanged
		{"v1.2.3.4", "v1.2.3.4"}, // too many parts
		{"v1.x.3", "v1.x.3"},     // not numeric
		{"v1.2.x", "v1.2.x"},
		{"", ""},
	}
	for _, tt := range tests {
		testutils.Equal(t, tt.want, incrementPatchVersion(tt.in), tt.in)
	}
}

func TestOfDirOutsideGit(t *testing.T) {
	re := regexp.MustCompile(`^v0\.0\.1-devel\+\d+$`)
	got := OfDir(t.TempDir())
	testutils.Assert(t, re.MatchString(got.String()), got.String())
	testutils.Assert(t, got.IsValid())
	testutils.Assert(t, IsDev(got.String()))
	testutils.Assert(t, strings.HasPrefix(fallbackVersion().String(), "v0.0.1-devel+"))
}

func TestOfDirWorkingDir(t *testing.T) {
	dir := newTaggedRepo(t)
	t.Chdir(dir)
	testutils.Equal(t, "v1.2.3", OfDir("").String())
	testutils.Equal(t, "v1.2.3", OfDir(".").String())
}

func TestOfDirUntaggedRepo(t *testing.T) {
	if !gitAvailable(t) {
		return
	}
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "one")
	re := regexp.MustCompile(`^v0\.0\.1-devel\+git\.[0-9a-f]{7}\.\d+$`)
	got := OfDir(dir).String()
	testutils.Assert(t, re.MatchString(got), got)
	testutils.Assert(t, IsValid(got), got)
}

func TestErrorSentinel(t *testing.T) {
	_, err := Parse("nope")
	testutils.Assert(t, errors.Is(err, Error))
}

func TestFromBuildInfoIgnoresWorkingDirectory(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) bool {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
			"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
		out, err := cmd.CombinedOutput()
		return testutils.NoError(t, err, string(out))
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	if !run("init", "-q") ||
		!run("commit", "-q", "--allow-empty", "-m", "x") ||
		!run("tag", "v9.9.9") {
		return
	}
	t.Chdir(repo)

	bi := &debug.BuildInfo{
		Main: debug.Module{Path: "example.com/app", Version: "(devel)"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "0123456789abcdef"},
			{Key: "vcs.time", Value: "2024-01-02T03:04:05Z"},
			{Key: "vcs.modified", Value: "true"},
		},
	}
	testutils.Equal(t, Version("v0.0.1-devel+git.0123456.1704164645.dirty"), fromBuildInfo(bi))

	// No vcs settings: the fallback version, never the tag of the cwd.
	bi.Settings = nil
	v := fromBuildInfo(bi)
	testutils.Assert(t, strings.HasPrefix(v.String(), "v0.0.1-devel+"), "got %s", v)
	testutils.Assert(t, !strings.Contains(v.String(), "9.9.9"), "got %s", v)
}

func TestFromBuildInfo(t *testing.T) {
	vcs := func(rev, tm, modified string) []debug.BuildSetting {
		var s []debug.BuildSetting
		if rev != "" {
			s = append(s, debug.BuildSetting{Key: "vcs.revision", Value: rev})
		}
		if tm != "" {
			s = append(s, debug.BuildSetting{Key: "vcs.time", Value: tm})
		}
		if modified != "" {
			s = append(s, debug.BuildSetting{Key: "vcs.modified", Value: modified})
		}
		return s
	}
	const rev = "0123456789abcdef"
	const tm = "2024-01-02T03:04:05Z" // unix 1704164645
	const pseudo = "v0.40.2-0.20250622225330-8992fbf30020"

	tests := []struct {
		name     string
		path     string
		version  string
		settings []debug.BuildSetting
		want     string
	}{
		{"tag", "example.com/app", "v1.2.3", vcs(rev, tm, "true"), "v1.2.3"},
		{"pseudo clean", "example.com/app", pseudo, vcs(rev, tm, "false"), pseudo},
		{"pseudo dirty", "example.com/app", pseudo, vcs(rev, tm, "true"), pseudo + "+dirty"},
		{"pseudo no vcs", "example.com/app", pseudo, nil, pseudo},
		{"devel clean", "example.com/app", "(devel)", vcs(rev, tm, "false"), "v0.0.1-devel+git.0123456.1704164645"},
		{"devel dirty", "example.com/app", "(devel)", vcs(rev, tm, "true"), "v0.0.1-devel+git.0123456.1704164645.dirty"},
		{"devel no time", "example.com/app", "(devel)", vcs(rev, "", ""), "v0.0.1-devel+git.0123456"},
		{"devel bad time", "example.com/app", "(devel)", vcs(rev, "yesterday", ""), "v0.0.1-devel+git.0123456"},
		{"devel short rev", "example.com/app", "(devel)", vcs("abc", tm, ""), "v0.0.1-devel+git.abc.1704164645"},
		{"devel empty version", "example.com/app", "", vcs(rev, tm, ""), "v0.0.1-devel+git.0123456.1704164645"},
		{"major 2", "example.com/app/v2", "(devel)", vcs(rev, tm, ""), "v2.0.1-devel+git.0123456.1704164645"},
		{"major 10 dirty", "example.com/app/v10", "(devel)", vcs(rev, tm, "true"), "v10.0.1-devel+git.0123456.1704164645.dirty"},
		{"v non number", "example.com/app/vnext", "(devel)", vcs(rev, tm, ""), "v0.0.1-devel+git.0123456.1704164645"},
		{"bare v", "example.com/app/v", "(devel)", vcs(rev, tm, ""), "v0.0.1-devel+git.0123456.1704164645"},
		{"v1 is no major suffix", "example.com/app/v1", "(devel)", vcs(rev, tm, ""), "v0.0.1-devel+git.0123456.1704164645"},
		{"v with sign", "example.com/app/v+2", "(devel)", vcs(rev, tm, ""), "v0.0.1-devel+git.0123456.1704164645"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bi := &debug.BuildInfo{
				Main:     debug.Module{Path: tt.path, Version: tt.version},
				Settings: tt.settings,
			}
			testutils.Equal(t, Version(tt.want), fromBuildInfo(bi))
		})
	}

	t.Run("fallback", func(t *testing.T) {
		for _, bi := range []*debug.BuildInfo{
			nil,
			{Main: debug.Module{Path: "example.com/app/v2", Version: "(devel)"}},
			{Main: debug.Module{Path: "example.com/app", Version: "(devel)"}, Settings: vcs("", tm, "true")},
		} {
			v := fromBuildInfo(bi)
			testutils.HasPrefix(t, v.String(), "v0.0.1-devel+")
			testutils.Assert(t, v.IsValid(), "got %s", v)
		}
	})
}

func TestCurrent(t *testing.T) {
	v := Current()
	testutils.Assert(t, v.IsValid(), "got %s", v)
}
