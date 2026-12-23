package projects

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/sdk/session"
)

const happyMod = "module example.com/%s\n\ngo 1.27\n\nrequire github.com/happy-sdk/happy v1.0.0\n"

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if !testutils.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755)) {
		t.FailNow()
	}
	if !testutils.NoError(t, os.WriteFile(path, []byte(content), 0o644)) {
		t.FailNow()
	}
}

func listSession(t *testing.T, wd string, search ...string) *session.Context {
	t.Helper()
	opts := []*options.OptionSpec{
		options.NewOption("app.fs.path.wd", wd),
		options.NewOption("app.fs.path.profile.cache", t.TempDir()),
		options.NewOption("workspace.projects.cache_list_disabled", "true"),
	}
	if len(search) > 0 {
		opts = append(opts, options.NewOption("workspace.projects.search_paths", search[0]))
	}
	sess, _, cleanup, err := session.CreateTestSession(nil, opts...)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)
	return sess
}

func collect(t *testing.T, api *API, sess *session.Context, sub, all bool) []string {
	t.Helper()
	seq, err := api.List(sess, sub, all, true)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	var got []string
	for p := range seq {
		got = append(got, p.Path)
	}
	return got
}

func TestListOverSearchPath(t *testing.T) {
	root := t.TempDir()
	empty := t.TempDir() // wd outside the search path and not a project
	writeFile(t, filepath.Join(root, "b", "go.mod"), fmt.Sprintf(happyMod, "b"))
	writeFile(t, filepath.Join(root, "a", "go.mod"), fmt.Sprintf(happyMod, "a"))
	writeFile(t, filepath.Join(root, "a", "inner", "go.mod"), fmt.Sprintf(happyMod, "inner"))
	writeFile(t, filepath.Join(root, "plain", "README"), "not a project")
	writeFile(t, filepath.Join(root, "cfg", project.DefaultFileName), "")

	api := newAPI()

	t.Run("top level projects", func(t *testing.T) {
		got := collect(t, api, listSession(t, empty, root), false, true)
		want := []string{filepath.Join(root, "a"), filepath.Join(root, "b"), filepath.Join(root, "cfg")}
		testutils.Assert(t, slices.Equal(got, want), "got %v, want %v", got, want)
	})

	t.Run("with subprojects", func(t *testing.T) {
		got := collect(t, api, listSession(t, empty, root), true, true)
		want := []string{
			filepath.Join(root, "a"), filepath.Join(root, "a", "inner"),
			filepath.Join(root, "b"), filepath.Join(root, "cfg"),
		}
		testutils.Assert(t, slices.Equal(got, want), "got %v, want %v", got, want)
	})

	t.Run("working directory project is included", func(t *testing.T) {
		wd := t.TempDir()
		writeFile(t, filepath.Join(wd, "go.mod"), fmt.Sprintf(happyMod, "wd"))
		got := collect(t, api, listSession(t, wd, root), false, true)
		testutils.Assert(t, slices.Contains(got, wd), "wd %s missing from %v", wd, got)
		testutils.Equal(t, 4, len(got))
	})

	t.Run("no duplicates when wd is inside the search path", func(t *testing.T) {
		wd := filepath.Join(root, "a")
		got := collect(t, api, listSession(t, wd, root), false, true)
		seen := map[string]int{}
		for _, p := range got {
			seen[p]++
		}
		for p, n := range seen {
			testutils.Assert(t, n == 1, "%s listed %d times: %v", p, n, got)
		}
	})
}

func TestListSkipsPlainGitReposUnlessAll(t *testing.T) {
	if _, err := os.Stat("/usr/bin/git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "plain", ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(root, "happy", "go.mod"), fmt.Sprintf(happyMod, "happy"))
	empty := t.TempDir()
	api := newAPI()

	got := collect(t, api, listSession(t, empty, root), false, false)
	testutils.Assert(t, slices.Equal(got, []string{filepath.Join(root, "happy")}), "got %v", got)

	got = collect(t, api, listSession(t, empty, root), false, true)
	testutils.Assert(t, slices.Contains(got, filepath.Join(root, "plain")), "all must include plain git repo: %v", got)
}

func TestCreateIterator(t *testing.T) {
	var got []int
	for v := range createIterator([]int{1, 2, 3}) {
		got = append(got, v)
	}
	testutils.Assert(t, slices.Equal(got, []int{1, 2, 3}), "got %v", got)

	got = nil
	for v := range createIterator([]int{1, 2, 3}) {
		got = append(got, v)
		if v == 2 {
			break
		}
	}
	testutils.Assert(t, slices.Equal(got, []int{1, 2}), "break must stop iteration, got %v", got)

	for range createIterator[int](nil) {
		testutils.Assert(t, false, "nil slice must yield nothing")
		t.FailNow()
	}
}

func TestListOverlappingSearchPaths(t *testing.T) {
	root := t.TempDir()
	empty := t.TempDir()
	writeFile(t, filepath.Join(root, "b", "go.mod"), fmt.Sprintf(happyMod, "b"))
	writeFile(t, filepath.Join(root, "a", "go.mod"), fmt.Sprintf(happyMod, "a"))

	sess := listSession(t, empty, root+" "+filepath.Join(root, "a"))
	got := collect(t, newAPI(), sess, false, true)
	want := []string{filepath.Join(root, "a"), filepath.Join(root, "b")}
	testutils.EqualAny(t, want, got)
}

func TestListSortsWorkingDirProject(t *testing.T) {
	// t.TempDir numbers directories in creation order, so creating wd first
	// makes it sort before root.
	wd := t.TempDir()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "b", "go.mod"), fmt.Sprintf(happyMod, "b"))
	writeFile(t, filepath.Join(root, "a", "go.mod"), fmt.Sprintf(happyMod, "a"))

	// wd is a project outside the search path, sorting before it.
	writeFile(t, filepath.Join(wd, "go.mod"), fmt.Sprintf(happyMod, "wd"))
	sess := listSession(t, wd, root)
	got := collect(t, newAPI(), sess, false, true)
	want := []string{wd, filepath.Join(root, "a"), filepath.Join(root, "b")}
	slices.Sort(want)
	testutils.EqualAny(t, want, got)
}

func TestListCachedSortsWorkingDirProject(t *testing.T) {
	wd := t.TempDir()
	root := t.TempDir()
	writeFile(t, filepath.Join(wd, "go.mod"), fmt.Sprintf(happyMod, "wd"))
	var cached []project.DirInfo
	for _, name := range []string{"a", "b"} {
		dir := filepath.Join(root, name)
		writeFile(t, filepath.Join(dir, "go.mod"), fmt.Sprintf(happyMod, name))
		info, found, err := testFinder.Detect(dir)
		if !testutils.NoError(t, err) || !testutils.Assert(t, found, "project %s not detected", name) {
			t.FailNow()
		}
		cached = append(cached, info)
	}

	sess, _, cleanup, err := session.CreateTestSession(nil,
		options.NewOption("app.fs.path.wd", wd),
		options.NewOption("app.fs.path.profile.cache", t.TempDir()),
		options.NewOption("workspace.projects.search_paths", root),
		options.NewOption("workspace.projects.cache_list_lifetime", "1h"),
	)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)
	api := newAPI()
	if !testutils.NoError(t, api.saveToCache(sess, cached, false, true)) {
		t.FailNow()
	}
	seq, err := api.List(sess, false, true, false)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	var got []string
	for p := range seq {
		got = append(got, p.Path)
	}
	testutils.EqualAny(t, []string{wd, filepath.Join(root, "a"), filepath.Join(root, "b")}, got)
}
