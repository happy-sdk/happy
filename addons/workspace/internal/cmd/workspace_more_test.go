package cmd

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/addon"
	"github.com/happy-sdk/happy/sdk/session"
)

func TestSplitList(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"empty", "", nil},
		{"only separators", " , ,, ", nil},
		{"single", "a", []string{"a"}},
		{"spaces trimmed", " a , b ,c", []string{"a", "b", "c"}},
		{"empty items dropped", "a,,b,", []string{"a", "b"}},
		{"order kept", "z,a,m", []string{"z", "a", "m"}},
		// Duplicates are passed through: rejecting them is the job of
		// wsfile.Config.Validate, which Create runs.
		{"duplicates kept", "a,b,a", []string{"a", "b", "a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := splitList(tt.in)
			testutils.Assert(t, slices.Equal(got, tt.want), "splitList(%q) = %q, want %q", tt.in, got, tt.want)
		})
	}
}

func argsOf(t *testing.T, positional ...string) action.Args {
	t.Helper()
	fs, err := varflag.NewFlagSet("/", 1)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.NoError(t, fs.Parse(positional)) {
		t.FailNow()
	}
	return action.NewArgs(fs)
}

func wdSession(t *testing.T, wd string) *session.Context {
	t.Helper()
	var opts []*options.OptionSpec
	if wd != "" {
		opts = append(opts, options.NewOption("app.fs.path.wd", wd))
	}
	sess, _, cleanup, err := session.CreateTestSession(nil, opts...)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)
	return sess
}

func TestInitRoot(t *testing.T) {
	cwd, err := os.Getwd()
	if !testutils.NoError(t, err) {
		return
	}
	argDir := t.TempDir()
	wdDir := t.TempDir()

	t.Run("argument wins over wd", func(t *testing.T) {
		got, err := initRoot(wdSession(t, wdDir), argsOf(t, argDir))
		testutils.NoError(t, err)
		testutils.Equal(t, argDir, got)
	})
	t.Run("relative argument is made absolute", func(t *testing.T) {
		got, err := initRoot(wdSession(t, wdDir), argsOf(t, "rel/dir"))
		testutils.NoError(t, err)
		testutils.Equal(t, filepath.Join(cwd, "rel/dir"), got)
	})
	t.Run("wd without argument", func(t *testing.T) {
		got, err := initRoot(wdSession(t, wdDir), argsOf(t))
		testutils.NoError(t, err)
		testutils.Equal(t, wdDir, got)
	})
	t.Run("cwd when no wd", func(t *testing.T) {
		sess := wdSession(t, "")
		got, err := initRoot(sess, argsOf(t))
		testutils.NoError(t, err)
		if wd := sess.Get("app.fs.path.wd").String(); wd != "" {
			t.Skipf("test session defines wd %q", wd)
		}
		testutils.Equal(t, cwd, got)
	})
}

// bareRemote creates a local bare repository with one commit and returns the
// clone URL template that resolves {repo} to it.
func bareRemote(t *testing.T, name string) (template string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	base := t.TempDir()
	src := filepath.Join(base, "src")
	bare := filepath.Join(base, name+".git")
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
			"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
		out, err := cmd.CombinedOutput()
		if !testutils.NoError(t, err, "git %v: %s", args, out) {
			t.FailNow()
		}
	}
	if !testutils.NoError(t, os.MkdirAll(src, 0o755)) {
		t.FailNow()
	}
	run(src, "init", "-q")
	if !testutils.NoError(t, os.WriteFile(filepath.Join(src, "README"), []byte("hi"), 0o644)) {
		t.FailNow()
	}
	run(src, "add", ".")
	run(src, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init")
	run(base, "clone", "-q", "--bare", src, bare)
	return filepath.Join(base, "{repo}.git")
}

func newWS(t *testing.T, template string) *wsfile.Workspace {
	t.Helper()
	cnf := wsfile.Default()
	cnf.Org.Remote = template
	ws, err := wsfile.Create(t.TempDir(), cnf)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return ws
}

func reloaded(t *testing.T, ws *wsfile.Workspace) *wsfile.Workspace {
	t.Helper()
	got, err := wsfile.Load(ws.Root)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return got
}

func TestCloneRepo(t *testing.T) {
	tmpl := bareRemote(t, "alpha")
	sess := wdSession(t, "")

	t.Run("declare saves marker", func(t *testing.T) {
		ws := newWS(t, tmpl)
		if !testutils.NoError(t, cloneRepo(sess, ws, wsfile.Repo{Name: "alpha"}, true)) {
			return
		}
		_, err := os.Stat(filepath.Join(ws.Dir("alpha"), "README"))
		testutils.NoError(t, err, "cloned content")
		_, ok := reloaded(t, ws).Config.Repo("alpha")
		testutils.Assert(t, ok, "alpha must be declared in the marker on disk")
	})

	t.Run("no declare leaves marker alone", func(t *testing.T) {
		ws := newWS(t, tmpl)
		before, err := os.ReadFile(ws.MarkerPath())
		if !testutils.NoError(t, err) {
			return
		}
		if !testutils.NoError(t, cloneRepo(sess, ws, wsfile.Repo{Name: "alpha"}, false)) {
			return
		}
		_, err = os.Stat(filepath.Join(ws.Dir("alpha"), "README"))
		testutils.NoError(t, err, "cloned content")
		after, err := os.ReadFile(ws.MarkerPath())
		testutils.NoError(t, err)
		testutils.Assert(t, bytes.Equal(before, after), "marker changed:\n%s", after)
	})

	t.Run("already declared is not duplicated", func(t *testing.T) {
		ws := newWS(t, tmpl)
		ws.Config.Repos = []wsfile.Repo{{Name: "alpha"}}
		if !testutils.NoError(t, ws.Save()) {
			return
		}
		if !testutils.NoError(t, cloneRepo(sess, ws, wsfile.Repo{Name: "alpha"}, true)) {
			return
		}
		testutils.Equal(t, 1, len(reloaded(t, ws).Config.Repos))
	})

	t.Run("already checked out is kept and not declared", func(t *testing.T) {
		ws := newWS(t, "/nonexistent/{repo}.git") // a clone attempt would fail
		dir := ws.Dir("alpha")
		if !testutils.NoError(t, os.MkdirAll(dir, 0o755)) {
			return
		}
		keep := filepath.Join(dir, "mine")
		if !testutils.NoError(t, os.WriteFile(keep, []byte("x"), 0o644)) {
			return
		}
		testutils.NoError(t, cloneRepo(sess, ws, wsfile.Repo{Name: "alpha"}, true))
		_, err := os.Stat(keep)
		testutils.NoError(t, err, "existing files must survive")
		testutils.Equal(t, 0, len(reloaded(t, ws).Config.Repos), "marker must not change")
	})

	t.Run("failed clone declares nothing", func(t *testing.T) {
		ws := newWS(t, filepath.Join(t.TempDir(), "{repo}.git"))
		testutils.Error(t, cloneRepo(sess, ws, wsfile.Repo{Name: "ghost"}, true))
		testutils.Equal(t, 0, len(reloaded(t, ws).Config.Repos))
	})

	t.Run("no remote", func(t *testing.T) {
		ws := newWS(t, "")
		testutils.Error(t, cloneRepo(sess, ws, wsfile.Repo{Name: "alpha"}, true))
	})
}

// runCLI runs the workspace command tree as a binary does, in a temp home,
// and returns what the command printed to stdout.
func runCLI(t *testing.T, args ...string) (stdout string, exit int) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	t.Setenv("XDG_CACHE_HOME", home+"/cache")
	t.Setenv("XDG_STATE_HOME", home+"/state")
	t.Setenv("XDG_DATA_HOME", home+"/data")
	t.Setenv(wsfile.EnvRoot, "")
	t.Setenv(wsfile.EnvRootLegacy, "")

	prev := os.Args
	os.Args = append([]string{"prog"}, args...)
	t.Cleanup(func() { os.Args = prev })

	m := happy.New(&happy.Settings{Name: "T", Slug: "devel-test"})
	m.WithAddons(addon.New("Workspace").
		WithConfig(addon.Config{Slug: "workspace"}).
		ProvideCommands(Workspace(Env{})))
	m.WithExitAction(func(_ *session.Context, code int) error {
		exit = code
		return nil
	})

	r, w, err := os.Pipe()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	old := os.Stdout
	os.Stdout = w
	func() {
		defer func() { os.Stdout = old }()
		m.Run()
	}()
	_ = w.Close()
	return <-done, exit
}

func TestWorkspaceInitYes(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	out, exit := runCLI(t, "workspace", "init", "--yes",
		"--org", "acme", "--remote", "git@example.com:acme/{repo}.git",
		"--repos", " one, two,, ", root)
	testutils.Equal(t, 0, exit, out)
	testutils.ContainsString(t, out, "Created workspace at "+root)
	testutils.ContainsString(t, out, "2 repository declaration(s) written")

	ws, err := wsfile.Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "acme", ws.Config.Org.Name)
	testutils.Equal(t, "git@example.com:acme/{repo}.git", ws.Config.Org.Remote)
	testutils.Equal(t, wsfile.DefaultRepos, ws.Config.Layout.Repos)
	var names []string
	for _, r := range ws.Config.Repos {
		names = append(names, r.Name)
	}
	testutils.Assert(t, slices.Equal(names, []string{"one", "two"}), "repos: %v", names)

	for _, d := range []string{ws.ReposDir(), ws.ScratchDir()} {
		fi, err := os.Stat(d)
		if testutils.NoError(t, err, d) {
			testutils.Assert(t, fi.IsDir(), "%s is not a directory", d)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if testutils.NoError(t, err, "default entrypoint") {
		testutils.Assert(t, len(data) > 0, "entrypoint is empty")
		testutils.ContainsString(t, string(data), "Generated once by `devel-test workspace init`")
		testutils.Assert(t, !strings.Contains(string(data), "happyctl"), "entrypoint names happyctl")
	}
}

func TestWorkspaceInitNoEntrypointNoScratch(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	out, exit := runCLI(t, "workspace", "init", "--yes", "--no-entrypoint", "--no-scratch", root)
	testutils.Equal(t, 0, exit, out)

	ws, err := wsfile.Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 0, len(ws.Config.Agents.Entrypoints))
	testutils.Assert(t, ws.Config.Agents.Entrypoints != nil, "entrypoints must be explicitly empty, not omitted")
	testutils.Equal(t, "", ws.Config.Layout.Scratch)
	_, err = os.Stat(filepath.Join(root, "AGENTS.md"))
	testutils.Assert(t, os.IsNotExist(err), "no entrypoint may be generated, err=%v", err)
	testutils.Assert(t, !strings.Contains(out, "AGENTS.md"), "output mentions an entrypoint: %s", out)
}

func TestWorkspaceInitRefusesExisting(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	_, exit := runCLI(t, "workspace", "init", "--yes", root)
	testutils.Equal(t, 0, exit)
	before, err := os.ReadFile(filepath.Join(root, wsfile.DefaultMarker))
	if !testutils.NoError(t, err) {
		return
	}
	_, exit = runCLI(t, "workspace", "init", "--yes", "--org", "other", root)
	testutils.Assert(t, exit != 0, "second init must fail")
	after, err := os.ReadFile(filepath.Join(root, wsfile.DefaultMarker))
	testutils.NoError(t, err)
	testutils.Assert(t, bytes.Equal(before, after), "marker was overwritten")
}

func TestWorkspaceInfo(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	_, exit := runCLI(t, "workspace", "init", "--yes", "--org", "acme", "--remote", "/nowhere/{repo}.git", "--repos", "one,two", root)
	testutils.Equal(t, 0, exit)
	// "one" is present but not a git checkout; "two" is declared but absent.
	if !testutils.NoError(t, os.MkdirAll(filepath.Join(root, wsfile.DefaultRepos, "one"), 0o755)) {
		return
	}
	if !testutils.NoError(t, os.MkdirAll(filepath.Join(root, wsfile.DefaultRepos, "stray"), 0o755)) {
		return
	}

	out, exit := runCLI(t, "workspace", "info", "--workspace", root)
	testutils.Equal(t, 0, exit, out)
	testutils.ContainsString(t, out, "workspace: "+root)
	testutils.ContainsString(t, out, "org:       acme")
	testutils.ContainsString(t, out, "repos:     "+wsfile.DefaultRepos+"/")
	testutils.ContainsString(t, out, "scratch:   "+wsfile.DefaultScratch+"/")
	for _, want := range []string{"one", "not a checkout", "stray", "two", "missing"} {
		testutils.ContainsString(t, out, want)
	}
	testutils.ContainsString(t, out, "1 declared repository(ies) not checked out")
}

func TestWorkspaceInfoNothingCheckedOut(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	_, exit := runCLI(t, "workspace", "init", "--yes", "--no-scratch", root)
	testutils.Equal(t, 0, exit)
	out, exit := runCLI(t, "workspace", "info", "--workspace", root)
	testutils.Equal(t, 0, exit, out)
	testutils.ContainsString(t, out, "scratch:   (none)")
	testutils.ContainsString(t, out, "Nothing checked out yet.")
}

func TestWorkspaceInfoNoWorkspace(t *testing.T) {
	_, exit := runCLI(t, "workspace", "info", "--workspace", t.TempDir())
	testutils.Assert(t, exit != 0, "info without a marker must fail")
}

func TestWorkspaceSyncAndClone(t *testing.T) {
	tmpl := bareRemote(t, "alpha")
	root := filepath.Join(t.TempDir(), "ws")
	_, exit := runCLI(t, "workspace", "init", "--yes", "--remote", tmpl, "--repos", "alpha", root)
	testutils.Equal(t, 0, exit)

	out, exit := runCLI(t, "workspace", "sync", "--workspace", root)
	testutils.Equal(t, 0, exit, out)
	_, err := os.Stat(filepath.Join(root, wsfile.DefaultRepos, "alpha", "README"))
	testutils.NoError(t, err, "sync must clone the declared repository")

	out, exit = runCLI(t, "workspace", "sync", "--workspace", root)
	testutils.Equal(t, 0, exit, out)
	testutils.ContainsString(t, out, "Nothing to clone")
}
