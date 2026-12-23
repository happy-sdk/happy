// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package wsfile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); !testutils.NoError(t, err) {
		t.FailNow()
	}
	if err := os.WriteFile(path, []byte(content), 0o600); !testutils.NoError(t, err) {
		t.FailNow()
	}
}

// marked builds a workspace root with the given marker contents.
func marked(t *testing.T, marker string) string {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, DefaultMarker), marker)
	return root
}

// A marker carrying only a version defaults layout.repos but not layout.scratch:
// the simplest possible workspace needs no configuration, and has no scratch
// directory. Default() and initialization supply DefaultScratch.
func TestLoadAppliesDefaults(t *testing.T) {
	root := marked(t, "version: \"1\"\n")

	ws, err := Load(root)
	testutils.NoError(t, err)
	testutils.Equal(t, DefaultRepos, ws.Config.Layout.Repos)
	testutils.Equal(t, filepath.Join(root, "src"), ws.ReposDir())
	testutils.Equal(t, "", ws.Config.Layout.Scratch, "scratch is not defaulted on load")
	testutils.Equal(t, "", ws.ScratchDir())
	testutils.Equal(t, DefaultScratch, Default().Layout.Scratch)
}

// An omitted scratch directory and an explicitly empty one are the same thing
// in YAML, and both mean the workspace has none.
func TestScratchCanBeDisabled(t *testing.T) {
	ws, err := Load(marked(t, "version: \"1\"\nlayout:\n  scratch: \"\"\n"))
	testutils.NoError(t, err)
	testutils.Equal(t, "", ws.ScratchDir(), "an empty scratch means the workspace has none")
}

func TestCustomLayout(t *testing.T) {
	root := marked(t, "version: \"1\"\nlayout:\n  repos: repositories\n  scratch: notes\n")

	ws, err := Load(root)
	testutils.NoError(t, err)
	testutils.Equal(t, filepath.Join(root, "repositories"), ws.ReposDir())
	testutils.Equal(t, filepath.Join(root, "notes"), ws.ScratchDir())
}

func TestLoadRejectsBadConfig(t *testing.T) {
	for _, tt := range []struct{ name, marker, want string }{
		{"unsupported version", "version: \"2\"\n", "unsupported version"},
		{"absolute repos", "version: \"1\"\nlayout:\n  repos: /tmp/x\n", "must be relative"},
		{"escaping repos", "version: \"1\"\nlayout:\n  repos: ../outside\n", "must stay inside"},
		{"repos is root", "version: \"1\"\nlayout:\n  repos: .\n", "must stay inside"},
		{
			"scratch collides with repos",
			"version: \"1\"\nlayout:\n  repos: src\n  scratch: src\n",
			"both",
		},
		{"scratch inside repos", "version: \"1\"\nlayout:\n  repos: src\n  scratch: src/tmp\n", "inside layout.repos"},
		{"repos inside scratch", "version: \"1\"\nlayout:\n  repos: work/src\n  scratch: work\n", "inside layout.scratch"},
		{"scratch inside repos unclean", "version: \"1\"\nlayout:\n  repos: ./src/\n  scratch: src/a/../tmp\n", "inside layout.repos"},
		{
			"org remote without placeholder",
			"version: \"1\"\norg:\n  remote: git@github.com:acme/happy.git\n",
			"must contain {repo}",
		},
		{
			"repo without name",
			"version: \"1\"\norg:\n  remote: git@x/{repo}.git\nrepos:\n  - dir: x\n",
			"has no name",
		},
		{
			"repo without any remote",
			"version: \"1\"\nrepos:\n  - name: happy\n",
			"no remote",
		},
		{
			"duplicate repo",
			"version: \"1\"\norg:\n  remote: git@x/{repo}.git\nrepos:\n  - name: a\n  - name: a\n",
			"duplicate repository",
		},
		{
			"colliding directories",
			"version: \"1\"\norg:\n  remote: git@x/{repo}.git\nrepos:\n  - name: a\n    dir: same\n  - name: b\n    dir: same\n",
			"both check out as",
		},
		{
			"nested repo directory",
			"version: \"1\"\norg:\n  remote: git@x/{repo}.git\nrepos:\n  - name: a\n    dir: nested/deep\n",
			"single path element",
		},
		{
			"traversing repo name",
			"version: \"1\"\norg:\n  remote: git@x/{repo}.git\nrepos:\n  - name: ../../etc/x\n    dir: x\n",
			"single path element",
		},
		{
			"option-like repo name",
			"version: \"1\"\norg:\n  remote: git@x/{repo}.git\nrepos:\n  - name: --upload-pack=x\n    dir: x\n",
			"must not start with",
		},
		{
			"option-like repo dir",
			"version: \"1\"\norg:\n  remote: git@x/{repo}.git\nrepos:\n  - name: a\n    dir: -x\n",
			"must not start with",
		},
		{
			"dotdot repo dir",
			"version: \"1\"\norg:\n  remote: git@x/{repo}.git\nrepos:\n  - name: a\n    dir: \"..\"\n",
			"must not contain",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(marked(t, tt.marker))
			testutils.Error(t, err)
			testutils.Assert(t, errors.Is(err, ErrConfig), "expected ErrConfig, got %v", err)
			testutils.Assert(t, strings.Contains(err.Error(), tt.want),
				"error %q does not mention %q", err.Error(), tt.want)
		})
	}
}

func TestFindAscends(t *testing.T) {
	root := marked(t, "version: \"1\"\n")
	deep := filepath.Join(root, "src", "repo", "pkg", "deep")
	if err := os.MkdirAll(deep, 0o755); !testutils.NoError(t, err) {
		t.FailNow()
	}

	ws, err := Find(deep)
	testutils.NoError(t, err)
	testutils.Equal(t, root, ws.Root)
}

func TestFindSkipsNonRegularMarker(t *testing.T) {
	root := marked(t, "version: \"1\"\n")
	inner := filepath.Join(root, "inner")
	if err := os.MkdirAll(filepath.Join(inner, DefaultMarker), 0o755); !testutils.NoError(t, err) {
		t.FailNow()
	}

	ws, err := Find(inner)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, root, ws.Root)
}

func TestFindReportsNotFound(t *testing.T) {
	_, err := Find(t.TempDir())
	testutils.Assert(t, errors.Is(err, ErrNotFound), "expected ErrNotFound, got %v", err)
}

func TestResolveOrder(t *testing.T) {
	explicit := marked(t, "version: \"1\"\n")
	fromEnv := marked(t, "version: \"1\"\n")

	t.Run("explicit wins over environment", func(t *testing.T) {
		t.Setenv(EnvRoot, fromEnv)
		ws, err := Resolve(explicit)
		testutils.NoError(t, err)
		testutils.Equal(t, explicit, ws.Root)
	})

	t.Run("environment used when no explicit root", func(t *testing.T) {
		t.Setenv(EnvRoot, fromEnv)
		ws, err := Resolve("")
		testutils.NoError(t, err)
		testutils.Equal(t, fromEnv, ws.Root)
	})
}

func TestCreate(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")

	ws, err := Create(root, Default())
	testutils.NoError(t, err)

	testutils.Assert(t, isDir(ws.ReposDir()), "repos directory not created")
	testutils.Assert(t, isDir(ws.ScratchDir()), "scratch directory not created")

	// The marker must round-trip: what Create writes, Load must accept.
	reloaded, err := Load(root)
	testutils.NoError(t, err)
	testutils.Equal(t, ws.Config.Layout.Repos, reloaded.Config.Layout.Repos)
	testutils.Equal(t, ws.Config.Layout.Scratch, reloaded.Config.Layout.Scratch)
}

func TestCreateSkipsScratchWhenDisabled(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	cnf := Default()
	cnf.Layout.Scratch = ""

	ws, err := Create(root, cnf)
	testutils.NoError(t, err)
	testutils.Equal(t, "", ws.ScratchDir())
	testutils.Assert(t, !isDir(filepath.Join(root, DefaultScratch)),
		"scratch directory must not be created when disabled")
}

// Overwriting a marker would silently discard whatever the workspace was
// configured to be.
func TestCreateRefusesToOverwrite(t *testing.T) {
	root := marked(t, "version: \"1\"\n")
	_, err := Create(root, Default())
	testutils.Assert(t, errors.Is(err, ErrExists), "expected ErrExists, got %v", err)
}

func TestCheckouts(t *testing.T) {
	root := marked(t, `
version: "1"
org:
  remote: git@github.com:acme/{repo}.git
repos:
  - name: declared
  - name: .github
    dir: org
  - name: absent
`)
	src := filepath.Join(root, "src")
	write(t, filepath.Join(src, "declared", ".git", "HEAD"), "ref: refs/heads/main\n")
	write(t, filepath.Join(src, "org", ".git", "HEAD"), "ref: refs/heads/main\n")
	write(t, filepath.Join(src, "undeclared", ".git", "HEAD"), "ref: refs/heads/main\n")
	if err := os.MkdirAll(filepath.Join(src, "notes"), 0o755); !testutils.NoError(t, err) {
		t.FailNow()
	}

	ws, err := Load(root)
	testutils.NoError(t, err)

	checkouts, err := ws.Checkouts()
	testutils.NoError(t, err)
	testutils.Equal(t, 4, len(checkouts), "every directory is reported, not only declared checkouts")

	byName := map[string]Checkout{}
	for _, c := range checkouts {
		byName[c.Name] = c
	}

	testutils.Assert(t, byName["declared"].Declared(), "declared checkout not matched to its entry")
	testutils.Assert(t, byName["declared"].IsGit, "expected a git checkout")

	// The dir override is what keeps a repository named ".github" from
	// becoming a hidden directory.
	testutils.Assert(t, byName["org"].Declared(), "dir override not matched")
	testutils.Equal(t, ".github", byName["org"].Repo.Name)

	testutils.Assert(t, !byName["undeclared"].Declared(), "undeclared checkout must not match an entry")
	testutils.Assert(t, byName["undeclared"].IsGit, "expected a git checkout")

	// Present but not a checkout is a distinct state from absent.
	testutils.Assert(t, !byName["notes"].IsGit, "a plain directory is not a checkout")
}

func TestCheckoutsWithoutReposDir(t *testing.T) {
	ws, err := Load(marked(t, "version: \"1\"\n"))
	testutils.NoError(t, err)

	checkouts, err := ws.Checkouts()
	testutils.NoError(t, err, "an absent repos directory is empty, not an error")
	testutils.Equal(t, 0, len(checkouts))
}

func TestMissing(t *testing.T) {
	root := marked(t, `
version: "1"
org:
  remote: git@github.com:acme/{repo}.git
repos:
  - name: here
  - name: gone
`)
	write(t, filepath.Join(root, "src", "here", ".git", "HEAD"), "ref: refs/heads/main\n")

	ws, err := Load(root)
	testutils.NoError(t, err)

	missing, err := ws.Missing()
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(missing))
	testutils.Equal(t, "gone", missing[0].Name)
}

func TestRemoteFor(t *testing.T) {
	root := marked(t, `
version: "1"
org:
  remote: git@github.com:acme/{repo}.git
repos:
  - name: normal
  - name: elsewhere
    remote: git@gitlab.com:other/thing.git
`)
	ws, err := Load(root)
	testutils.NoError(t, err)

	got, err := ws.Config.RemoteFor("normal")
	testutils.NoError(t, err)
	testutils.Equal(t, "git@github.com:acme/normal.git", got)

	// A per-repository remote is what lets one workspace span hosts.
	got, err = ws.Config.RemoteFor("elsewhere")
	testutils.NoError(t, err)
	testutils.Equal(t, "git@gitlab.com:other/thing.git", got)

	// Undeclared repositories still resolve through the org template, so a
	// workspace need not list everything it can clone.
	got, err = ws.Config.RemoteFor("undeclared")
	testutils.NoError(t, err)
	testutils.Equal(t, "git@github.com:acme/undeclared.git", got)
}

func TestRemoteForWithoutOrgTemplate(t *testing.T) {
	ws, err := Load(marked(t, "version: \"1\"\n"))
	testutils.NoError(t, err)

	_, err = ws.Config.RemoteFor("anything")
	testutils.Assert(t, errors.Is(err, ErrConfig), "expected ErrConfig, got %v", err)
}

func TestDirHonoursOverride(t *testing.T) {
	root := marked(t, `
version: "1"
org:
  remote: git@github.com:acme/{repo}.git
repos:
  - name: .github
    dir: org
`)
	ws, err := Load(root)
	testutils.NoError(t, err)

	testutils.Equal(t, filepath.Join(root, "src", "org"), ws.Dir(".github"))
	testutils.Equal(t, filepath.Join(root, "src", "other"), ws.Dir("other"))
}

func isDir(path string) bool {
	if path == "" {
		return false
	}
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

// Omitted entrypoints default; an explicitly empty list generates none. YAML
// distinguishes the two as nil versus empty, which is what makes "generate
// nothing" expressible at all.
func TestEntrypointDefaulting(t *testing.T) {
	t.Run("omitted uses the default", func(t *testing.T) {
		ws, err := Load(marked(t, "version: \"1\"\n"))
		testutils.NoError(t, err)
		testutils.Equal(t, 1, len(ws.Config.Agents.entrypoints()))
		testutils.Equal(t, "AGENTS.md", ws.Config.Agents.entrypoints()[0])
	})

	t.Run("explicitly empty generates none", func(t *testing.T) {
		ws, err := Load(marked(t, "version: \"1\"\nagents:\n  entrypoints: []\n"))
		testutils.NoError(t, err)
		testutils.Equal(t, 0, len(ws.Config.Agents.entrypoints()))

		results, err := ws.EnsureEntrypoints()
		testutils.NoError(t, err)
		testutils.Equal(t, 0, len(results))
		testutils.Assert(t, !isFile(filepath.Join(ws.Root, "AGENTS.md")),
			"nothing must be generated when entrypoints is empty")
	})

	// The list is configurable so a developer whose tool looks for another
	// filename can add one locally, without the format endorsing a vendor.
	t.Run("custom names", func(t *testing.T) {
		ws, err := Load(marked(t, "version: \"1\"\nagents:\n  entrypoints: [AGENTS.md, docs/AGENTS.md]\n"))
		testutils.NoError(t, err)

		results, err := ws.EnsureEntrypoints()
		testutils.NoError(t, err)
		testutils.Equal(t, 2, len(results))
		testutils.Assert(t, isFile(filepath.Join(ws.Root, "AGENTS.md")), "root entrypoint missing")
		testutils.Assert(t, isFile(filepath.Join(ws.Root, "docs", "AGENTS.md")),
			"nested entrypoint missing; parent directories must be created")
	})
}

// The workspace is not version controlled, so anything already at an
// entrypoint path belongs to whoever works here and cannot be recovered if
// clobbered.
func TestEnsureEntrypointsNeverOverwrites(t *testing.T) {
	root := marked(t, "version: \"1\"\n")
	write(t, filepath.Join(root, "AGENTS.md"), "my own notes\n")

	ws, err := Load(root)
	testutils.NoError(t, err)

	results, err := ws.EnsureEntrypoints()
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(results))
	testutils.Equal(t, EntrypointKept, results[0].Status)

	got, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	testutils.NoError(t, err)
	testutils.Equal(t, "my own notes\n", string(got))
}

func TestEnsureEntrypointsReportsWritten(t *testing.T) {
	ws, err := Load(marked(t, "version: \"1\"\n"))
	testutils.NoError(t, err)

	results, err := ws.EnsureEntrypoints()
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(results))
	testutils.Equal(t, EntrypointWritten, results[0].Status)
	testutils.Equal(t, "AGENTS.md", results[0].Path)
}

// The generated pointer must describe structure and where the real
// instructions are - never the organization's own conventions, which live in a
// repository and would go stale here.
func TestEntrypointContent(t *testing.T) {
	ws, err := Load(marked(t, `
version: "1"
layout:
  repos: repositories
  scratch: notes
agents:
  instructions: repositories/org/AGENTS.md
`))
	testutils.NoError(t, err)

	body := ws.EntrypointContent()
	for _, want := range []string{
		"repositories/",              // the configured layout, not a hardcoded src/
		"notes/",                     // the configured scratch name
		"repositories/org/AGENTS.md", // where the authority lives
		"happyctl workspace sync",    // how to recover when it is absent
		".happy/",                    // per-repository context
		DefaultMarker,                // what marks this directory
	} {
		testutils.Assert(t, strings.Contains(body, want),
			"generated entrypoint does not mention %q", want)
	}
}

func TestEntrypointContentBinaryName(t *testing.T) {
	ws, err := Load(marked(t, "version: \"1\"\nagents:\n  instructions: src/org/AGENTS.md\n"))
	testutils.NoError(t, err)
	ws.Binary = "examplectl"

	body := ws.EntrypointContent()
	testutils.Assert(t, strings.Contains(body, "examplectl workspace sync"), "sync command uses the binary name")
	testutils.Assert(t, strings.Contains(body, "`examplectl workspace init`"), "footer uses the binary name")
	testutils.Assert(t, !strings.Contains(body, "happyctl"), "no default name leaks")
}

// It has to be useful before the repository holding the instructions is
// cloned, which is the normal state right after init.
func TestEntrypointContentWithoutInstructions(t *testing.T) {
	ws, err := Load(marked(t, "version: \"1\"\n"))
	testutils.NoError(t, err)

	body := ws.EntrypointContent()
	testutils.Assert(t, strings.Contains(body, "agents.instructions"),
		"a workspace with no instructions must say how to declare one")
}

func TestHasInstructions(t *testing.T) {
	root := marked(t, "version: \"1\"\nagents:\n  instructions: src/org/AGENTS.md\n")
	ws, err := Load(root)
	testutils.NoError(t, err)

	testutils.Assert(t, !ws.HasInstructions(),
		"absent instructions are normal before the repository is cloned")

	write(t, filepath.Join(root, "src", "org", "AGENTS.md"), "# org\n")
	testutils.Assert(t, ws.HasInstructions(), "expected instructions to be found once present")
	testutils.Equal(t, filepath.Join(root, "src", "org", "AGENTS.md"), ws.InstructionsPath())
}

func TestAgentsPathsMustStayInsideRoot(t *testing.T) {
	for _, marker := range []string{
		"version: \"1\"\nagents:\n  instructions: ../outside/AGENTS.md\n",
		"version: \"1\"\nagents:\n  entrypoints: [../outside.md]\n",
		"version: \"1\"\nagents:\n  instructions: /etc/AGENTS.md\n",
	} {
		_, err := Load(marked(t, marker))
		testutils.Assert(t, errors.Is(err, ErrConfig), "expected ErrConfig for %q, got %v", marker, err)
	}
}

func isFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}

func TestEmptyEntrypointsSurviveRoundTrip(t *testing.T) {
	d := t.TempDir()
	w, err := Create(d, Config{Version: "1", Agents: Agents{Entrypoints: []string{}}})
	if !testutils.NoError(t, err) {
		return
	}
	loaded, err := Load(d)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, loaded.Config.Agents.Entrypoints != nil, "entrypoints must stay non-nil")
	testutils.Equal(t, 0, len(loaded.Config.Agents.Entrypoints))
	for _, ws := range []*Workspace{w, loaded} {
		res, err := ws.EnsureEntrypoints()
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, 0, len(res), "no entrypoints should be generated")
	}
	_, err = os.Stat(filepath.Join(d, "AGENTS.md"))
	testutils.Assert(t, os.IsNotExist(err), "AGENTS.md must not exist")
}

// A symlink at an entrypoint path, even a dangling one, is something that
// already exists: it is kept, and nothing is created at its target.
func TestEnsureEntrypointsDanglingSymlinkKept(t *testing.T) {
	root := marked(t, "version: \"1\"\n")
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim")
	if err := os.Symlink(victim, filepath.Join(root, "AGENTS.md")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}

	ws, err := Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	results, err := ws.EnsureEntrypoints()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 1, len(results))
	testutils.Equal(t, EntrypointKept, results[0].Status)
	_, err = os.Lstat(victim)
	testutils.Assert(t, os.IsNotExist(err), "file created through dangling symlink")
}

// A symlinked parent directory of a nested entrypoint would escape the
// workspace; it is refused and nothing is written through it.
func TestEnsureEntrypointsSymlinkedParentRefused(t *testing.T) {
	root := marked(t, "version: \"1\"\nagents:\n  entrypoints: [docs/AGENTS.md]\n")
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "docs")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}

	ws, err := Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	_, err = ws.EnsureEntrypoints()
	testutils.Error(t, err)
	_, err = os.Lstat(filepath.Join(outside, "AGENTS.md"))
	testutils.Assert(t, os.IsNotExist(err), "file created through symlinked parent")
}

func TestCheckoutsSymlinks(t *testing.T) {
	root := marked(t, `
version: "1"
org:
  remote: git@github.com:acme/{repo}.git
repos:
  - name: linked
  - name: filelink
  - name: dangling
`)
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(src, 0o755); !testutils.NoError(t, err) {
		t.FailNow()
	}
	other := t.TempDir()
	write(t, filepath.Join(other, "target", ".git", "HEAD"), "ref: refs/heads/main\n")
	write(t, filepath.Join(other, "file.txt"), "x")

	links := map[string]string{
		"linked":   filepath.Join(other, "target"),
		"filelink": filepath.Join(other, "file.txt"),
		"dangling": filepath.Join(other, "nope"),
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(src, name)); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}

	ws, err := Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	checkouts, err := ws.Checkouts()
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.Equal(t, 1, len(checkouts), "only the directory symlink is a checkout") {
		return
	}
	testutils.Equal(t, "linked", checkouts[0].Name)
	testutils.Assert(t, checkouts[0].IsGit, "expected git checkout through the link")

	missing, err := ws.Missing()
	if !testutils.NoError(t, err) {
		return
	}
	names := map[string]bool{}
	for _, r := range missing {
		names[r.Name] = true
	}
	testutils.Assert(t, !names["linked"], "linked checkout must not be reported missing")
	testutils.Assert(t, names["filelink"] && names["dangling"], "file and dangling links are still missing")
}

func TestLoadRejectsUnknownKeys(t *testing.T) {
	for key, marker := range map[string]string{
		"layuot":      "version: \"1\"\nlayuot:\n  repos: x\n",
		"instruction": "version: \"1\"\nagents:\n  instruction: a/AGENTS.md\n",
		"entrypoint":  "version: \"1\"\nagents:\n  entrypoint: [A.md]\n",
		"remtoe":      "version: \"1\"\nrepos:\n  - name: a\n    remtoe: x\n",
	} {
		_, err := Load(marked(t, marker))
		if !testutils.Assert(t, errors.Is(err, ErrConfig), "expected ErrConfig for %q, got %v", key, err) {
			continue
		}
		testutils.Assert(t, strings.Contains(err.Error(), key), "error should name %q, got %v", key, err)
	}
}

func TestResolvePrecedence(t *testing.T) {
	explicit := marked(t, "version: \"1\"\n")
	fromEnv := marked(t, "version: \"1\"\n")
	fromCwd := marked(t, "version: \"1\"\n")
	sub := filepath.Join(fromCwd, "src", "x")
	if err := os.MkdirAll(sub, 0o755); !testutils.NoError(t, err) {
		t.FailNow()
	}

	t.Run("environment wins over cwd", func(t *testing.T) {
		t.Chdir(sub)
		t.Setenv(EnvRoot, fromEnv)
		ws, err := Resolve("")
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, fromEnv, ws.Root)
	})

	t.Run("explicit wins over environment and cwd", func(t *testing.T) {
		t.Chdir(sub)
		t.Setenv(EnvRoot, fromEnv)
		ws, err := Resolve(explicit)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, explicit, ws.Root)
	})

	t.Run("cwd ascent used when nothing else is set", func(t *testing.T) {
		t.Chdir(sub)
		t.Setenv(EnvRoot, "")
		t.Setenv(EnvRootLegacy, "")
		ws, err := Resolve("")
		if !testutils.NoError(t, err) {
			return
		}
		evalWant, _ := filepath.EvalSymlinks(fromCwd)
		evalGot, _ := filepath.EvalSymlinks(ws.Root)
		testutils.Equal(t, evalWant, evalGot)
	})

	t.Run("whitespace-only environment is ignored", func(t *testing.T) {
		t.Chdir(sub)
		t.Setenv(EnvRoot, "   ")
		t.Setenv(EnvRootLegacy, "")
		_, err := Resolve("")
		testutils.NoError(t, err)
	})

	t.Run("bad environment value errors instead of falling through", func(t *testing.T) {
		t.Chdir(sub)
		t.Setenv(EnvRoot, t.TempDir()) // no marker
		_, err := Resolve("")
		testutils.Assert(t, errors.Is(err, ErrNotFound), "expected ErrNotFound, got %v", err)
	})

	t.Run("bad explicit root errors instead of falling through", func(t *testing.T) {
		t.Chdir(sub)
		t.Setenv(EnvRoot, fromEnv)
		_, err := Resolve(t.TempDir())
		testutils.Assert(t, errors.Is(err, ErrNotFound), "expected ErrNotFound, got %v", err)
	})
}

func TestResolveLegacyEnvironment(t *testing.T) {
	current := marked(t, "version: \"1\"\n")
	legacy := marked(t, "version: \"1\"\n")

	t.Run("the older name is used when the new one is not set", func(t *testing.T) {
		t.Setenv(EnvRoot, "")
		t.Setenv(EnvRootLegacy, legacy)
		ws, err := Resolve("")
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, legacy, ws.Root)
	})

	t.Run("a blank new name falls back to the older one", func(t *testing.T) {
		t.Setenv(EnvRoot, "  ")
		t.Setenv(EnvRootLegacy, legacy)
		ws, err := Resolve("")
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, legacy, ws.Root)
	})

	t.Run("the new name wins when both are set", func(t *testing.T) {
		t.Setenv(EnvRoot, current)
		t.Setenv(EnvRootLegacy, legacy)
		ws, err := Resolve("")
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, current, ws.Root)
	})

	t.Run("the names are what the documentation says", func(t *testing.T) {
		testutils.Equal(t, "HAPPY_SDK_WORKSPACE", EnvRoot)
		testutils.Equal(t, "HAPPY_WORKSPACE", EnvRootLegacy)
	})
}

func TestLoadErrors(t *testing.T) {
	t.Run("missing marker is ErrNotFound", func(t *testing.T) {
		_, err := Load(t.TempDir())
		testutils.Assert(t, errors.Is(err, ErrNotFound), "expected ErrNotFound, got %v", err)
	})

	t.Run("malformed marker is ErrConfig", func(t *testing.T) {
		_, err := Load(marked(t, "version: [unterminated\n  : :\n"))
		testutils.Assert(t, errors.Is(err, ErrConfig), "expected ErrConfig, got %v", err)
	})

	t.Run("unreadable marker is a workspace error, not NotFound or Config", func(t *testing.T) {
		root := t.TempDir()
		// A directory where the marker should be makes ReadFile fail
		// with something other than not-exist.
		if err := os.Mkdir(filepath.Join(root, DefaultMarker), 0o755); !testutils.NoError(t, err) {
			t.FailNow()
		}
		_, err := Load(root)
		testutils.Assert(t, errors.Is(err, Error), "expected workspace error, got %v", err)
		testutils.Assert(t, !errors.Is(err, ErrNotFound), "must not be ErrNotFound: %v", err)
		testutils.Assert(t, !errors.Is(err, ErrConfig), "must not be ErrConfig: %v", err)
	})
}

func TestCreateErrors(t *testing.T) {
	t.Run("invalid config", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "ws")
		cnf := Default()
		cnf.Version = "99"
		_, err := Create(root, cnf)
		testutils.Assert(t, errors.Is(err, ErrConfig), "expected ErrConfig, got %v", err)
		testutils.Assert(t, !isDir(root), "nothing may be created for an invalid config")
	})

	t.Run("repos directory cannot be created", func(t *testing.T) {
		root := t.TempDir()
		write(t, filepath.Join(root, DefaultRepos), "a file in the way")
		_, err := Create(root, Default())
		testutils.Error(t, err)
		_, statErr := os.Stat(filepath.Join(root, DefaultMarker))
		testutils.Assert(t, os.IsNotExist(statErr), "no marker may be written after a failure")
	})

	t.Run("scratch directory cannot be created", func(t *testing.T) {
		root := t.TempDir()
		write(t, filepath.Join(root, DefaultScratch), "a file in the way")
		_, err := Create(root, Default())
		testutils.Error(t, err)
		_, statErr := os.Stat(filepath.Join(root, DefaultMarker))
		testutils.Assert(t, os.IsNotExist(statErr), "no marker may be written after a failure")
	})

	t.Run("refuses to overwrite and leaves marker intact", func(t *testing.T) {
		const original = "version: \"1\"\n"
		root := marked(t, original)
		_, err := Create(root, Default())
		testutils.Assert(t, errors.Is(err, ErrExists), "expected ErrExists, got %v", err)
		got, rerr := os.ReadFile(filepath.Join(root, DefaultMarker))
		if !testutils.NoError(t, rerr) {
			return
		}
		testutils.Equal(t, original, string(got))
	})
}

func TestSaveWritesPrivateMarker(t *testing.T) {
	root := t.TempDir()
	ws := &Workspace{Root: root, Config: Default()}
	if !testutils.NoError(t, ws.Save()) {
		return
	}

	fi, err := os.Stat(ws.MarkerPath())
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, os.FileMode(0o600), fi.Mode().Perm())

	data, err := os.ReadFile(ws.MarkerPath())
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.Contains(string(data), "version:"), "marker lacks version: %q", data)

	reloaded, err := Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, ws.Config.Layout.Repos, reloaded.Config.Layout.Repos)
}

func TestSaveFailsWhenRootMissing(t *testing.T) {
	ws := &Workspace{Root: filepath.Join(t.TempDir(), "absent"), Config: Default()}
	testutils.Error(t, ws.Save())
}

func TestEntrypointStatusString(t *testing.T) {
	testutils.Equal(t, "written", EntrypointWritten.String())
	testutils.Equal(t, "kept", EntrypointKept.String())
}

func TestInstructionsPathEmpty(t *testing.T) {
	ws, err := Load(marked(t, "version: \"1\"\nagents:\n  instructions: \"\"\n"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "", ws.InstructionsPath())
	testutils.Assert(t, !ws.HasInstructions(), "no declared instructions means none present")
}

func TestHasInstructionsDirectoryIsFalse(t *testing.T) {
	root := marked(t, "version: \"1\"\nagents:\n  instructions: src/org/AGENTS.md\n")
	if err := os.MkdirAll(filepath.Join(root, "src", "org", "AGENTS.md"), 0o755); !testutils.NoError(t, err) {
		t.FailNow()
	}
	ws, err := Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, !ws.HasInstructions(), "a directory is not an instructions file")
}

func TestEnsureEntrypointsKeepsExistingBytes(t *testing.T) {
	root := marked(t, "version: \"1\"\nagents:\n  entrypoints: [AGENTS.md, CLAUDE.md]\n")
	original := "mine\x00\r\n\xff no trailing newline"
	write(t, filepath.Join(root, "AGENTS.md"), original)
	ws, err := Load(root)
	if !testutils.NoError(t, err) {
		return
	}

	results, err := ws.EnsureEntrypoints()
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.Equal(t, 2, len(results)) {
		return
	}
	testutils.Equal(t, EntrypointKept, results[0].Status)
	testutils.Equal(t, EntrypointWritten, results[1].Status)

	got, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, original, string(got))
}

// A directory at the entrypoint path counts as "already there": it is kept
// and not reported as an error.
func TestEnsureEntrypointsDirectoryKept(t *testing.T) {
	root := marked(t, "version: \"1\"\n")
	if err := os.Mkdir(filepath.Join(root, "AGENTS.md"), 0o755); !testutils.NoError(t, err) {
		t.FailNow()
	}
	ws, err := Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	results, err := ws.EnsureEntrypoints()
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.Equal(t, 1, len(results)) {
		return
	}
	testutils.Equal(t, EntrypointKept, results[0].Status)
	testutils.Assert(t, isDir(filepath.Join(root, "AGENTS.md")), "directory must be left in place")
}

func TestEnsureEntrypointsErrors(t *testing.T) {
	t.Run("invalid path", func(t *testing.T) {
		ws := &Workspace{Root: t.TempDir(), Config: Default()}
		ws.Config.Agents.Entrypoints = []string{"../escape.md"}
		_, err := ws.EnsureEntrypoints()
		testutils.Assert(t, errors.Is(err, ErrConfig), "expected ErrConfig, got %v", err)
	})

	t.Run("parent is a file", func(t *testing.T) {
		root := t.TempDir()
		write(t, filepath.Join(root, "docs"), "not a dir")
		ws := &Workspace{Root: root, Config: Default()}
		ws.Config.Agents.Entrypoints = []string{"docs/AGENTS.md"}
		_, err := ws.EnsureEntrypoints()
		testutils.Assert(t, errors.Is(err, Error), "expected workspace error, got %v", err)
		testutils.Assert(t, strings.Contains(err.Error(), "not a directory"), "got %v", err)
	})

	t.Run("creates missing parent directory", func(t *testing.T) {
		root := t.TempDir()
		ws := &Workspace{Root: root, Config: Default()}
		ws.Config.Agents.Entrypoints = []string{"docs/AGENTS.md"}
		results, err := ws.EnsureEntrypoints()
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, 1, len(results))
		testutils.Assert(t, isFile(filepath.Join(root, "docs", "AGENTS.md")), "entrypoint not written")
	})
}

func TestEnsureEntrypointsFilesystemErrors(t *testing.T) {
	long := strings.Repeat("a", 300) // exceeds NAME_MAX

	for _, tt := range []struct{ name, entry string }{
		{"empty path", ""},
		{"file name too long", long + ".md"},
		{"directory name too long", long + "/AGENTS.md"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ws := &Workspace{Root: t.TempDir(), Config: Default()}
			ws.Config.Agents.Entrypoints = []string{tt.entry}
			results, err := ws.EnsureEntrypoints()
			testutils.Error(t, err)
			testutils.Equal(t, 0, len(results))
		})
	}
}

func TestHQSection(t *testing.T) {
	const doc = `version: "1"
org:
  name: acme
  remote: git@example.test:{repo}.git
repos:
- name: api
- name: web
hq:
  owner:
    name: Ann Owner
    email: ann@example.test
  repos: [api, web]
  data: acme-hq
  limits:
    weekly: 0.6
    awaiting_review: 12
    session: 30m
    parallel: 3
  model: haiku
`
	t.Run("is read and written back", func(t *testing.T) {
		root := marked(t, doc)
		ws, err := Load(root)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, "Ann Owner", ws.Config.HQ.Owner.Name)
		testutils.EqualAny(t, []string{"api", "web"}, ws.Config.HQ.Repos)
		testutils.Equal(t, "acme-hq", ws.Config.HQ.DataDir())
		testutils.Equal(t, 12, ws.Config.HQ.Limits.AwaitingReview)
		testutils.Equal(t, "30m", ws.Config.HQ.Limits.Session)
		testutils.Equal(t, 3, ws.Config.HQ.Limits.Parallel)

		ws.Config.HQ.Limits.Weekly = 0.7
		if !testutils.NoError(t, ws.Save()) {
			return
		}
		again, err := Load(root)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.EqualAny(t, ws.Config.HQ, again.Config.HQ)
	})

	t.Run("is left out of the file when empty", func(t *testing.T) {
		root := marked(t, "version: \"1\"\n")
		ws, err := Load(root)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.NoError(t, ws.Save())
		data, err := os.ReadFile(ws.MarkerPath())
		testutils.NoError(t, err)
		testutils.Assert(t, !strings.Contains(string(data), "hq"), "an empty section was written: %s", data)
		testutils.Equal(t, DefaultHQData, ws.Config.HQ.DataDir())
	})

	t.Run("is strict like the rest of the file", func(t *testing.T) {
		_, err := Load(marked(t, "version: \"1\"\nhq:\n  owners: x\n"))
		testutils.Assert(t, errors.Is(err, ErrConfig), "an unknown key was accepted: %v", err)
	})

	t.Run("refuses what cannot work", func(t *testing.T) {
		for name, hq := range map[string]string{
			"weekly over one":   "limits: {weekly: 1.5}",
			"negative weekly":   "limits: {weekly: -0.1}",
			"nan weekly":        "limits: {weekly: .nan}",
			"inf weekly":        "limits: {weekly: .inf}",
			"minus inf weekly":  "limits: {weekly: -.inf}",
			"negative queue":    "limits: {awaiting_review: -1}",
			"negative parallel": "limits: {parallel: -1}",
			"short session":     "limits: {session: 5s}",
			"session not time":  "limits: {session: soon}",
			"repeated repo":     "repos: [a, a]",
			"data with a slash": "data: a/b",
			"data escapes":      "data: ../x",
		} {
			_, err := Load(marked(t, "version: \"1\"\nhq:\n  "+hq+"\n"))
			testutils.Assert(t, errors.Is(err, ErrConfig), "%s: %v", name, err)
		}
	})
}

func TestHQReposMustBeDeclared(t *testing.T) {
	const org = "version: \"1\"\norg:\n  remote: git@example.test:{repo}.git\n"
	t.Run("an undeclared name is refused", func(t *testing.T) {
		_, err := Load(marked(t, org+"repos:\n- name: api\nhq:\n  repos: [api, nope]\n"))
		testutils.Assert(t, errors.Is(err, ErrConfig), "undeclared name accepted: %v", err)
		testutils.Assert(t, err != nil && strings.Contains(err.Error(), "hq.repos[1]"), "error does not name the entry: %v", err)
	})
	t.Run("no repos at all", func(t *testing.T) {
		_, err := Load(marked(t, "version: \"1\"\nhq:\n  repos: [nope]\n"))
		testutils.Assert(t, errors.Is(err, ErrConfig), "undeclared name accepted: %v", err)
	})
	t.Run("a declared name is accepted", func(t *testing.T) {
		_, err := Load(marked(t, org+"repos:\n- name: api\nhq:\n  repos: [api]\n"))
		testutils.NoError(t, err)
	})
}

func TestValidRepoNameAndRemoteFor(t *testing.T) {
	for _, name := range []string{"", "/etc/x", "../../etc/x", "..", "a/b", `a\b`, "-x", "--upload-pack=x", "."} {
		testutils.Error(t, ValidRepoName("name", name), name)
		_, err := Config{Org: Org{Remote: "git@x/{repo}.git"}}.RemoteFor(name)
		testutils.Error(t, err, name)
	}
	for _, name := range []string{"happy", ".github", "a-b", "a.b"} {
		testutils.NoError(t, ValidRepoName("name", name))
	}
}

func TestLoadAcceptsSiblingPrefixLayout(t *testing.T) {
	for _, m := range []string{
		"version: \"1\"\nlayout:\n  repos: src\n  scratch: src2\n",
		"version: \"1\"\nlayout:\n  repos: src2\n  scratch: src\n",
	} {
		_, err := Load(marked(t, m))
		testutils.NoError(t, err)
	}
}

func tempLeftovers(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	var names []string
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			names = append(names, e.Name())
		}
	}
	return names
}

func TestSaveLeavesNoTempFiles(t *testing.T) {
	root := marked(t, "version: \"1\"\n")
	ws := &Workspace{Root: root, Config: Default()}
	if !testutils.NoError(t, ws.Save()) {
		return
	}
	testutils.Equal(t, 0, len(tempLeftovers(t, root)))
}

func TestSaveKeepsOldMarkerWhenWriteFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("read-only directories do not stop root")
	}
	const original = "version: \"1\"\n"
	root := marked(t, original)
	if err := os.Chmod(root, 0o500); !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o700) })

	ws := &Workspace{Root: root, Config: Default()}
	testutils.Error(t, ws.Save())

	got, err := os.ReadFile(filepath.Join(root, DefaultMarker))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, original, string(got))
	testutils.Equal(t, 0, len(tempLeftovers(t, root)))
}

func TestCreateLeavesNoTempFiles(t *testing.T) {
	root := t.TempDir()
	if _, err := Create(root, Default()); !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 0, len(tempLeftovers(t, root)))

	_, err := Create(root, Default())
	testutils.Assert(t, errors.Is(err, ErrExists), "expected ErrExists, got %v", err)
	testutils.Equal(t, 0, len(tempLeftovers(t, root)))
}

// A marker that appears after Create's early check must not be overwritten.
func TestExclusiveWriteRefusesExistingMarker(t *testing.T) {
	root := marked(t, "keep")
	ws := &Workspace{Root: root, Config: Default()}
	err := ws.save(true)
	testutils.Assert(t, errors.Is(err, ErrExists), "expected ErrExists, got %v", err)
	got, rerr := os.ReadFile(ws.MarkerPath())
	if !testutils.NoError(t, rerr) {
		return
	}
	testutils.Equal(t, "keep", string(got))
	testutils.Equal(t, 0, len(tempLeftovers(t, root)))
}

func TestLoadRejectsEntrypointsThatCannotBeFiles(t *testing.T) {
	for name, ep := range map[string]string{
		"root":             ".",
		"trailing slash":   "a/",
		"cleans to root":   "a/..",
		"dot slash":        "./",
		"nested directory": "a/b/",
	} {
		_, err := Load(marked(t, "version: \"1\"\nagents:\n  entrypoints: [\""+ep+"\"]\n"))
		testutils.Assert(t, errors.Is(err, ErrConfig), "%s: entrypoint %q accepted: %v", name, ep, err)
	}
}

func TestValidateEntrypointPlacement(t *testing.T) {
	tests := []struct {
		name    string
		repos   string
		entry   string
		wantErr bool
	}{
		{"inside repos", "src", "src/x/AGENTS.md", true},
		{"inside repos with dot prefix", "src", "./src/x/AGENTS.md", true},
		{"inside repos unclean", "src", "a/../src/AGENTS.md", true},
		{"inside nested repos", "code/repos", "code/repos/x/AGENTS.md", true},
		{"is the marker", "src", DefaultMarker, true},
		{"below the marker", "src", DefaultMarker + "/x", true},
		{"below the marker with dot prefix", "src", "./" + DefaultMarker + "/x", true},
		{"at the root", "src", "AGENTS.md", false},
		{"sibling of repos with shared prefix", "src", "src2/AGENTS.md", false},
		{"inside scratch", "src", "tmp/AGENTS.md", false},
		{"in a plain subdirectory", "src", "docs/AGENTS.md", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Default()
			c.Layout.Repos = tt.repos
			c.Agents.Entrypoints = []string{tt.entry}
			err := c.Validate()
			if tt.wantErr {
				testutils.Assert(t, errors.Is(err, ErrConfig), "expected ErrConfig for %q, got %v", tt.entry, err)
				return
			}
			testutils.NoError(t, err)
		})
	}
}

func TestValidateInstructionsInsideReposStaysValid(t *testing.T) {
	c := Default()
	c.Agents.Instructions = "src/org/AGENTS.md"
	testutils.NoError(t, c.Validate())
}

func TestSaveRejectsInvalidConfig(t *testing.T) {
	valid := Config{Version: "1", Repos: []Repo{{Name: "a", Remote: "git@x:a.git"}}}
	cases := map[string]Config{
		"bad version":    {Version: "9"},
		"layout escapes": {Version: "1", Layout: Layout{Repos: "../x"}},
		"duplicate repo": {Version: "1", Repos: []Repo{{Name: "a", Remote: "git@x:a.git"}, {Name: "a", Remote: "git@x:a.git"}}},
	}
	for name, bad := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			ws, err := Create(root, valid)
			if !testutils.NoError(t, err) {
				return
			}
			before, err := os.ReadFile(ws.MarkerPath())
			if !testutils.NoError(t, err) {
				return
			}
			ws.Config = bad
			err = ws.Save()
			testutils.Assert(t, errors.Is(err, ErrConfig), "want ErrConfig, got %v", err)
			after, err := os.ReadFile(ws.MarkerPath())
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, string(before), string(after), "marker changed")
			entries, err := os.ReadDir(root)
			if !testutils.NoError(t, err) {
				return
			}
			for _, e := range entries {
				testutils.Assert(t, !strings.Contains(e.Name(), ".tmp-"), "leftover %s", e.Name())
			}
		})
	}
}

func TestSaveRoundTrip(t *testing.T) {
	root := t.TempDir()
	ws, err := Create(root, Config{Version: "1"})
	if !testutils.NoError(t, err) {
		return
	}
	ws.Config.Repos = append(ws.Config.Repos, Repo{Name: "extra", Remote: "git@x:extra.git"})
	if !testutils.NoError(t, ws.Save()) {
		return
	}
	got, err := Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 1, len(got.Config.Repos))
	testutils.Equal(t, "extra", got.Config.Repos[0].Name)
}
