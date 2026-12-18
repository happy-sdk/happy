// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gomodule

import (
	"github.com/happy-sdk/happy/sdk/session"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestBuildExclusionsNestedModules(t *testing.T) {
	root := t.TempDir() // deliberately not a git repository
	for _, d := range []string{"mod/sub", "mod/plain/deep", "mod/other/inner", "sibling"} {
		if !testutils.NoError(t, os.MkdirAll(filepath.Join(root, d), 0o755)) {
			t.FailNow()
		}
	}
	for _, f := range []string{"mod/go.mod", "mod/sub/go.mod", "mod/other/inner/go.mod", "sibling/go.mod"} {
		if !testutils.NoError(t, os.WriteFile(filepath.Join(root, f), []byte("module x\n"), 0o644)) {
			t.FailNow()
		}
	}

	got, err := buildExclusions(root, "mod")
	if !testutils.NoError(t, err) {
		return
	}
	slices.Sort(got)
	want := []string{":!mod/other/inner/*", ":!mod/sub/*"}
	if !testutils.Assert(t, slices.Equal(got, want), "exclusions = %v, want %v", got, want) {
		return
	}
}

func TestExtractPathFromTag(t *testing.T) {
	tests := []struct{ tag, want string }{
		{"addons/devel/v1.2.3", "addons/devel"},
		{"addons/devel/v1.2.3-beta.1", "addons/devel"},
		{"v1.2.3", ""},
		{"nover", ""},
		{"a/b/c", "a/b/c"},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.tag, func(t *testing.T) {
			got := extractPathFromTag(tt.tag)
			testutils.Equal(t, tt.want, got, "extractPathFromTag(%q)", tt.tag)
		})
	}
}

func TestBuildExclusionsRootModule(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"pkg/a", "lib/b/deep", "tagged/x", "plain/deep"} {
		if !testutils.NoError(t, os.MkdirAll(filepath.Join(root, d), 0o755)) {
			t.FailNow()
		}
	}
	for _, f := range []string{"go.mod", "pkg/a/go.mod", "lib/b/go.mod"} {
		if !testutils.NoError(t, os.WriteFile(filepath.Join(root, f), []byte("module x\n"), 0o644)) {
			t.FailNow()
		}
	}
	gitRun(t, root, "init", "-q")
	gitRun(t, root, "config", "user.email", "t@example.com")
	gitRun(t, root, "config", "user.name", "t")
	gitRun(t, root, "commit", "-q", "--allow-empty", "-m", "init")
	gitRun(t, root, "tag", "tagged/x/v1.0.0")

	got, err := buildExclusions(root, ".")
	if !testutils.NoError(t, err) {
		return
	}
	slices.Sort(got)
	want := []string{":!lib/b/*", ":!pkg/a/*", ":!tagged/x/*"}
	testutils.Assert(t, slices.Equal(got, want), "exclusions = %v, want %v", got, want)
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	// The machine's git configuration must not matter: an owner who signs tags would otherwise
	// get an editor for every tag these tests create.
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestGetChangelogRootExcludesNestedModules(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		p := filepath.Join(root, name)
		if !testutils.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755)) ||
			!testutils.NoError(t, os.WriteFile(p, []byte(content), 0o644)) {
			t.FailNow()
		}
	}
	commit := func(msg string) {
		gitRun(t, root, "add", "-A")
		gitRun(t, root, "commit", "-q", "-m", msg)
	}
	gitRun(t, root, "init", "-q")
	gitRun(t, root, "config", "user.email", "t@example.com")
	gitRun(t, root, "config", "user.name", "t")
	write("go.mod", "module x\n")
	write("pkg/a/go.mod", "module x/pkg/a\n")
	write("main.go", "package x\n")
	commit("chore: init")
	gitRun(t, root, "tag", "v1.2.3")

	write("pkg/a/a.go", "package a\n")
	commit("feat!: nested breaking change")
	write("main.go", "package x\n\nvar V = 1\n")
	commit("fix: root fix")

	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(cleanup)

	p := newTestPackage(t, "1.25.0", "", "v1.2.3", false)
	if !testutils.NoError(t, p.getChangelog(sess, root, BumpKindMajor, BumpStrategySingle)) {
		return
	}
	testutils.Equal(t, "v1.2.4", p.NextReleaseTag, "next release tag")
	testutils.Assert(t, !p.Changelog.HasMajorUpdate(), "nested breaking commit leaked into root changelog")
	for _, e := range p.Changelog.Entries() {
		testutils.Assert(t, !strings.Contains(e.Subject, "nested"), "nested commit in root changelog: %s", e.Subject)
	}
}
