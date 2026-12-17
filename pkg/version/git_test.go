// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package version

import (
	"os"
	"os/exec"
	"regexp"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func gitAvailable(t *testing.T) bool {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
		return false
	}
	return true
}

func newTaggedRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "one")
	gitRun(t, dir, "tag", "v1.2.3")
	return dir
}

func TestOfDirTagAndPseudo(t *testing.T) {
	dir := newTaggedRepo(t)

	v := OfDir(dir)
	testutils.Equal(t, "v1.2.3", v.String())
	testutils.Equal(t, 0, Compare(v, "v1.2.3"))

	if err := os.WriteFile(dir+"/f", []byte("x"), 0o600); !testutils.NoError(t, err) {
		return
	}
	gitRun(t, dir, "add", "f")
	testutils.Equal(t, "v1.2.3+dirty", OfDir(dir).String())

	gitRun(t, dir, "commit", "-q", "-m", "two")
	re := regexp.MustCompile(`^v1\.2\.4-0\.\d{14}-[0-9a-f]{12}$`)
	got := OfDir(dir).String()
	testutils.Assert(t, re.MatchString(got), got)
	testutils.Equal(t, 1, Compare(OfDir(dir), "v1.2.3"))
}

func TestOfDirFromOutsideCwd(t *testing.T) {
	dir := newTaggedRepo(t)
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "two")
	other := t.TempDir()
	t.Chdir(other)

	re := regexp.MustCompile(`^v1\.2\.4-0\.\d{14}-[0-9a-f]{12}$`)
	got := OfDir(dir).String()
	testutils.Assert(t, re.MatchString(got), got)

	// Date fallback path: no date given, getCommitTime must read dir's repo.
	want, ok := gitVersion(dir, "abc1234", false, "")
	testutils.Assert(t, ok)
	testutils.Equal(t, got, want.String())
	testutils.Assert(t, getCommitTime(dir) != "")
	testutils.Equal(t, "", getCommitTime(other))
}

func TestOfDirPrereleaseTag(t *testing.T) {
	if !gitAvailable(t) {
		return
	}
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "one")
	gitRun(t, dir, "tag", "v1.2.4-rc.1")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "two")

	re := regexp.MustCompile(`^v1\.2\.4-rc\.1\.0\.\d{14}-[0-9a-f]{12}$`)
	got := OfDir(dir)
	testutils.Assert(t, re.MatchString(got.String()), got.String())
	testutils.Assert(t, got.IsValid(), got.String())
	testutils.Equal(t, 1, Compare(got, "v1.2.4-rc.1"))
}

func TestOfDirBuildMetadataTag(t *testing.T) {
	if !gitAvailable(t) {
		return
	}
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "one")
	gitRun(t, dir, "tag", "v1.3.0+meta")

	testutils.Equal(t, "v1.3.0+meta", OfDir(dir).String())

	if err := os.WriteFile(dir+"/f", []byte("x"), 0o600); !testutils.NoError(t, err) {
		return
	}
	gitRun(t, dir, "add", "f")
	got := OfDir(dir)
	testutils.Equal(t, "v1.3.0+meta.dirty", got.String())
	testutils.Assert(t, got.IsValid(), got.String())

	// After the tag the build metadata is dropped, as Go does.
	gitRun(t, dir, "commit", "-q", "-m", "two")
	re := regexp.MustCompile(`^v1\.3\.1-0\.\d{14}-[0-9a-f]{12}$`)
	after := OfDir(dir).String()
	testutils.Assert(t, re.MatchString(after), after)
}

func TestPseudoBase(t *testing.T) {
	tests := []struct{ in, want string }{
		{"v1.2.3", "v1.2.4-0"},
		{"v1.2.3+b", "v1.2.4-0"},
		{"v1.2.3-rc.1", "v1.2.3-rc.1.0"},
		{"v1.2.3-rc.1+b", "v1.2.3-rc.1.0"},
	}
	for _, tt := range tests {
		testutils.Equal(t, tt.want, pseudoBase(tt.in), tt.in)
	}
}

func TestOfDirSkipsInvalidSemverTags(t *testing.T) {
	if !gitAvailable(t) {
		return
	}
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "a")
	gitRun(t, dir, "tag", "v1.2.0")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "b")
	gitRun(t, dir, "tag", "v1.2.3.4")
	gitRun(t, dir, "tag", "v1.x.y")
	gitRun(t, dir, "tag", "v01.2.3")
	gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "c")

	re := regexp.MustCompile(`^v1\.2\.1-0\.\d{14}-[0-9a-f]{12}$`)
	got := OfDir(dir).String()
	testutils.Assert(t, re.MatchString(got), got)

	// HEAD exactly at an invalid tag still resolves to the earlier valid one.
	gitRun(t, dir, "tag", "v1.2.3.4-foo")
	got = OfDir(dir).String()
	testutils.Assert(t, re.MatchString(got), got)
}

func TestOfDirPseudoAfterLargePatchTag(t *testing.T) {
	if !gitAvailable(t) {
		return
	}
	tests := []struct{ tag, prefix string }{
		{"v1.2.9223372036854775807", `v1\.2\.9223372036854775808`},
		{"v1.2.99999999999999999999", `v1\.2\.100000000000000000000`},
		{"v1.2.18446744073709551615", `v1\.2\.18446744073709551616`},
	}
	for _, tt := range tests {
		t.Run(tt.tag, func(t *testing.T) {
			dir := t.TempDir()
			gitRun(t, dir, "init", "-q")
			gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "a")
			gitRun(t, dir, "tag", tt.tag)
			gitRun(t, dir, "commit", "-q", "--allow-empty", "-m", "b")

			v := OfDir(dir)
			got := v.String()
			re := regexp.MustCompile(`^` + tt.prefix + `-0\.\d{14}-[0-9a-f]{12}$`)
			testutils.Assert(t, re.MatchString(got), got)
			testutils.Assert(t, IsValid(got), got)
			testutils.Equal(t, 1, Compare(v, Version(tt.tag)))
		})
	}
}
