// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gomodule

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tr "github.com/happy-sdk/happy/lib/taskrunner"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/session"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// newApplyTagRepo creates a repository with a remote and two modules, a and b,
// whose go.mod files are not gofmt-formatted so that any rewrite shows up as
// a diff.
func newApplyTagRepo(t *testing.T) (root string) {
	t.Helper()
	tmp := t.TempDir()

	// Signing is done by a stub so the test needs no keyring.
	gpg := filepath.Join(tmp, "fakegpg.sh")
	script := "#!/bin/sh\ncat >/dev/null\necho '[GNUPG:] SIG_CREATED D 1 8 00 0 0 0 0' >&2\necho fakesig\n"
	if err := os.WriteFile(gpg, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")

	remote := filepath.Join(tmp, "remote.git")
	gitIn(t, tmp, "init", "-q", "--bare", remote)

	root = filepath.Join(tmp, "work")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, root, "init", "-q", "-b", "main")
	gitIn(t, root, "config", "gpg.program", gpg)
	gitIn(t, root, "config", "user.signingkey", "FAKE")
	for _, m := range []string{"a", "b", "c"} {
		dir := filepath.Join(root, m)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/"+m+"\ngo 1.25\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "init")
	gitIn(t, root, "remote", "add", "origin", remote)
	gitIn(t, root, "push", "-q", "-u", "origin", "main")
	return root
}

func TestPackage_ApplyTagTask(t *testing.T) {
	root := newApplyTagRepo(t)
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(cleanup)

	a, err := Load(sess, root, filepath.Join(root, "a"))
	if !testutils.NoError(t, err) {
		return
	}
	b, err := Load(sess, root, filepath.Join(root, "b"))
	if !testutils.NoError(t, err) {
		return
	}
	c, err := Load(sess, root, filepath.Join(root, "c"))
	if !testutils.NoError(t, err) {
		return
	}
	a.NeedsRelease = false
	// c has its release prepared already: nothing may be rewritten or committed.
	c.NeedsRelease = true
	c.PendingRelease = true
	c.NextReleaseTag = "c/v0.1.0"
	c.LastReleaseTag = "c/v0.0.0"
	b.NeedsRelease = true
	b.NextReleaseTag = "b/v0.1.0"
	b.LastReleaseTag = "b/v0.0.0"
	b.FirstRelease = true

	aBefore, err := os.ReadFile(a.ModFilePath)
	if !testutils.NoError(t, err) {
		return
	}
	bBefore, err := os.ReadFile(b.ModFilePath)
	if !testutils.NoError(t, err) {
		return
	}
	cBefore, err := os.ReadFile(c.ModFilePath)
	if !testutils.NoError(t, err) {
		return
	}
	headBefore := strings.TrimSpace(gitIn(t, root, "rev-parse", "HEAD"))

	pkgs := []*Package{a, b, c}
	runner := tr.New("apply tags")
	runner.Add("tag packages", func(ex *tr.Executor) tr.Result {
		var prev tr.TaskID
		for _, p := range pkgs {
			prev = p.ApplyTagTask(sess, ex, prev, root, pkgs)
		}
		return tr.Success("queued")
	})
	if !testutils.NoError(t, runner.Run()) {
		return
	}

	aAfter, err := os.ReadFile(a.ModFilePath)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, string(aBefore), string(aAfter), "go.mod of module that needs no release")

	cAfter, err := os.ReadFile(c.ModFilePath)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, string(cBefore), string(cAfter), "go.mod of module with pending release")

	bAfter, err := os.ReadFile(b.ModFilePath)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, string(bBefore) != string(bAfter), "go.mod of releasing module should be updated")

	log := strings.Split(strings.TrimSpace(gitIn(t, root, "log", "--format=%s", headBefore+"..HEAD")), "\n")
	testutils.Equal(t, 1, len(log), "commits made: %v", log)
	testutils.Equal(t, "chore(b): :label: prepare release v0.1.0", log[0], "commit message")
	testutils.Equal(t, "", strings.TrimSpace(gitIn(t, root, "diff", "--stat", headBefore, "HEAD", "--", "a", "c")), "commit touched module a")
	testutils.Equal(t, "b/v0.1.0", strings.TrimSpace(gitIn(t, root, "tag", "-l", "b/v0.1.0")), "tag")
	testutils.Equal(t, "", strings.TrimSpace(gitIn(t, root, "tag", "-l", "a/*")), "unexpected tag for module a")
}

func runTagTask(t *testing.T, root string, p *Package) {
	t.Helper()
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	runner := tr.New("tag")
	runner.Add("tag", func(ex *tr.Executor) tr.Result {
		var none tr.TaskID
		p.ApplyTagTask(sess, ex, none, root, []*Package{p})
		return tr.Success("queued")
	})
	testutils.NoError(t, runner.Run())
}

func TestPackage_ApplyTagTask_PushesOnlyNewTagToConfiguredRemote(t *testing.T) {
	root := newApplyTagRepo(t)
	// Rename the remote and drop the upstream: a bare `git push` would fail.
	gitIn(t, root, "remote", "rename", "origin", "upstream")
	gitIn(t, root, "branch", "--unset-upstream")
	gitIn(t, root, "tag", "unrelated/v9.9.9")
	remote := strings.TrimSpace(gitIn(t, root, "remote", "get-url", "upstream"))

	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(cleanup)
	b, err := Load(sess, root, filepath.Join(root, "b"))
	if !testutils.NoError(t, err) {
		return
	}
	b.NeedsRelease = true
	b.NextReleaseTag = "b/v0.1.0"
	b.LastReleaseTag = "b/v0.0.0"
	b.FirstRelease = true
	b.remoteName = "upstream"

	runTagTask(t, root, b)

	tags := strings.TrimSpace(gitIn(t, root, "ls-remote", "--tags", remote))
	testutils.Assert(t, strings.Contains(tags, "refs/tags/b/v0.1.0"), "new tag missing on remote: %q", tags)
	testutils.Assert(t, !strings.Contains(tags, "unrelated"), "unrelated tag pushed: %q", tags)
	head := strings.TrimSpace(gitIn(t, root, "rev-parse", "HEAD"))
	testutils.Assert(t, strings.Contains(gitIn(t, root, "ls-remote", remote, "refs/heads/main"), head), "commits not pushed")
}

func TestPackage_ApplyTagTask_FailureIncludesGitStderr(t *testing.T) {
	root := newApplyTagRepo(t)
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(cleanup)
	b, err := Load(sess, root, filepath.Join(root, "b"))
	if !testutils.NoError(t, err) {
		return
	}
	b.NeedsRelease = true
	b.NextReleaseTag = "b/v0.1.0"
	b.LastReleaseTag = "b/v0.0.0"
	b.FirstRelease = true
	b.remoteName = "nosuchremote"

	step, err := b.pushRelease(root)
	testutils.Equal(t, "push commits", step, "failed step")
	if !testutils.Assert(t, err != nil, "expected error") {
		return
	}
	testutils.Assert(t, strings.Contains(err.Error(), "nosuchremote"), "error must carry git stderr: %v", err)
}
