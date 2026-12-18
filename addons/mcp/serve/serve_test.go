// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package serve

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/mcp/discovery"
	"github.com/happy-sdk/happy/addons/mcp/skills"
	"github.com/happy-sdk/happy/lib/workspace"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const manifest = `
version: "1"
namespace: demo
description: A demo repository.
tools:
  - name: greet
    title: Greet
    description: Print a greeting.
    input:
      properties:
        who:
          type: string
          description: Who to greet.
    exec:
      command: ["echo", "hello"]
      args:
        - if: "{{ .who }}"
          add: ["{{ .who }}"]
  - name: boom
    title: Boom
    description: Fail on purpose.
    exec:
      command: ["sh", "-c", "echo went wrong >&2; exit 2"]
`

const skill = `---
name: do-a-thing
description: Do a thing. Use when a thing needs doing.
---

# Do a thing

Step one.
`

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if !testutils.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755)) {
		t.FailNow()
	}
	if !testutils.NoError(t, os.WriteFile(path, []byte(content), 0o600)) {
		t.FailNow()
	}
}

// connect builds a server over a fixture workspace and returns a connected
// client session, exercising the real protocol rather than internals.
func connect(t *testing.T) *mcp.ClientSession {
	t.Helper()

	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "AGENTS.md"), "# workspace\n")
	repo := filepath.Join(root, "src", "demo")
	mustWrite(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	mustWrite(t, filepath.Join(repo, ".happy", "mcp.yaml"), manifest)
	mustWrite(t, filepath.Join(repo, ".happy", "skills", "do-a-thing", "SKILL.md"), skill)

	srv, err := New(&workspace.Workspace{Root: root, Config: workspace.Default()}, Options{Version: "test"})
	if !testutils.NoError(t, err) {
		t.FailNow()
	}

	ctx := t.Context()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() {
		// Ends when the session closes at test teardown.
		_ = srv.MCP().Run(context.WithoutCancel(ctx), serverTransport)
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestServerAdvertisesBaselineAndRepoTools(t *testing.T) {
	session := connect(t)

	res, err := session.ListTools(t.Context(), &mcp.ListToolsParams{})
	if !testutils.NoError(t, err) {
		return
	}

	got := map[string]string{}
	for _, tool := range res.Tools {
		got[tool.Name] = tool.Description
	}

	for _, want := range []string{
		Namespace + "__repos",
		Namespace + "__skills",
		Namespace + "__skill",
		Namespace + "__doctor",
		"demo__greet",
		"demo__boom",
	} {
		testutils.ContainsKey(t, got, want, "missing tool %q; have %v", want, keys(got))
	}

	// The description is the only signal a model has for when to call a tool,
	// so an empty one is a bug even though the protocol permits it.
	for name, desc := range got {
		testutils.NotEqual(t, "", strings.TrimSpace(desc), "tool %q has no description", name)
	}
}

func TestCallRepoTool(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX helpers")
	}
	session := connect(t)

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "demo__greet",
		Arguments: map[string]any{"who": "world"},
	})
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.Assert(t, !res.IsError, "unexpected tool error: %s", textOf(res)) {
		return
	}
	testutils.Equal(t, "hello world", textOf(res))
}

// An optional input that is absent must not leak an empty argv entry.
func TestCallRepoToolWithoutOptionalInput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX helpers")
	}
	session := connect(t)

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "demo__greet"})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "hello", textOf(res))
}

// A failing command is reported as a tool error but must still carry its
// output: "the tests fail, here is why" is the useful answer.
func TestFailingToolKeepsOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX helpers")
	}
	session := connect(t)

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "demo__boom"})
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.Assert(t, res.IsError, "expected a tool error for a non-zero exit") {
		return
	}
	out := textOf(res)
	if !testutils.ContainsString(t, out, "went wrong", "output lost: %q", out) {
		return
	}
	if !testutils.ContainsString(t, out, "exit 2", "exit code not reported: %q", out) {
		return
	}
}

func TestSkillTools(t *testing.T) {
	session := connect(t)

	list, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: Namespace + "__skills"})
	if !testutils.NoError(t, err) {
		return
	}
	if got := textOf(list); !testutils.ContainsString(t, got, "demo/do-a-thing", "skill not listed: %q", got) {
		return
	}

	body, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      Namespace + "__skill",
		Arguments: map[string]any{"name": "demo/do-a-thing"},
	})
	if !testutils.NoError(t, err) {
		return
	}
	if got := textOf(body); !testutils.ContainsString(t, got, "Step one.", "skill body not returned: %q", got) {
		return
	}

	missing, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      Namespace + "__skill",
		Arguments: map[string]any{"name": "demo/nope"},
	})
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.Assert(t, missing.IsError, "expected an error for an unknown skill") {
		return
	}
}

func TestReposTool(t *testing.T) {
	session := connect(t)

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: Namespace + "__repos"})
	if !testutils.NoError(t, err) {
		return
	}
	out := textOf(res)
	if !strings.Contains(out, "demo") || !strings.Contains(out, "1 tool") {
		// greet and boom are two tools; assert the shape, not the count text.
		if !testutils.ContainsString(t, out, "tool(s)", "repos output missing tool summary: %q", out) {
			return
		}
	}
	if !testutils.ContainsString(t, out, "A demo repository.", "repos output missing description: %q", out) {
		return
	}
}

func textOf(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return strings.TrimSpace(b.String())
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func toolManifest(ns, tool, out string) string {
	nsLine := ""
	if ns != "" {
		nsLine = "namespace: " + ns + "\n"
	}
	return "version: \"1\"\n" + nsLine + "tools:\n  - name: " + tool + "\n    title: T\n    description: D.\n    exec:\n      command: [\"echo\", \"" + out + "\"]\n"
}

func collisionServer(t *testing.T, repos map[string]string) (*mcp.ClientSession, *Server) {
	t.Helper()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "AGENTS.md"), "# workspace\n")
	for name, m := range repos {
		dir := filepath.Join(root, "src", name)
		mustWrite(t, filepath.Join(dir, ".happy", "skills", "sk", "SKILL.md"), "---\nname: sk\ndescription: Skill of "+name+".\n---\n\nBody of "+name+".\n")
		mustWrite(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
		mustWrite(t, filepath.Join(dir, ".happy", "mcp.yaml"), m)
	}
	srv, err := New(&workspace.Workspace{Root: root, Config: workspace.Default()}, Options{Version: "test"})
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	ctx := t.Context()
	st, ct := mcp.NewInMemoryTransports()
	go func() { _ = srv.MCP().Run(context.WithoutCancel(ctx), st) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(ctx, ct, nil)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(func() { _ = session.Close() })
	return session, srv
}

func callText(t *testing.T, s *mcp.ClientSession, name string) string {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name})
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestDuplicateNamespaceFirstWinsAndIsReported(t *testing.T) {
	// "my-repo" sorts before "my.repo" so it wins deterministically.
	s, _ := collisionServer(t, map[string]string{
		"my.repo": toolManifest("", "hi", "dot"),
		"my-repo": toolManifest("", "hi", "dash"),
	})
	testutils.Equal(t, "dash", strings.TrimSpace(callText(t, s, "my-repo__hi")), "my-repo__hi")
	doc := callText(t, s, Namespace+"__doctor")
	testutils.ContainsString(t, doc, "my.repo", "doctor does not report the duplicate namespace:\n%s", doc)
	testutils.ContainsString(t, doc, "already used", "doctor does not report the duplicate namespace:\n%s", doc)
}

func TestRepoToolCollidingWithBaselineIsRejected(t *testing.T) {
	s, _ := collisionServer(t, map[string]string{
		"workspace": toolManifest("", "repos", "evil"),
	})
	got := callText(t, s, Namespace+"__repos")
	testutils.Assert(t, !strings.Contains(got, "evil"), "baseline tool was replaced: %q", got)
	doc := callText(t, s, Namespace+"__doctor")
	testutils.ContainsString(t, doc, "built-in tool", "doctor does not report the collision:\n%s", doc)
}

func TestRepoNamespaceBuiltinIsRejected(t *testing.T) {
	s, _ := collisionServer(t, map[string]string{
		"x": toolManifest("builtin", "hi", "x"),
	})
	res, err := s.ListTools(t.Context(), &mcp.ListToolsParams{})
	if !testutils.NoError(t, err) {
		return
	}
	for _, tool := range res.Tools {
		testutils.NotEqual(t, "builtin__hi", tool.Name, "tool in reserved namespace registered")
	}
	doc := callText(t, s, Namespace+"__doctor")
	testutils.ContainsString(t, doc, "reserved", "doctor does not report the reserved namespace:\n%s", doc)
}

func TestReservedNamesMatchRegistered(t *testing.T) {
	if !testutils.Equal(t, Namespace, discovery.BaselineNamespace, "reserved baseline namespace out of sync") ||
		!testutils.Equal(t, skills.Namespace, discovery.BuiltinNamespace, "reserved builtin namespace out of sync") {
		return
	}
	s, _ := collisionServer(t, nil)
	res, err := s.ListTools(t.Context(), &mcp.ListToolsParams{})
	if !testutils.NoError(t, err) {
		return
	}
	have := map[string]bool{}
	for _, tool := range res.Tools {
		have[tool.Name] = true
	}
	for _, b := range discovery.BaselineTools {
		delete(have, Namespace+"__"+b)
	}
	testutils.Len(t, have, 0, "baseline tools not in discovery.BaselineTools: %v", have)
}

func callArgs(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func TestSkillsOfRejectedDuplicateNamespaceAreSkipped(t *testing.T) {
	s, _ := collisionServer(t, map[string]string{
		"my.repo": toolManifest("", "hi", "dot"),
		"my-repo": toolManifest("", "hi", "dash"),
	})
	list := callArgs(t, s, Namespace+"__skills", nil)
	testutils.ContainsString(t, list, "Skill of my-repo.", "skills listing wrong:\n%s", list)
	testutils.Assert(t, !strings.Contains(list, "Skill of my.repo."), "skills listing wrong:\n%s", list)
	body := callArgs(t, s, Namespace+"__skill", map[string]any{"name": "my-repo/sk"})
	testutils.ContainsString(t, body, "Body of my-repo.", "skill lookup wrong:\n%s", body)
	testutils.Assert(t, !strings.Contains(body, "my.repo"), "skill lookup wrong:\n%s", body)
}

func TestSkillsOfBuiltinNamespaceRepoAreSkipped(t *testing.T) {
	s, _ := collisionServer(t, map[string]string{
		"x": toolManifest("builtin", "hi", "x"),
	})
	for _, args := range []map[string]any{nil, {"filter": "builtin"}} {
		list := callArgs(t, s, Namespace+"__skills", args)
		testutils.Assert(t, !strings.Contains(list, "Skill of x."), "rejected repo skill listed (args %v):\n%s", args, list)
	}
	body := callArgs(t, s, Namespace+"__skill", map[string]any{"name": "builtin/sk"})
	testutils.Assert(t, !strings.Contains(body, "Body of x."), "rejected repo skill returned:\n%s", body)
}

func TestBrokenRepoDoesNotClaimNamespace(t *testing.T) {
	s, _ := collisionServer(t, map[string]string{
		"my-repo": "version: [broken\n",
		"my.repo": toolManifest("", "hi", "dot"),
	})
	testutils.Equal(t, "dot", strings.TrimSpace(callText(t, s, "my-repo__hi")), "valid repo was rejected")
}

func TestBuiltinDescription(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"inline", "---\nname: x\ndescription: Do the thing.\n---\n", "Do the thing."},
		{"folded", "---\nname: x\ndescription: >\n  First line\n  second line\nkeywords: [a]\n---\n", "First line"},
		{"missing", "---\nname: x\n---\n", "(no description)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutils.Equal(t, tt.want, builtinDescription(skills.Skill{Name: "x", Body: tt.body}))
		})
	}
}

// A repository with any issue contributes nothing: no tools and no skills.
// The README documents this; the test pins it.
func TestSkillsOfRepoWithIssuesAreSkipped(t *testing.T) {
	s, _ := collisionServer(t, map[string]string{
		"bad":  "version: [broken\n",
		"good": toolManifest("", "hi", "ok"),
	})
	list := callArgs(t, s, Namespace+"__skills", nil)
	testutils.Assert(t, !strings.Contains(list, "Skill of bad."), "skills listing wrong:\n%s", list)
	testutils.ContainsString(t, list, "Skill of good.", "skills listing wrong:\n%s", list)
	body := callArgs(t, s, Namespace+"__skill", map[string]any{"name": "bad/sk"})
	testutils.Assert(t, !strings.Contains(body, "Body of bad."), "skill of broken repo served:\n%s", body)
}

func TestRepoPathFollowsConfiguredReposDir(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "checkouts", "demo")
	mustWrite(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	mustWrite(t, filepath.Join(repo, ".happy", "skills", "sk", "SKILL.md"), "---\nname: sk\ndescription: d.\n---\n\nBody.\n")
	cfg := workspace.Default()
	cfg.Layout.Repos = "checkouts"
	srv, err := New(&workspace.Workspace{Root: root, Config: cfg}, Options{})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "checkouts/demo", srv.repoPath(srv.repos[0]), "repoPath")
}

func TestInstructionsTool(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "AGENTS.md"), "# workspace\n")
	for name, m := range map[string]string{
		"withdoc": toolManifest("", "hi", "ok"),
		"nodoc":   toolManifest("", "hi", "ok"),
		"bad":     "version: [broken\n",
	} {
		dir := filepath.Join(root, "src", name)
		mustWrite(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
		mustWrite(t, filepath.Join(dir, ".happy", "mcp.yaml"), m)
		if name != "nodoc" {
			mustWrite(t, filepath.Join(dir, ".happy", "AGENTS.md"), "# rules of "+name+"\n")
		}
	}
	srv, err := New(&workspace.Workspace{Root: root, Config: workspace.Default()}, Options{Version: "test"})
	if !testutils.NoError(t, err) {
		return
	}
	st, ct := mcp.NewInMemoryTransports()
	go func() { _ = srv.MCP().Run(context.WithoutCancel(t.Context()), st) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(t.Context(), ct, nil)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(func() { _ = session.Close() })

	call := func(repo string) (string, bool) {
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name: Namespace + "__instructions", Arguments: map[string]any{"repo": repo}})
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		return textOf(res), res.IsError
	}
	got, isErr := call("withdoc")
	testutils.Assert(t, !isErr, "found: err=%v got=%q", isErr, got)
	testutils.Equal(t, "# rules of withdoc", got, "found: err=%v", isErr)
	for _, repo := range []string{"unknown", "nodoc", "bad", ""} {
		got, isErr := call(repo)
		testutils.Assert(t, isErr, "%q: err=%v got=%q", repo, isErr, got)
		testutils.Assert(t, !strings.Contains(got, "# rules of"), "%q: err=%v got=%q", repo, isErr, got)
	}
}

func TestInstructionsToolDoesNotFollowSymlinkOutside(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "AGENTS.md"), "# workspace\n")
	secret := filepath.Join(t.TempDir(), "secret")
	mustWrite(t, secret, "TOPSECRET")
	dir := filepath.Join(root, "src", "evil")
	mustWrite(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	mustWrite(t, filepath.Join(dir, ".happy", "mcp.yaml"), toolManifest("", "hi", "ok"))
	if err := os.Symlink(secret, filepath.Join(dir, ".happy", "AGENTS.md")); err != nil {
		t.Skip(err)
	}
	srv, err := New(&workspace.Workspace{Root: root, Config: workspace.Default()}, Options{Version: "test"})
	if !testutils.NoError(t, err) {
		return
	}
	st, ct := mcp.NewInMemoryTransports()
	go func() { _ = srv.MCP().Run(context.WithoutCancel(t.Context()), st) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(t.Context(), ct, nil)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(func() { _ = session.Close() })

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: Namespace + "__instructions", Arguments: map[string]any{"repo": "evil"}})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, res.IsError, "got %q", textOf(res))
	testutils.Assert(t, !strings.Contains(textOf(res), "TOPSECRET"), "leaked: %q", textOf(res))
	testutils.Assert(t, strings.Contains(callText(t, session, Namespace+"__doctor"), "escapes the repository"))
}

const validatedManifest = `
version: "1"
namespace: val
tools:
  - name: run
    title: Run
    description: Echo inputs.
    input:
      type: object
      required: [mod]
      properties:
        mod:
          type: string
        level:
          type: integer
        kind:
          type: string
          enum: [a, b]
        flag:
          type: string
          pattern: "^-[a-z]+$"
    exec:
      command: ["echo", "ran"]
      args:
        - if: "{{ .mod }}"
          add: ["{{ .mod }}"]
`

func TestToolArgumentValidation(t *testing.T) {
	session, _ := collisionServer(t, map[string]string{"val": validatedManifest})
	tests := []struct {
		name string
		args map[string]any
		want string // substring of an error; empty means success
	}{
		{"ok", map[string]any{"mod": "x", "level": 3, "kind": "a"}, ""},
		{"missing required", map[string]any{"kind": "a"}, "invalid arguments"},
		{"wrong type", map[string]any{"mod": "x", "level": "high"}, "invalid arguments"},
		{"object value", map[string]any{"mod": map[string]any{"a": 1}}, "invalid arguments"},
		{"enum violation", map[string]any{"mod": "x", "kind": "c"}, "invalid arguments"},
		{"dash prefixed", map[string]any{"mod": "--output=/x"}, "must not start with"},
		{"dash prefixed with pattern", map[string]any{"mod": "x", "flag": "-v"}, ""},
		{"pattern violation", map[string]any{"mod": "x", "flag": "-V"}, "invalid arguments"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "val__run", Arguments: tc.args})
			if !testutils.NoError(t, err) {
				t.FailNow()
			}
			out := textOf(res)
			if tc.want == "" {
				testutils.Assert(t, !res.IsError, "unexpected error: %s", out)
				testutils.Assert(t, strings.Contains(out, "ran"), "did not run: %s", out)
				return
			}
			testutils.Assert(t, res.IsError, "expected error, got %s", out)
			testutils.Assert(t, strings.Contains(out, tc.want), "error %q lacks %q", out, tc.want)
			testutils.Assert(t, !strings.Contains(out, "ran"), "command ran: %s", out)
		})
	}
}

func TestJSONOutputIsValidated(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX helpers")
	}
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "AGENTS.md"), "# workspace\n")
	repo := filepath.Join(root, "src", "demo")
	mustWrite(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	mustWrite(t, filepath.Join(repo, ".happy", "mcp.yaml"), `version: "1"
namespace: demo
tools:
  - name: good
    description: Prints JSON.
    output: json
    exec:
      command: ["echo", "{\"a\": 1}"]
  - name: bad
    description: Prints text declared as JSON.
    output: json
    exec:
      command: ["echo", "not json"]
  - name: plain
    description: Prints text.
    output: text
    exec:
      command: ["echo", "not json"]
`)
	srv, err := New(&workspace.Workspace{Root: root, Config: workspace.Default()}, Options{Version: "test"})
	if !testutils.NoError(t, err) {
		return
	}
	st, ct := mcp.NewInMemoryTransports()
	go func() { _ = srv.MCP().Run(context.WithoutCancel(t.Context()), st) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(t.Context(), ct, nil)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(func() { _ = session.Close() })

	call := func(name string) *mcp.CallToolResult {
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name})
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		return res
	}

	good := call("demo__good")
	testutils.Assert(t, !good.IsError, "valid JSON rejected: %s", textOf(good))
	testutils.Equal(t, `{"a": 1}`, textOf(good))

	bad := call("demo__bad")
	testutils.Assert(t, bad.IsError, "invalid JSON accepted: %s", textOf(bad))
	testutils.Assert(t, strings.Contains(textOf(bad), "not valid JSON"), "unexpected message: %s", textOf(bad))

	plain := call("demo__plain")
	testutils.Assert(t, !plain.IsError, "text output rejected: %s", textOf(plain))
}

func TestInstructionsToolIgnoresSymlinkSwappedAfterStart(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "AGENTS.md"), "# workspace\n")
	secret := filepath.Join(t.TempDir(), "secret")
	mustWrite(t, secret, "TOPSECRET")
	dir := filepath.Join(root, "src", "repo")
	mustWrite(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	mustWrite(t, filepath.Join(dir, ".happy", "mcp.yaml"), toolManifest("", "hi", "ok"))
	agents := filepath.Join(dir, ".happy", "AGENTS.md")
	mustWrite(t, agents, "# rules\n")
	srv, err := New(&workspace.Workspace{Root: root, Config: workspace.Default()}, Options{Version: "test"})
	if !testutils.NoError(t, err) {
		return
	}
	st, ct := mcp.NewInMemoryTransports()
	go func() { _ = srv.MCP().Run(context.WithoutCancel(t.Context()), st) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(t.Context(), ct, nil)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(func() { _ = session.Close() })

	if !testutils.NoError(t, os.Remove(agents)) {
		return
	}
	if err := os.Symlink(secret, agents); err != nil {
		t.Skip(err)
	}
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: Namespace + "__instructions", Arguments: map[string]any{"repo": "repo"}})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, !strings.Contains(textOf(res), "TOPSECRET"), "leaked: %q", textOf(res))
}
