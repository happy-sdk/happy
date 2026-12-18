// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package project

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/devel/pkg/gomodule"
	"github.com/happy-sdk/happy/lib/changelog"
	tr "github.com/happy-sdk/happy/lib/taskrunner"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/session"
)

func changelogWith(entries, breaking []string) *changelog.Release {
	cl := changelog.NewRelease()
	for _, e := range entries {
		cl.Add("abc1234", "abc1234full", "author", e, changelog.EntryType{})
	}
	for _, b := range breaking {
		cl.AddBreakingChange("def5678", "def5678full", "author", b)
	}
	return cl
}

// resultString renders a tr.Result's unexported message for assertions -
// tr.Result exposes no getters, but its fields are readable via fmt/reflect
// (the standard, well-known way to inspect unexported struct fields for
// diagnostic printing without calling any of their methods).
func resultString(res any) string {
	return fmt.Sprintf("%+v", res)
}

func TestWriteChangelogsRootModule(t *testing.T) {
	rootDir := t.TempDir()
	distDir := filepath.Join(t.TempDir(), ".happy", "build")

	prj := &Project{dir: DirInfo{Path: rootDir}, dist: distDir}

	gomodules := []*gomodule.Package{
		{
			Import:         "github.com/happy-sdk/happy",
			Dir:            rootDir,
			TagPrefix:      "",
			NeedsRelease:   true,
			LastReleaseTag: "v1.1.0",
			NextReleaseTag: "v1.2.0",
			Changelog:      changelogWith([]string{"add: new feature"}, nil),
		},
		{
			Import:         "github.com/happy-sdk/happy/pkg/sub",
			Dir:            filepath.Join(rootDir, "pkg", "sub"),
			TagPrefix:      "pkg/sub/",
			NeedsRelease:   true,
			LastReleaseTag: "pkg/sub/v0.1.0",
			NextReleaseTag: "pkg/sub/v0.2.0",
			Changelog:      changelogWith([]string{"fix: sub bug"}, []string{"remove: old API"}),
		},
		{
			// not releasing - must be excluded from the changelog entirely.
			Import:         "github.com/happy-sdk/happy/pkg/skip",
			Dir:            filepath.Join(rootDir, "pkg", "skip"),
			TagPrefix:      "pkg/skip/",
			NeedsRelease:   false,
			NextReleaseTag: "pkg/skip/v0.1.0",
			Changelog:      changelogWith([]string{"unused"}, nil),
		},
	}

	res := prj.writeChangelogs(gomodules)
	testutils.Assert(t, strings.Contains(resultString(res), "changelog saved"), "expected a success result, got %s", resultString(res))

	clPath := filepath.Join(distDir, "v1.2.0", "CHANGELOG.md")
	data, err := os.ReadFile(clPath)
	testutils.NoError(t, err, "expected changelog written to %s", clPath)

	content := string(data)
	for _, want := range []string{
		"github.com/happy-sdk/happy@v1.2.0",
		"add: new feature",
		"pkg/sub/v0.2.0",
		"fix: sub bug",
		"remove: old API",
	} {
		testutils.Assert(t, strings.Contains(content, want), "expected changelog to contain %q, got:\n%s", want, content)
	}
	testutils.Assert(t, !strings.Contains(content, "unused"), "expected non-releasing package to be excluded, got:\n%s", content)

	// No per-package fallback files should exist alongside the unified one.
	_, err = os.Stat(filepath.Join(distDir, "pkg/sub/v0.2.0"))
	testutils.Assert(t, os.IsNotExist(err), "expected no per-package changelog dir when a root module exists")
}

func TestWriteChangelogsNoRootModule(t *testing.T) {
	rootDir := t.TempDir()
	distDir := filepath.Join(t.TempDir(), ".happy", "build")

	prj := &Project{dir: DirInfo{Path: rootDir}, dist: distDir}

	gomodules := []*gomodule.Package{
		{
			Import:         "github.com/happy-sdk/addons/daemon",
			Dir:            filepath.Join(rootDir, "daemon"),
			TagPrefix:      "daemon/",
			NeedsRelease:   true,
			NextReleaseTag: "daemon/v1.0.0",
			Changelog:      changelogWith([]string{"feat: daemon thing"}, []string{"break: daemon API"}),
		},
		{
			Import:         "github.com/happy-sdk/addons/agentic",
			Dir:            filepath.Join(rootDir, "agentic"),
			TagPrefix:      "agentic/",
			NeedsRelease:   false,
			NextReleaseTag: "agentic/v0.1.0",
			Changelog:      changelogWith([]string{"unused"}, nil),
		},
	}

	res := prj.writeChangelogs(gomodules)
	testutils.Assert(t, strings.Contains(resultString(res), "1 package changelog"), "expected one package changelog saved, got %s", resultString(res))

	daemonCl := filepath.Join(distDir, "daemon/v1.0.0", "CHANGELOG.md")
	data, err := os.ReadFile(daemonCl)
	testutils.NoError(t, err, "expected per-package changelog written to %s", daemonCl)

	content := string(data)
	for _, want := range []string{
		"github.com/happy-sdk/addons/daemon@daemon/v1.0.0",
		"feat: daemon thing",
		"break: daemon API",
	} {
		testutils.Assert(t, strings.Contains(content, want), "expected changelog to contain %q, got:\n%s", want, content)
	}

	_, err = os.Stat(filepath.Join(distDir, "agentic/v0.1.0"))
	testutils.Assert(t, os.IsNotExist(err), "expected non-releasing package to have no changelog written")
}

func TestWritePackageChangelogsNoneToWrite(t *testing.T) {
	prj := &Project{dist: filepath.Join(t.TempDir(), ".happy", "build")}

	res := prj.writePackageChangelogs([]*gomodule.Package{
		{Import: "github.com/happy-sdk/addons/idle", NeedsRelease: false},
		{Import: "github.com/happy-sdk/addons/nilcl", NeedsRelease: true, Changelog: nil},
	})

	testutils.Assert(t, strings.Contains(resultString(res), "no changelogs to write"), "expected a skip result, got %s", resultString(res))
}

func TestCommitRelease(t *testing.T) {
	git := func(t *testing.T, dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "tag.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
		out, err := cmd.CombinedOutput()
		if !testutils.NoError(t, err, "git %v: %s", args, out) {
			t.FailNow()
		}
		return strings.TrimSpace(string(out))
	}
	setup := func(t *testing.T) string {
		// the code under test runs git too: it must not see the machine's configuration either
		t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
		t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
		dir := t.TempDir()
		git(t, dir, "init", "-q")
		git(t, dir, "config", "user.name", "Test")
		git(t, dir, "config", "user.email", "test@example.com")
		git(t, dir, "config", "commit.gpgsign", "false")
		if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o600)) {
			t.FailNow()
		}
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-qm", "init")
		return dir
	}

	t.Run("dirty commits and reports success", func(t *testing.T) {
		dir := setup(t)
		if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b"), 0o600)) {
			return
		}

		res := resultString(commitRelease(dir, testGit(git, t)))
		testutils.Assert(t, strings.Contains(res, "changes committed") && !strings.Contains(res, "clean"),
			"expected committed success, got %s", res)
		testutils.Equal(t, "2", git(t, dir, "rev-list", "--count", "HEAD"), "commit count")
		testutils.Equal(t, "", git(t, dir, "status", "--porcelain"), "expected clean tree")
	})

	t.Run("does not stage dirty files outside wd", func(t *testing.T) {
		root := setup(t)
		wd := filepath.Join(root, "sub")
		if !testutils.NoError(t, os.Mkdir(wd, 0o700)) {
			return
		}
		if !testutils.NoError(t, os.WriteFile(filepath.Join(wd, "in.txt"), []byte("in"), 0o600)) {
			return
		}
		if !testutils.NoError(t, os.WriteFile(filepath.Join(root, "outside.txt"), []byte("out"), 0o600)) {
			return
		}

		res := resultString(commitRelease(wd, testGit(git, t)))
		if !testutils.Assert(t, strings.Contains(res, "changes committed"), "expected committed success, got %s", res) {
			return
		}
		testutils.Equal(t, "?? outside.txt", git(t, root, "status", "--porcelain"), "expected only outside.txt untracked")
		testutils.Equal(t, "sub/in.txt", git(t, root, "show", "--name-only", "--format=", "HEAD"), "expected commit to contain only sub/in.txt")
	})

	t.Run("clean skips", func(t *testing.T) {
		dir := setup(t)

		res := resultString(commitRelease(dir, testGit(git, t)))
		testutils.Assert(t, strings.Contains(res, "clean"), "expected skip clean, got %s", res)
		testutils.Equal(t, "1", git(t, dir, "rev-list", "--count", "HEAD"), "commit count")
	})
}

// testGit implements releaseGit with the real git binary.
func testGit(git func(*testing.T, string, ...string) string, t *testing.T) releaseGit {
	return releaseGit{
		dirty: func(wd, p string) (bool, error) { return git(t, wd, "status", "--porcelain", p) != "", nil },
		commit: func(wd string, args []string, msg string) error {
			git(t, wd, append([]string{"add"}, args...)...)
			git(t, wd, "commit", "-sqm", msg)
			return nil
		},
	}
}

func TestCommitReleaseStatusError(t *testing.T) {
	g := releaseGit{
		dirty:  func(wd, p string) (bool, error) { return false, fmt.Errorf("status failed") },
		commit: func(wd string, args []string, msg string) error { t.Fatal("must not commit"); return nil },
	}
	res := resultString(commitRelease(t.TempDir(), g))
	testutils.Assert(t, strings.Contains(res, "status failed") && !strings.Contains(res, "clean"),
		"status failure must surface as failure, got %s", res)
}

func TestAddCommitTaskGatesDependants(t *testing.T) {
	run := func(t *testing.T, g releaseGit) (ran bool, err error) {
		r := tr.New("test")
		commit := addCommitTask(r, tr.TaskID{}, t.TempDir(), g)
		r.AddD(commit, "tag", func(ex *tr.Executor) tr.Result {
			ran = true
			return tr.Success("tagged")
		})
		err = r.Run()
		return ran, err
	}

	t.Run("failing commit skips dependants", func(t *testing.T) {
		g := releaseGit{
			dirty:  func(wd, p string) (bool, error) { return true, nil },
			commit: func(wd string, args []string, msg string) error { return fmt.Errorf("commit failed") },
		}
		ran, err := run(t, g)
		testutils.Assert(t, err != nil, "expected the run to report a failure")
		testutils.Assert(t, !ran, "dependant ran after a failed commit")
	})

	t.Run("clean tree does not skip dependants", func(t *testing.T) {
		g := releaseGit{
			dirty:  func(wd, p string) (bool, error) { return false, nil },
			commit: func(wd string, args []string, msg string) error { t.Fatal("must not commit"); return nil },
		}
		ran, err := run(t, g)
		testutils.NoError(t, err)
		testutils.Assert(t, ran, "dependant skipped on a clean tree")
	})
}

func TestReleasableModulesSkipsIgnored(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		dir := filepath.Join(root, filepath.FromSlash(rel))
		if !testutils.NoError(t, os.MkdirAll(dir, 0o755)) {
			t.FailNow()
		}
		if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0o600)) {
			t.FailNow()
		}
	}
	write("", "module example.com/x\n\ngo 1.24\n")
	write("tool", "module example.com/x/tool\n\ngo 1.24\n\nrequire example.com/x/skipped v0.1.0\n")
	write("skipped", "module example.com/x/skipped\n\ngo 1.24\n")

	profile, err := configProfile(t, map[string]string{"ignore": "skipped"})
	if !testutils.NoError(t, err) {
		return
	}
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(cleanup)

	prj := &Project{cnf: profile, dir: DirInfo{Path: root}, dist: filepath.Join(t.TempDir(), "build")}
	mods, err := prj.releasableModules(sess)
	if !testutils.NoError(t, err) {
		return
	}
	var imports []string
	for _, m := range mods {
		imports = append(imports, m.Import)
	}
	testutils.Equal(t, 2, len(mods), "got %v", imports)
	testutils.Assert(t, !slices.Contains(imports, "example.com/x/skipped"), "ignored module must not be releasable: %v", imports)
	testutils.Assert(t, slices.Contains(imports, "example.com/x/tool"), "non-ignored module must stay: %v", imports)
	testutils.Assert(t, slices.Contains(imports, "example.com/x"), "root module must stay: %v", imports)

	// The module requiring the ignored one still resolves in the sort.
	_, err = gomodule.TopologicalReleaseQueue(mods)
	testutils.NoError(t, err)

	// And the changelog has no section for the ignored module.
	for _, m := range mods {
		m.NeedsRelease = true
		m.NextReleaseTag = m.TagPrefix + "v0.2.0"
		m.Changelog = changelogWith([]string{"fix: thing"}, nil)
	}
	res := prj.writeChangelogs(mods)
	testutils.Assert(t, strings.Contains(resultString(res), "changelog saved"), "got %s", resultString(res))
	data, err := os.ReadFile(filepath.Join(prj.dist, "v0.2.0", "CHANGELOG.md"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.Contains(string(data), "example.com/x/tool"), "tool missing:\n%s", data)
	testutils.Assert(t, !strings.Contains(string(data), "skipped"), "ignored module in changelog:\n%s", data)
}

// releaseRepo creates a git repository on branch "main" with one commit, an
// upstream bare remote named "origin", and returns the work tree and the
// remote's URL.
func releaseRepo(t *testing.T) (dir, remoteURL string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	base := t.TempDir()
	dir = filepath.Join(base, "work")
	remoteURL = filepath.Join(base, "remote.git")
	run := func(wd string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = wd
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	for _, d := range []string{dir, remoteURL} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run(remoteURL, "init", "-q", "--bare")
	run(dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n\ngo 1.24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(dir, "add", ".")
	run(dir, "commit", "-qm", "init")
	run(dir, "remote", "add", "origin", remoteURL)
	run(dir, "push", "-q", "-u", "origin", "main")
	return dir, remoteURL
}

// runReleaseAllowed runs the releaseAllowed tasks followed by a sentinel task
// and reports the run error and whether the sentinel (a dependant of the last
// check) ran.
func runReleaseAllowed(t *testing.T, prefs map[string]string, dir, dist string, allowDirty bool) (err error, ran bool) {
	t.Helper()
	profile, perr := configProfile(t, prefs)
	if !testutils.NoError(t, perr) {
		t.FailNow()
	}
	sess, _, cleanup, serr := session.CreateTestSession(nil)
	if !testutils.NoError(t, serr) {
		t.FailNow()
	}
	t.Cleanup(cleanup)

	prj := &Project{cnf: profile, dir: DirInfo{Path: dir}, dist: dist}
	r := tr.New("test")
	last := prj.releaseAllowed(sess, r, allowDirty)
	r.AddD(last, "sentinel", func(ex *tr.Executor) tr.Result {
		ran = true
		return tr.Success("reached")
	})
	return r.Run(), ran
}

func TestReleaseAllowed(t *testing.T) {
	dir, remoteURL := releaseRepo(t)
	prefs := func(kv ...string) map[string]string {
		m := map[string]string{"git.branch": "main", "git.remote.name": "origin", "git.remote.url": remoteURL}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	dist := filepath.Join(t.TempDir(), "dist")

	t.Run("clean repo passes and creates dist", func(t *testing.T) {
		err, ran := runReleaseAllowed(t, prefs(), dir, dist, false)
		testutils.NoError(t, err)
		testutils.Assert(t, ran, "all checks should pass")
		st, serr := os.Stat(dist)
		if !testutils.NoError(t, serr) {
			return
		}
		testutils.Assert(t, st.IsDir(), "dist must be created as a directory")
	})

	t.Run("wrong branch fails", func(t *testing.T) {
		err, ran := runReleaseAllowed(t, prefs("git.branch", "release"), dir, dist, false)
		testutils.Assert(t, err != nil, "expected failure")
		testutils.Assert(t, !ran, "later tasks must not run")
	})

	t.Run("wrong remote url fails", func(t *testing.T) {
		err, ran := runReleaseAllowed(t, prefs("git.remote.url", "https://example.com/other.git"), dir, dist, false)
		testutils.Assert(t, err != nil, "expected failure")
		testutils.Assert(t, !ran, "later tasks must not run")
	})

	t.Run("wrong remote name fails", func(t *testing.T) {
		err, ran := runReleaseAllowed(t, prefs("git.remote.name", "upstream"), dir, dist, false)
		testutils.Assert(t, err != nil, "expected failure")
		testutils.Assert(t, !ran, "later tasks must not run")
	})

	t.Run("dist that is a file fails", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "dist")
		if !testutils.NoError(t, os.WriteFile(file, []byte("x"), 0o600)) {
			return
		}
		err, ran := runReleaseAllowed(t, prefs(), dir, file, false)
		testutils.Assert(t, err != nil, "expected failure")
		testutils.Assert(t, !ran, "later tasks must not run")
	})

	t.Run("empty dist fails", func(t *testing.T) {
		err, ran := runReleaseAllowed(t, prefs(), dir, "", false)
		testutils.Assert(t, err != nil, "expected failure")
		testutils.Assert(t, !ran, "later tasks must not run")
	})

	t.Run("dirty repo", func(t *testing.T) {
		if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, "dirty.txt"), []byte("x"), 0o600)) {
			return
		}
		t.Cleanup(func() { _ = os.Remove(filepath.Join(dir, "dirty.txt")) })

		err, ran := runReleaseAllowed(t, prefs(), dir, dist, false)
		testutils.Assert(t, err != nil, "dirty repo must fail without allowDirty")
		testutils.Assert(t, !ran, "later tasks must not run")

		// With allowDirty the first task is a notice, not a failure.
		err, ran = runReleaseAllowed(t, prefs(), dir, dist, true)
		testutils.NoError(t, err)
		testutils.Assert(t, ran, "allowDirty must let the checks continue")
	})

	t.Run("not a git repository fails", func(t *testing.T) {
		err, ran := runReleaseAllowed(t, prefs(), t.TempDir(), dist, false)
		testutils.Assert(t, err != nil, "expected failure")
		testutils.Assert(t, !ran, "later tasks must not run")
	})
}

func TestReleaseRefusesWithoutTerminal(t *testing.T) {
	if interactiveTerminal() {
		t.Skip("running on a terminal")
	}
	profile, err := configProfile(t, map[string]string{"releaser.enabled": "true"})
	if !testutils.NoError(t, err) {
		return
	}
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(cleanup)
	dir, _ := releaseRepo(t)
	prj := &Project{cnf: profile, dir: DirInfo{Path: dir}, dist: filepath.Join(t.TempDir(), "dist")}

	err = prj.Release(sess, false, true)
	if !testutils.Assert(t, err != nil, "expected refusal") {
		return
	}
	testutils.Assert(t, errors.Is(err, Error), "got %v", err)
	testutils.Assert(t, strings.Contains(err.Error(), "interactive terminal"), "got %v", err)
	_, statErr := os.Stat(prj.dist)
	testutils.Assert(t, errors.Is(statErr, os.ErrNotExist), "refusal must happen before any task ran")
}

func TestReleaseDisabled(t *testing.T) {
	profile, err := configProfile(t, nil)
	if !testutils.NoError(t, err) {
		return
	}
	prj := &Project{cnf: profile}
	err = prj.Release(nil, false, true)
	testutils.Assert(t, err != nil && strings.Contains(err.Error(), "disabled"), "got %v", err)
}

func TestReleaseGomodulesConfigErrors(t *testing.T) {
	dir, _ := releaseRepo(t)
	for _, key := range []string{"releaser.bump.kind", "releaser.bump.strategy"} {
		t.Run(key, func(t *testing.T) {
			profile, err := configProfile(t, map[string]string{key: "bogus"})
			if !testutils.NoError(t, err) {
				return
			}
			sess, _, cleanup, err := session.CreateTestSession(nil)
			if !testutils.NoError(t, err) {
				return
			}
			t.Cleanup(cleanup)
			prj := &Project{cnf: profile, dir: DirInfo{Path: dir}}
			dep := tr.TaskID{}
			got, err := prj.releaseGomodules(sess, tr.New("test"), dep, true)
			testutils.Assert(t, err != nil, "invalid %s must be rejected", key)
			testutils.Assert(t, got == dep, "dependency must be returned unchanged on error")
		})
	}
}

func TestReleaseChangelogUsesReleasableModules(t *testing.T) {
	root := t.TempDir()
	for rel, mod := range map[string]string{"": "example.com/x", "skipped": "example.com/x/skipped"} {
		d := filepath.Join(root, rel)
		if !testutils.NoError(t, os.MkdirAll(d, 0o755)) {
			return
		}
		if !testutils.NoError(t, os.WriteFile(filepath.Join(d, "go.mod"), []byte("module "+mod+"\n\ngo 1.24\n"), 0o600)) {
			return
		}
	}
	profile, err := configProfile(t, map[string]string{"ignore": "skipped"})
	if !testutils.NoError(t, err) {
		return
	}
	sess, _, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(cleanup)

	prj := &Project{cnf: profile, dir: DirInfo{Path: root}, dist: filepath.Join(t.TempDir(), "dist")}
	// Release info is normally loaded by releaseGomodules; mark what the
	// changelog needs on the modules the project hands out.
	mods, err := prj.GoModules(sess)
	if !testutils.NoError(t, err) {
		return
	}
	for _, m := range mods {
		m.NeedsRelease = true
		m.NextReleaseTag = m.TagPrefix + "v0.2.0"
		m.Changelog = changelogWith([]string{"fix: thing"}, nil)
	}

	r := tr.New("test")
	id, err := prj.releaseChangelog(sess, r, tr.TaskID{})
	testutils.NoError(t, err)
	testutils.Assert(t, id != (tr.TaskID{}), "changelog task must be returned for chaining")
	testutils.NoError(t, r.Run())

	data, err := os.ReadFile(filepath.Join(prj.dist, "v0.2.0", "CHANGELOG.md"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.Contains(string(data), "example.com/x@v0.2.0"), "root missing:\n%s", data)
	testutils.Assert(t, !strings.Contains(string(data), "skipped"), "ignored module in changelog:\n%s", data)
}

func TestReleaseFinalize(t *testing.T) {
	prj := &Project{}
	r := tr.New("test")
	id := tr.TaskID{}
	prj.releaseFinalize(nil, r, id)
	testutils.NoError(t, r.Run())
}
