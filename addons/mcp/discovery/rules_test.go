// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package discovery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"go.yaml.in/yaml/v4"
)

// addRepo adds another git checkout to the workspace of repoFixture.
func addRepo(t *testing.T, ws *wsfile.Workspace, name string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(ws.ReposDir(), name)
	write(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	for rel, content := range files {
		write(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
	}
	return dir
}

func nsManifest(ns, tool string) string {
	return "version: \"1\"\nnamespace: " + ns + "\ntools:\n  - name: " + tool +
		"\n    description: d\n    exec:\n      command: [\"go\"]\n"
}

func loadByName(t *testing.T, ws *wsfile.Workspace) map[string]*Repo {
	t.Helper()
	repos, err := Load(ws)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	byName := map[string]*Repo{}
	for _, r := range repos {
		byName[r.Name] = r
	}
	return byName
}

func TestLoadRejectsBuiltinNamespace(t *testing.T) {
	ws, _ := repoFixture(t, "a", map[string]string{".happy/mcp.yaml": nsManifest("builtin", "build")})
	r := loadByName(t, ws)["a"]

	if !testutils.Equal(t, 1, len(r.Issues), "issues: %v", r.Issues) {
		return
	}
	testutils.ContainsString(t, r.Issues[0].Message, "reserved")
	testutils.Equal(t, "a", r.Issues[0].Repo)
	testutils.Assert(t, !r.Usable())
}

func TestLoadRejectsDuplicateNamespace(t *testing.T) {
	ws, _ := repoFixture(t, "alpha", map[string]string{".happy/mcp.yaml": nsManifest("shared", "one")})
	addRepo(t, ws, "beta", map[string]string{".happy/mcp.yaml": nsManifest("shared", "two")})
	byName := loadByName(t, ws)

	testutils.Equal(t, 0, len(byName["alpha"].Issues), "issues: %v", byName["alpha"].Issues)
	testutils.Assert(t, byName["alpha"].Usable())
	if !testutils.Equal(t, 1, len(byName["beta"].Issues), "issues: %v", byName["beta"].Issues) {
		return
	}
	testutils.ContainsString(t, byName["beta"].Issues[0].Message, "already used by repository alpha")
	testutils.Assert(t, !byName["beta"].Usable())
}

func TestResolveCollisionsRejectedRepoDoesNotClaimNamespace(t *testing.T) {
	// "a" is rejected for an unrelated reason, so "b" keeps the namespace.
	ws, _ := repoFixture(t, "a", map[string]string{
		".happy/mcp.yaml":          nsManifest("shared", "one"),
		".happy/skills/x/SKILL.md": "---\nname: x\n---\n",
	})
	addRepo(t, ws, "b", map[string]string{".happy/mcp.yaml": nsManifest("shared", "two")})
	byName := loadByName(t, ws)

	testutils.Assert(t, len(byName["a"].Issues) > 0, "a should be rejected")
	testutils.Equal(t, 0, len(byName["b"].Issues), "issues: %v", byName["b"].Issues)
	testutils.Assert(t, byName["b"].Usable())
}

func TestResolveCollisionsBaselineTools(t *testing.T) {
	for _, name := range BaselineTools {
		t.Run(name, func(t *testing.T) {
			ws, _ := repoFixture(t, "a", map[string]string{".happy/mcp.yaml": nsManifest(BaselineNamespace, name)})
			r := loadByName(t, ws)["a"]
			if !testutils.Equal(t, 1, len(r.Issues), "issues: %v", r.Issues) {
				return
			}
			testutils.ContainsString(t, r.Issues[0].Message, BaselineNamespace+"__"+name)
		})
	}

	t.Run("one issue per collision", func(t *testing.T) {
		m := "version: \"1\"\nnamespace: workspace\ntools:\n"
		for _, n := range []string{"repos", "doctor", "fine"} {
			m += "  - name: " + n + "\n    description: d\n    exec:\n      command: [\"go\"]\n"
		}
		ws, _ := repoFixture(t, "a", map[string]string{".happy/mcp.yaml": m})
		r := loadByName(t, ws)["a"]
		testutils.Equal(t, 2, len(r.Issues), "issues: %v", r.Issues)
	})

	t.Run("non-colliding tool", func(t *testing.T) {
		ws, _ := repoFixture(t, "a", map[string]string{".happy/mcp.yaml": nsManifest(BaselineNamespace, "build")})
		r := loadByName(t, ws)["a"]
		testutils.Equal(t, 0, len(r.Issues), "issues: %v", r.Issues)
		testutils.Assert(t, r.Usable())
	})

	t.Run("other namespace may reuse the name", func(t *testing.T) {
		ws, _ := repoFixture(t, "a", map[string]string{".happy/mcp.yaml": nsManifest("demo", "repos")})
		r := loadByName(t, ws)["a"]
		testutils.Equal(t, 0, len(r.Issues), "issues: %v", r.Issues)
	})
}

func TestConfineDanglingSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	symlinkOrSkip(t, filepath.Join(outside, "missing"), filepath.Join(root, "out"))
	symlinkOrSkip(t, filepath.Join(root, "missing"), filepath.Join(root, "in"))
	symlinkOrSkip(t, "missing-sibling", filepath.Join(root, "rel"))
	symlinkOrSkip(t, filepath.Join("..", filepath.Base(outside), "missing"), filepath.Join(root, "relout"))

	err := confine(root, "out")
	testutils.Error(t, err)
	if err != nil {
		testutils.ContainsString(t, err.Error(), "escapes the repository")
	}
	testutils.NoError(t, confine(root, "in"))
	testutils.NoError(t, confine(root, "rel"))
	// A relative link climbing out of root: its target lives next to root.
	// The parent of root is shared, so only assert when the layout is as built.
	if filepath.Dir(root) == filepath.Dir(outside) {
		testutils.Error(t, confine(root, "relout"))
	}
	testutils.NoError(t, confine(root, "does-not-exist"))
}

func TestLoadRepoDanglingDefaultSymlink(t *testing.T) {
	t.Run("outside is reported", func(t *testing.T) {
		_, dir := repoFixture(t, "r", nil)
		symlinkOrSkip(t, filepath.Join(t.TempDir(), "gone"), filepath.Join(dir, ".happy", "AGENTS.md"))
		r := LoadRepo(dir)
		if !testutils.Equal(t, 1, len(r.Issues), "issues: %v", r.Issues) {
			return
		}
		testutils.Equal(t, ".happy/AGENTS.md", r.Issues[0].Path)
		testutils.ContainsString(t, r.Issues[0].Message, "escapes the repository")
	})
	t.Run("inside is accepted", func(t *testing.T) {
		_, dir := repoFixture(t, "r", nil)
		symlinkOrSkip(t, filepath.Join(dir, "gone"), filepath.Join(dir, ".happy", "AGENTS.md"))
		r := LoadRepo(dir)
		testutils.Equal(t, 0, len(r.Issues), "issues: %v", r.Issues)
		testutils.Equal(t, "", r.Instructions)
	})
}

func TestManifestTimeout(t *testing.T) {
	load := func(t *testing.T, timeout string) (*Repo, []Issue) {
		t.Helper()
		m := "version: \"1\"\ntools:\n  - name: t\n    description: d\n    exec:\n      command: [\"go\"]\n      timeout: " + timeout + "\n"
		_, dir := repoFixture(t, "r", map[string]string{".happy/mcp.yaml": m})
		r := &Repo{Name: "r", Dir: dir}
		m2, issues := loadManifest(r, filepath.Join(dir, ".happy", "mcp.yaml"))
		if m2 != nil {
			r.Tools = m2.Tools
		}
		return r, issues
	}

	t.Run("empty", func(t *testing.T) {
		r, issues := load(t, `""`)
		testutils.Equal(t, 0, len(issues), "issues: %v", issues)
		if !testutils.Equal(t, 1, len(r.Tools)) {
			return
		}
		testutils.Equal(t, Duration(0), r.Tools[0].Exec.Timeout)
		testutils.Equal(t, 7*time.Second, r.Tools[0].Exec.Timeout.Duration(7*time.Second))
	})
	t.Run("minutes", func(t *testing.T) {
		r, issues := load(t, "5m")
		testutils.Equal(t, 0, len(issues), "issues: %v", issues)
		if !testutils.Equal(t, 1, len(r.Tools)) {
			return
		}
		testutils.Equal(t, 5*time.Minute, r.Tools[0].Exec.Timeout.Duration(time.Second))
	})
	t.Run("invalid", func(t *testing.T) {
		_, issues := load(t, "nope")
		if !testutils.Equal(t, 1, len(issues), "issues: %v", issues) {
			return
		}
		testutils.ContainsString(t, issues[0].Message, "invalid value")
		testutils.ContainsString(t, issues[0].Message, `"nope"`)
		testutils.Equal(t, ".happy/mcp.yaml", issues[0].Path)
	})
}

func TestDurationUnmarshalInvalidIsErrInvalidValue(t *testing.T) {
	node := func(src string) *yaml.Node {
		var n yaml.Node
		if !testutils.NoError(t, yaml.Unmarshal([]byte(src), &n)) {
			t.FailNow()
		}
		return n.Content[0]
	}
	var d Duration
	err := d.UnmarshalYAML(node("nope"))
	testutils.ErrorIs(t, err, ErrInvalidValue)

	testutils.NoError(t, d.UnmarshalYAML(node("5m")))
	testutils.Equal(t, Duration(5*time.Minute), d)
	testutils.NoError(t, d.UnmarshalYAML(node(`""`)))
	testutils.Equal(t, Duration(0), d)
}

func TestDurationFallbackOnlyForZero(t *testing.T) {
	testutils.Equal(t, 3*time.Second, Duration(0).Duration(3*time.Second))
	testutils.Equal(t, time.Second, Duration(time.Second).Duration(3*time.Second))
	testutils.Equal(t, time.Duration(0), Duration(0).Duration(0))
}

func TestLoadRepoInvalidSkills(t *testing.T) {
	for _, tt := range []struct{ name, content, want string }{
		{"invalid yaml", "---\nname: [oops\n---\nbody\n", "parsing frontmatter"},
		{"missing name", "---\ndescription: d.\n---\nbody\n", "no name"},
		{"missing description", "---\nname: x\n---\nbody\n", "no description"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, dir := repoFixture(t, "r", map[string]string{".happy/skills/x/SKILL.md": tt.content})
			r := LoadRepo(dir)
			testutils.Equal(t, 0, len(r.Skills))
			if !testutils.Equal(t, 1, len(r.Issues), "issues: %v", r.Issues) {
				return
			}
			testutils.Equal(t, ".happy/skills/x/SKILL.md", r.Issues[0].Path)
			testutils.ContainsString(t, r.Issues[0].Message, tt.want)
		})
	}
}

func TestParseSkillUnreadable(t *testing.T) {
	_, err := parseSkill(filepath.Join(t.TempDir(), "SKILL.md"))
	testutils.Error(t, err)
	testutils.Assert(t, os.IsNotExist(err) || strings.Contains(err.Error(), "no such file"), "err: %v", err)
}

func toolManifest(tool string) string {
	return "version: \"1\"\nnamespace: demo\ntools:\n" + tool
}

func TestLoadReportsUncompilableInputSchema(t *testing.T) {
	ws, _ := repoFixture(t, "a", map[string]string{".happy/mcp.yaml": toolManifest(`
  - name: find
    description: Find things.
    input:
      type: object
      properties:
        a: {type: string, pattern: "("}
    exec:
      command: ["echo", "{{ .a }}"]
`)})
	r := loadByName(t, ws)["a"]

	if !testutils.Equal(t, 1, len(r.Issues), "issues: %v", r.Issues) {
		return
	}
	testutils.ContainsString(t, r.Issues[0].Message, "find")
	testutils.ContainsString(t, r.Issues[0].Message, "input schema")
	testutils.Assert(t, !r.Usable())
}

func TestLoadReportsUndeclaredPlaceholder(t *testing.T) {
	for name, exec := range map[string]string{
		"command": `command: ["echo", "{{ .typo }}"]`,
		"cwd":     "command: [\"echo\"]\n      cwd: \"{{ .typo }}\"",
		"args":    "command: [\"echo\"]\n      args:\n        - if: \"{{ .typo }}\"\n          add: [\"-x\"]",
		"add":     "command: [\"echo\"]\n      args:\n        - if: \"{{ .a }}\"\n          add: [\"{{ .typo }}\"]",
	} {
		t.Run(name, func(t *testing.T) {
			ws, _ := repoFixture(t, "a", map[string]string{".happy/mcp.yaml": toolManifest(`
  - name: find
    description: Find things.
    input:
      type: object
      properties:
        a: {type: string}
    exec:
      ` + exec + "\n")})
			r := loadByName(t, ws)["a"]

			if !testutils.Equal(t, 1, len(r.Issues), "issues: %v", r.Issues) {
				return
			}
			testutils.ContainsString(t, r.Issues[0].Message, "typo")
			testutils.Assert(t, !r.Usable())
		})
	}
}

func TestLoadAcceptsDeclaredPlaceholders(t *testing.T) {
	ws, _ := repoFixture(t, "a", map[string]string{".happy/mcp.yaml": toolManifest(`
  - name: find
    description: Find things.
    input:
      type: object
      properties:
        a: {type: string, pattern: "^x"}
    exec:
      command: ["echo", "{{ .a }}"]
      args:
        - if: "{{ .a }}"
          add: ["{{ .a }}"]
`)})
	r := loadByName(t, ws)["a"]
	testutils.Equal(t, 0, len(r.Issues), "issues: %v", r.Issues)
}

func TestManifestUnknownKeys(t *testing.T) {
	load := func(t *testing.T, manifest string) (*Manifest, []Issue) {
		t.Helper()
		_, dir := repoFixture(t, "r", map[string]string{".happy/mcp.yaml": manifest})
		r := &Repo{Name: "r", Dir: dir}
		return loadManifest(r, filepath.Join(dir, ".happy", "mcp.yaml"))
	}
	base := "version: \"1\"\ntools:\n  - name: a\n    description: x\n    exec:\n      command: [echo]\n"

	for name, tc := range map[string]struct{ manifest, key string }{
		"top level": {base + "toolz: []\n", "toolz"},
		"tool":      {base + "    outptu: json\n", "outptu"},
		"exec":      {base + "      timout: 1s\n", "timout"},
		"args":      {base + "      args:\n        - {if: x, add: [y], ad: [z]}\n", "ad"},
	} {
		t.Run(name, func(t *testing.T) {
			m, issues := load(t, tc.manifest)
			testutils.Nil(t, m, "manifest with an unknown key must contribute nothing")
			if !testutils.Equal(t, 1, len(issues), "issues: %v", issues) {
				return
			}
			testutils.Assert(t, strings.Contains(issues[0].Message, tc.key), "issue %q does not name %q", issues[0].Message, tc.key)
			testutils.Equal(t, filepath.Join(".happy", "mcp.yaml"), issues[0].Path)
		})
	}

	t.Run("known keys only", func(t *testing.T) {
		m, issues := load(t, base+"      timeout: 1s\n    output: json\n")
		testutils.Equal(t, 0, len(issues), "issues: %v", issues)
		if !testutils.NotNil(t, m) {
			return
		}
		testutils.Equal(t, 1, len(m.Tools))
	})
}

func TestSkillFrontmatterIsLenient(t *testing.T) {
	p := filepath.Join(t.TempDir(), "SKILL.md")
	write(t, p, "---\nname: s\ndescription: d\nallowed-tools: Bash\n---\nbody\n")
	s, err := parseSkill(p)
	testutils.NoError(t, err)
	testutils.Equal(t, "s", s.Name)
}
