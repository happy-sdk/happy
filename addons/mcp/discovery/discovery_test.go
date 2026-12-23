// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package discovery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if !testutils.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755)) {
		t.FailNow()
	}
	if !testutils.NoError(t, os.WriteFile(path, []byte(content), 0o600)) {
		t.FailNow()
	}
}

// repoFixture builds a checkout inside a real workspace, so discovery is
// exercised through the same path the server uses.
func repoFixture(t *testing.T, name string, files map[string]string) (*wsfile.Workspace, string) {
	t.Helper()

	root := t.TempDir()
	write(t, filepath.Join(root, wsfile.DefaultMarker), "version: \"1\"\n")
	dir := filepath.Join(root, "src", name)
	write(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	for rel, content := range files {
		write(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
	}
	ws, err := wsfile.Load(root)
	testutils.NoError(t, err)
	return ws, dir
}

const validManifest = `
version: "1"
namespace: demo
description: A demo repository.
tools:
  - name: build
    description: Build everything.
    exec:
      command: ["go", "build", "./..."]
      timeout: 90s
`

const validSkill = `---
name: do-a-thing
description: Do a thing. Use when a thing needs doing.
---

# Do a thing

Step one.
`

func TestLoadRepoConventionalPaths(t *testing.T) {
	_, dir := repoFixture(t, "demo", map[string]string{
		".happy/mcp.yaml":                   validManifest,
		".happy/AGENTS.md":                  "# demo\n",
		".happy/skills/do-a-thing/SKILL.md": validSkill,
	})

	r := LoadRepo(dir)
	testutils.Equal(t, 0, len(r.Issues), "unexpected issues")
	testutils.Assert(t, r.Onboarded, "expected onboarded")
	testutils.Equal(t, "demo", r.Namespace)
	testutils.NotEqual(t, "", r.Instructions, "expected AGENTS.md to be found")
	testutils.Equal(t, 1, len(r.Tools))
	testutils.Equal(t, 1, len(r.Skills))
	testutils.Equal(t, "demo__build", r.QualifiedTool("build"))
	testutils.Equal(t, "demo/do-a-thing", r.QualifiedSkill("do-a-thing"))
}

// A repository following the conventions needs no .happy.yaml at all; one that
// does not can move the paths.
func TestLoadRepoHonoursProjectManifestPaths(t *testing.T) {
	_, dir := repoFixture(t, "demo", map[string]string{
		".happy.yaml":                     "version: \"1\"\nagent:\n  instructions: docs/AGENTS.md\n  skills: docs/skills\n  mcp: docs/mcp.yaml\n",
		"docs/AGENTS.md":                  "# demo\n",
		"docs/mcp.yaml":                   validManifest,
		"docs/skills/do-a-thing/SKILL.md": validSkill,
		".happy/mcp.yaml":                 "version: \"9\"\n", // must be ignored
	})

	r := LoadRepo(dir)
	testutils.Equal(t, 0, len(r.Issues), "the conventional path must not be read when overridden")
	testutils.Equal(t, 1, len(r.Tools))
	testutils.Equal(t, 1, len(r.Skills))
	testutils.HasSuffix(t, r.Instructions, filepath.Join("docs", "AGENTS.md"),
		"instructions = %q", r.Instructions)
}

// happyctl validates .happy.yaml strictly, but discovery only wants the agent
// section - a repository must not be punished here for configuration this
// package has no opinion about.
func TestLoadRepoIgnoresUnrelatedProjectConfig(t *testing.T) {
	_, dir := repoFixture(t, "demo", map[string]string{
		".happy.yaml":     "version: \"1\"\nreleaser:\n  enabled: true\nlinter:\n  golangci-lint:\n    disable: [staticcheck]\n",
		".happy/mcp.yaml": validManifest,
	})

	r := LoadRepo(dir)
	testutils.Equal(t, 0, len(r.Issues), "unrelated project config must not produce issues")
	testutils.Equal(t, 1, len(r.Tools))
}

func TestLoadRepoCanOptOut(t *testing.T) {
	_, dir := repoFixture(t, "demo", map[string]string{
		".happy.yaml":     "version: \"1\"\nagent:\n  enabled: false\n",
		".happy/mcp.yaml": validManifest,
	})

	r := LoadRepo(dir)
	testutils.Assert(t, !r.Enabled, "expected the repository to opt out")
	testutils.Equal(t, 0, len(r.Tools), "an opted-out repository must contribute nothing")
	testutils.Assert(t, !r.Usable(), "expected unusable")
}

func TestLoadRepoWithoutAgentContext(t *testing.T) {
	_, dir := repoFixture(t, "bare", nil)

	r := LoadRepo(dir)
	testutils.Assert(t, !r.Onboarded, "expected not onboarded")
	testutils.Equal(t, 0, len(r.Issues), "absence is not an error")
}

func TestManifestIssues(t *testing.T) {
	for _, tt := range []struct{ name, manifest, want string }{
		{"unsupported version", "version: \"2\"\n", "unsupported version"},
		{"malformed yaml", "version: \"1\"\ntools: [oops\n", "parsing manifest"},
		{
			"tool without description",
			"version: \"1\"\ntools:\n  - name: t\n    exec:\n      command: [\"go\"]\n",
			"no description",
		},
		{
			"duplicate tool",
			"version: \"1\"\ntools:\n  - name: t\n    description: d\n    exec:\n      command: [\"go\"]\n  - name: t\n    description: d\n    exec:\n      command: [\"go\"]\n",
			"duplicate tool",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, dir := repoFixture(t, "demo", map[string]string{".happy/mcp.yaml": tt.manifest})
			r := LoadRepo(dir)

			testutils.Assert(t, len(r.Issues) > 0, "expected an issue")
			var joined string
			for _, is := range r.Issues {
				joined += is.Message + "\n"
			}
			testutils.ContainsString(t, joined, tt.want,
				"issues %q do not mention %q", joined, tt.want)
		})
	}
}

// One broken manifest must not empty the rest of the workspace.
func TestLoadIsolatesBrokenRepositories(t *testing.T) {
	ws, _ := repoFixture(t, "good", map[string]string{".happy/mcp.yaml": validManifest})
	bad := filepath.Join(ws.ReposDir(), "bad")
	write(t, filepath.Join(bad, ".git", "HEAD"), "ref: refs/heads/main\n")
	write(t, filepath.Join(bad, ".happy", "mcp.yaml"), "version: \"9\"\n")

	repos, err := Load(ws)
	testutils.NoError(t, err)
	testutils.Equal(t, 2, len(repos))

	byName := map[string]*Repo{}
	for _, r := range repos {
		byName[r.Name] = r
	}
	testutils.Equal(t, 1, len(byName["good"].Tools), "a neighbour's broken manifest affected this repository")
	testutils.Equal(t, 0, len(byName["good"].Issues))
	testutils.Assert(t, len(byName["bad"].Issues) > 0, "expected the broken repository to carry issues")
}

// The workspace reports every directory under its repos directory; only git
// working trees are repositories.
func TestLoadSkipsNonCheckouts(t *testing.T) {
	ws, _ := repoFixture(t, "real", nil)
	if !testutils.NoError(t, os.MkdirAll(filepath.Join(ws.ReposDir(), "notes"), 0o755)) {
		return
	}

	repos, err := Load(ws)
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(repos))
	testutils.Equal(t, "real", repos[0].Name)
}

func TestSanitizeNamespace(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"happy", "happy"},
		{"happy-sdk.github.io", "happy-sdk-github-io"},
		{"Mixed.Case", "mixed-case"},
		{"...", "repo"},
	} {
		testutils.Equal(t, tt.want, SanitizeNamespace(tt.in), "input %q", tt.in)
	}
}

func TestToolInputSchemaAlwaysObject(t *testing.T) {
	testutils.Equal(t, "object", (Tool{}).InputSchema()["type"])
}

// A placeholder naming a declared-but-omitted input renders empty; one naming
// something the schema never declares is a manifest bug.
func TestToolDeclaredInputs(t *testing.T) {
	tool := Tool{Input: map[string]any{
		"properties": map[string]any{"module": map[string]any{"type": "string"}},
	}}
	declared := tool.DeclaredInputs()
	testutils.Assert(t, declared["module"], "declared input not reported")
	testutils.Assert(t, !declared["nope"], "undeclared input must not be reported")
}

func TestLoadRepoRejectsPathsOutsideCheckout(t *testing.T) {
	secretSkill := "---\nname: s\ndescription: secret skill.\n---\nbody\n"

	cases := map[string]struct {
		key  string
		yaml func(outside string) string
	}{
		"dotdot skills":       {"agent.skills", func(string) string { return "agent:\n  skills: ../secret\n" }},
		"dotdot instructions": {"agent.instructions", func(string) string { return "agent:\n  instructions: ../secret/AGENTS.md\n" }},
		"dotdot mcp":          {"agent.mcp", func(string) string { return "agent:\n  mcp: ../secret/mcp.yaml\n" }},
		"absolute skills":     {"agent.skills", func(o string) string { return "agent:\n  skills: " + o + "\n" }},
		"absolute instructions": {"agent.instructions", func(o string) string {
			return "agent:\n  instructions: " + filepath.Join(o, "AGENTS.md") + "\n"
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, dir := repoFixture(t, "r", nil)
			outside := filepath.Join(filepath.Dir(filepath.Dir(dir)), "secret")
			write(t, filepath.Join(outside, "s", "SKILL.md"), secretSkill)
			write(t, filepath.Join(outside, "AGENTS.md"), "secret\n")
			write(t, filepath.Join(outside, "mcp.yaml"), validManifest)
			write(t, filepath.Join(dir, ".happy.yaml"), tc.yaml(outside))

			r := LoadRepo(dir)
			testutils.Equal(t, 0, len(r.Skills))
			testutils.Equal(t, "", r.Instructions)
			testutils.Equal(t, 0, len(r.Tools))
			if !testutils.Equal(t, 1, len(r.Issues), "want 1 issue, got %v", r.Issues) {
				return
			}
			s := r.Issues[0].String()
			if !testutils.Equal(t, ".happy.yaml", r.Issues[0].Path, "issue path") ||
				!testutils.ContainsString(t, s, tc.key, "issue should name %s: %q", tc.key, s) {
				return
			}
			testutils.Assert(t, !r.Usable(), "repository with rejected path must not be usable")
		})
	}
}

func TestLoadRepoRejectsSymlinkEscape(t *testing.T) {
	_, dir := repoFixture(t, "r", nil)
	outside := filepath.Join(filepath.Dir(filepath.Dir(dir)), "secret")
	write(t, filepath.Join(outside, "s", "SKILL.md"), "---\nname: s\ndescription: x.\n---\nbody\n")
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Skip(err)
	}
	write(t, filepath.Join(dir, ".happy.yaml"), "agent:\n  skills: link\n")

	r := LoadRepo(dir)
	testutils.Equal(t, 0, len(r.Skills))
	if !testutils.Equal(t, 1, len(r.Issues), "issues: %v", r.Issues) {
		return
	}
	testutils.ContainsString(t, r.Issues[0].String(), "agent.skills", "issues: %v", r.Issues)
}

func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
}

// TestLoadRepoConfinesDefaultPaths covers symlinks under the default
// locations, which no .happy.yaml value ever passes through.
func TestLoadRepoConfinesDefaultPaths(t *testing.T) {
	skill := "---\nname: x\ndescription: d.\n---\nLEAK\n"
	tests := []struct {
		name  string
		setup func(t *testing.T, dir, outside string)
		path  string
	}{
		{"instructions", func(t *testing.T, dir, outside string) {
			write(t, filepath.Join(outside, "secret"), "LEAK")
			symlinkOrSkip(t, filepath.Join(outside, "secret"), filepath.Join(dir, ".happy", "AGENTS.md"))
		}, ".happy/AGENTS.md"},
		{"skill file", func(t *testing.T, dir, outside string) {
			write(t, filepath.Join(outside, "secret"), skill)
			symlinkOrSkip(t, filepath.Join(outside, "secret"), filepath.Join(dir, ".happy", "skills", "x", "SKILL.md"))
		}, ".happy/skills/x/SKILL.md"},
		{"skill dir", func(t *testing.T, dir, outside string) {
			write(t, filepath.Join(outside, "x", "SKILL.md"), skill)
			symlinkOrSkip(t, filepath.Join(outside, "x"), filepath.Join(dir, ".happy", "skills", "x"))
		}, ".happy/skills/x"},
		{"skills root", func(t *testing.T, dir, outside string) {
			write(t, filepath.Join(outside, "x", "SKILL.md"), skill)
			symlinkOrSkip(t, outside, filepath.Join(dir, ".happy", "skills"))
		}, ".happy/skills"},
		{"mcp manifest", func(t *testing.T, dir, outside string) {
			write(t, filepath.Join(outside, "mcp.yaml"), validManifest)
			symlinkOrSkip(t, filepath.Join(outside, "mcp.yaml"), filepath.Join(dir, ".happy", "mcp.yaml"))
		}, ".happy/mcp.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, dir := repoFixture(t, "r", nil)
			tt.setup(t, dir, t.TempDir())
			r := LoadRepo(dir)
			testutils.Equal(t, "", r.Instructions)
			testutils.Equal(t, 0, len(r.Skills))
			testutils.Equal(t, 0, len(r.Tools))
			if !testutils.Equal(t, 1, len(r.Issues), "issues: %v", r.Issues) {
				return
			}
			testutils.ContainsString(t, r.Issues[0].Path, tt.path)
			testutils.ContainsString(t, r.Issues[0].Message, "escapes the repository")
			testutils.Assert(t, !r.Usable())
		})
	}
}

func TestLoadRepoAllowsInRepoSymlinks(t *testing.T) {
	_, dir := repoFixture(t, "r", map[string]string{
		"docs/rules.md":                  "# rules\n",
		"docs/mcp.yaml":                  validManifest,
		"docs/real/SKILL.md":             "---\nname: linked\ndescription: d.\n---\nbody\n",
		".happy/skills/other/SKILL.md":   "---\nname: other\ndescription: d.\n---\nbody\n",
		".happy/skills/stub/placeholder": "",
	})
	symlinkOrSkip(t, filepath.Join(dir, "docs", "rules.md"), filepath.Join(dir, ".happy", "AGENTS.md"))
	symlinkOrSkip(t, filepath.Join(dir, "docs", "mcp.yaml"), filepath.Join(dir, ".happy", "mcp.yaml"))
	symlinkOrSkip(t, filepath.Join(dir, "docs", "real"), filepath.Join(dir, ".happy", "skills", "linked"))
	_ = os.RemoveAll(filepath.Join(dir, ".happy", "skills", "stub"))

	r := LoadRepo(dir)
	testutils.Equal(t, 0, len(r.Issues), "issues: %v", r.Issues)
	testutils.Assert(t, r.Instructions != "")
	testutils.Equal(t, 2, len(r.Skills))
	testutils.Equal(t, 1, len(r.Tools))
}

func TestSplitFrontmatterFences(t *testing.T) {
	tests := []struct {
		name, in, front, body string
		wantErr               bool
	}{
		{name: "lf", in: "---\nname: a\n---\nbody", front: "name: a\n", body: "body"},
		{name: "crlf", in: "---\r\nname: a\r\n---\r\nbody", front: "name: a\r\n", body: "body"},
		{name: "trailing spaces", in: "---  \nname: a\n---\t\nbody", front: "name: a\n", body: "body"},
		{name: "empty", in: "---\n---\nbody", front: "", body: "body"},
		{name: "closing at eof", in: "---\nname: a\n---", front: "name: a\n", body: ""},
		{name: "four dashes is not a fence", in: "---\nname: a\n----\nbody", wantErr: true},
		{name: "dash x is not a fence", in: "---\nname: a\n---x\nbody", wantErr: true},
		{name: "opening dash x", in: "---x\nname: a\n---\nbody", wantErr: true},
		{name: "opening four dashes", in: "----\nname: a\n---\nbody", wantErr: true},
		{name: "dashes inside block scalar", in: "---\nname: a\ndescription: |\n  x\n---- y\n---\nbody", front: "name: a\ndescription: |\n  x\n---- y\n", body: "body"},
		{name: "unterminated", in: "---\nname: a\n", wantErr: true},
		{name: "no fence", in: "name: a\n", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			front, body, err := splitFrontmatter([]byte(tt.in))
			if tt.wantErr {
				testutils.Error(t, err)
				return
			}
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, tt.front, string(front))
			testutils.Equal(t, tt.body, string(body))
		})
	}
}

func TestLoadRepoProjectFileSymlinkEscape(t *testing.T) {
	_, dir := repoFixture(t, "r", nil)
	outside := filepath.Join(filepath.Dir(filepath.Dir(dir)), "outside.yaml")
	write(t, outside, "agent:\n  enabled: false\n")
	symlinkOrSkip(t, outside, filepath.Join(dir, ".happy.yaml"))

	r := LoadRepo(dir)
	testutils.Assert(t, r.Enabled, "outside file must not be read")
	if !testutils.Equal(t, 1, len(r.Issues), "issues: %v", r.Issues) {
		return
	}
	testutils.ContainsString(t, r.Issues[0].String(), ".happy.yaml")
}

func TestLoadRepoProjectFileTooLarge(t *testing.T) {
	_, dir := repoFixture(t, "r", nil)
	big := "# " + strings.Repeat("x", MaxProjectFile) + "\n"
	write(t, filepath.Join(dir, ".happy.yaml"), big)

	r := LoadRepo(dir)
	if !testutils.Equal(t, 1, len(r.Issues), "issues: %v", r.Issues) {
		return
	}
	testutils.ContainsString(t, r.Issues[0].String(), "too large")
}

func TestLoadRepoProjectFileMissingIsNoIssue(t *testing.T) {
	_, dir := repoFixture(t, "r", nil)
	r := LoadRepo(dir)
	testutils.Equal(t, 0, len(r.Issues), "issues: %v", r.Issues)
}
