// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gomodule

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/session"
)

// gitRepo runs git in dir and fails the test on error.
func gitRepo(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	testutils.NoError(t, err, "git %v: %s", args, out)
	if err != nil {
		t.FailNow()
	}
}

// writeModule creates dir/rel with a go.mod for importPath and one source file.
func writeModule(t *testing.T, root, rel, importPath string) string {
	t.Helper()
	dir := filepath.Join(root, filepath.FromSlash(rel))
	if !testutils.NoError(t, os.MkdirAll(dir, 0o755)) {
		t.FailNow()
	}
	gomod := "module " + importPath + "\n\ngo 1.21\n"
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o644)) ||
		!testutils.NoError(t, os.WriteFile(filepath.Join(dir, "x.go"), []byte("package x\n"), 0o644)) {
		t.FailNow()
	}
	return dir
}

// newRepo creates an empty git repository with no tags.
func newRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	gitRepo(t, root, "init", "-q")
	return root
}

func loadPkg(t *testing.T, root, rel string) (*Package, *session.Context) {
	t.Helper()
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)
	p, err := Load(sess, root, filepath.Join(root, filepath.FromSlash(rel)))
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return p, sess
}

func TestLoadReleaseInfoFirstRelease(t *testing.T) {
	tests := []struct {
		name     string
		rel      string
		imp      string
		internal bool
		wantTag  string
	}{
		{"plain", "tool", "example.com/x/tool", false, "tool/v0.1.0"},
		{"element prefix", "internalapi", "example.com/x/internalapi", false, "internalapi/v0.1.0"},
		{"element suffix", "myinternal", "example.com/x/myinternal", false, "myinternal/v0.1.0"},
		{"element with dash", "internals-tools", "example.com/x/internals-tools", false, "internals-tools/v0.1.0"},
		{"internal element", "internal/tool", "example.com/x/internal/tool", true, "."},
		{"nested internal element", "pkg/internal/bench", "example.com/x/pkg/internal/bench", true, "."},
		{"trailing internal element", "pkg/internal", "example.com/x/pkg/internal", true, "."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := newRepo(t)
			writeModule(t, root, tt.rel, tt.imp)
			p, sess := loadPkg(t, root, tt.rel)
			if !testutils.NoError(t, p.LoadReleaseInfo(sess, root, "origin", false, BumpKindMinor, BumpStrategySingle)) {
				return
			}
			testutils.Equal(t, tt.internal, p.IsInternal, "IsInternal")
			testutils.Equal(t, !tt.internal, p.NeedsRelease, "NeedsRelease")
			testutils.Equal(t, !tt.internal, p.FirstRelease, "FirstRelease")
			testutils.Equal(t, tt.wantTag, p.NextReleaseTag, "NextReleaseTag")
			if tt.internal {
				testutils.Equal(t, ".", p.LastReleaseTag, "LastReleaseTag")
			} else {
				testutils.Equal(t, tt.rel+"/v0.0.0", p.LastReleaseTag, "LastReleaseTag")
			}
		})
	}
}

func TestLoadReleaseInfoVersionFile(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantTag string
	}{
		{"valid", "v0.5.0\n", "tool/v0.5.0"},
		{"invalid falls back", "not-a-version\n", "tool/v0.1.0"},
		{"empty falls back", "", "tool/v0.1.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := newRepo(t)
			dir := writeModule(t, root, "tool", "example.com/x/tool")
			if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, "VERSION"), []byte(tt.content), 0o644)) {
				return
			}
			p, sess := loadPkg(t, root, "tool")
			if !testutils.NoError(t, p.LoadReleaseInfo(sess, root, "origin", false, BumpKindMinor, BumpStrategySingle)) {
				return
			}
			testutils.Equal(t, tt.wantTag, p.NextReleaseTag, "NextReleaseTag")
			testutils.Assert(t, p.NeedsRelease && p.FirstRelease, "expected first release: %+v", p)
			testutils.Assert(t, p.Changelog != nil, "expected initial release changelog")
		})
	}
}

func TestLoadReleaseInfoWithTagsNoRemote(t *testing.T) {
	root := newRepo(t)
	dir := writeModule(t, root, "tool", "example.com/x/tool")
	gitRepo(t, root, "add", ".")
	gitRepo(t, root, "commit", "-q", "-m", "feat: initial")
	gitRepo(t, root, "tag", "tool/v0.1.0")

	t.Run("no changes since tag", func(t *testing.T) {
		p, sess := loadPkg(t, root, "tool")
		if !testutils.NoError(t, p.LoadReleaseInfo(sess, root, "origin", false, BumpKindMinor, BumpStrategySingle)) {
			return
		}
		testutils.Equal(t, "tool/v0.1.0", p.LastReleaseTag, "LastReleaseTag")
		testutils.Assert(t, !p.NeedsRelease && !p.FirstRelease && !p.PendingRelease, "unexpected release state: %+v", p)
	})

	t.Run("feat commit bumps minor", func(t *testing.T) {
		if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, "y.go"), []byte("package x\n"), 0o644)) {
			return
		}
		gitRepo(t, root, "add", ".")
		gitRepo(t, root, "commit", "-q", "-m", "feat: add y")
		p, sess := loadPkg(t, root, "tool")
		if !testutils.NoError(t, p.LoadReleaseInfo(sess, root, "origin", false, BumpKindMinor, BumpStrategySingle)) {
			return
		}
		testutils.Equal(t, "tool/v0.1.0", p.LastReleaseTag, "LastReleaseTag")
		testutils.Equal(t, "tool/v0.2.0", p.NextReleaseTag, "NextReleaseTag")
		testutils.Assert(t, p.NeedsRelease && !p.PendingRelease, "unexpected release state: %+v", p)
	})
}
