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
