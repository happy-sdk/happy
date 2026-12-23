package projects

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/devel/goutils"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/sdk/session"
)

func mk(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, n := range names {
		if !testutils.NoError(t, os.MkdirAll(filepath.Join(root, n), 0o755)) {
			t.FailNow()
		}
	}
}

func TestResolveSearchPaths(t *testing.T) {
	tmp := t.TempDir()
	mk(t, tmp, "code", "code2", "code/sub", "a", "b", "code/ignored")
	if !testutils.NoError(t, os.WriteFile(filepath.Join(tmp, "file.txt"), nil, 0o644)) {
		t.FailNow()
	}
	j := func(n string) string { return filepath.Join(tmp, n) }

	tests := []struct {
		name   string
		search []string
		ignore []string
		wd     string
		want   []string
		wantWD bool
	}{
		{"sibling prefix", []string{j("code")}, nil, j("code2"), []string{j("code"), j("code2")}, true},
		{"wd equal", []string{j("code")}, nil, j("code"), []string{j("code")}, false},
		{"wd nested", []string{j("code")}, nil, j("code/sub"), []string{j("code")}, false},
		{"wd outside", []string{j("code")}, nil, j("a"), []string{j("a"), j("code")}, true},
		{"ignore", []string{j("code/*")}, []string{"ignored"}, j("a"), []string{j("a"), j("code/sub")}, true},
		{"brace", []string{j("{a,b}")}, nil, j("a"), []string{j("a"), j("b")}, false},
		{"non-dir match", []string{j("*.txt")}, nil, j("a"), []string{j("a")}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, wd := resolveSearchPaths(tt.search, tt.ignore, tt.wd)
			slices.Sort(got)
			testutils.Assert(t, wd == tt.wantWD && slices.Equal(got, tt.want),
				"got %v %v, want %v %v", got, wd, tt.want, tt.wantWD)
		})
	}
}

func TestGenerateFreshProjectListNoNotImplLog(t *testing.T) {
	wd := t.TempDir()
	sess, buf, cleanup, err := session.CreateTestSession(nil,
		options.NewOption("app.fs.path.wd", wd),
		options.NewOption("workspace.projects.search_paths", ""),
		options.NewOption("workspace.projects.search_path_ignore", ""),
	)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)

	// wd is not covered by the (empty) search paths, so searchWD is true.
	if _, searchWD := resolveSearchPaths(nil, nil, wd); !testutils.Assert(t, searchWD, "searchWD must be true") {
		return
	}
	api := newAPI()
	if _, err := api.generateFreshProjectList(sess, false, false); !testutils.NoError(t, err) {
		return
	}
	out := strings.ToLower(buf.String())
	testutils.Assert(t, !strings.Contains(out, "notimpl"), "no notimpl record expected, got: %s", out)
	testutils.Assert(t, !strings.Contains(out, "should add wd"), "TODO message leaked: %s", out)
}

func TestListProjectsSkipsUninspectableDir(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"a/go.mod": "module example.com/a\n\ngo 1.27\n\nrequire github.com/happy-sdk/happy v1.0.0\n",
		"b/go.mod": "garbage (((",
		"c/go.mod": "module example.com/c\n\ngo 1.27\n\nrequire github.com/happy-sdk/happy v1.0.0\n",
	}
	for name, content := range files {
		p := filepath.Join(root, name)
		if !testutils.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755)) {
			return
		}
		if !testutils.NoError(t, os.WriteFile(p, []byte(content), 0o644)) {
			return
		}
	}
	sess, buf, cleanup, err := session.CreateTestSession(nil)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(cleanup)

	api := newAPI()
	prjs := api.listProjects(sess, []string{root}, nil, false, true)

	var got []string
	for _, p := range prjs {
		got = append(got, filepath.Base(p.Path))
	}
	slices.Sort(got)
	testutils.Assert(t, slices.Equal(got, []string{"a", "c"}), "projects found: %v", got)
	testutils.Assert(t, strings.Contains(strings.ToLower(buf.String()), "warn"), "expected a warning, got: %s", buf.String())
}

// testFinder is the finder of the tests: the default file name and the rule
// that a Go module depending on happy is a project.
var testFinder = project.Finder{Detector: goutils.DependsOnHappy}

func newAPI() *API { return New(Config{Finder: testFinder}) }
