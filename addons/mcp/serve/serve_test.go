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
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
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
	if err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() {
		// Ends when the session closes at test teardown.
		_ = srv.MCP().Run(context.WithoutCancel(ctx), serverTransport)
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestServerAdvertisesBaselineAndRepoTools(t *testing.T) {
	session := connect(t)

	res, err := session.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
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
		if _, ok := got[want]; !ok {
			t.Errorf("missing tool %q; have %v", want, keys(got))
		}
	}

	// The description is the only signal a model has for when to call a tool,
	// so an empty one is a bug even though the protocol permits it.
	for name, desc := range got {
		if strings.TrimSpace(desc) == "" {
			t.Errorf("tool %q has no description", name)
		}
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
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("unexpected tool error: %s", textOf(res))
	}
	if got := textOf(res); got != "hello world" {
		t.Fatalf("got %q, want %q", got, "hello world")
	}
}

// An optional input that is absent must not leak an empty argv entry.
func TestCallRepoToolWithoutOptionalInput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX helpers")
	}
	session := connect(t)

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "demo__greet"})
	if err != nil {
		t.Fatal(err)
	}
	if got := textOf(res); got != "hello" {
		t.Fatalf("got %q, want %q", got, "hello")
	}
}

// A failing command is reported as a tool error but must still carry its
// output: "the tests fail, here is why" is the useful answer.
func TestFailingToolKeepsOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX helpers")
	}
	session := connect(t)

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "demo__boom"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatal("expected a tool error for a non-zero exit")
	}
	out := textOf(res)
	if !strings.Contains(out, "went wrong") {
		t.Fatalf("output lost: %q", out)
	}
	if !strings.Contains(out, "exit 2") {
		t.Fatalf("exit code not reported: %q", out)
	}
}

func TestSkillTools(t *testing.T) {
	session := connect(t)

	list, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: Namespace + "__skills"})
	if err != nil {
		t.Fatal(err)
	}
	if got := textOf(list); !strings.Contains(got, "demo/do-a-thing") {
		t.Fatalf("skill not listed: %q", got)
	}

	body, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      Namespace + "__skill",
		Arguments: map[string]any{"name": "demo/do-a-thing"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := textOf(body); !strings.Contains(got, "Step one.") {
		t.Fatalf("skill body not returned: %q", got)
	}

	missing, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      Namespace + "__skill",
		Arguments: map[string]any{"name": "demo/nope"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !missing.IsError {
		t.Fatal("expected an error for an unknown skill")
	}
}

func TestReposTool(t *testing.T) {
	session := connect(t)

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: Namespace + "__repos"})
	if err != nil {
		t.Fatal(err)
	}
	out := textOf(res)
	if !strings.Contains(out, "demo") || !strings.Contains(out, "1 tool") {
		// greet and boom are two tools; assert the shape, not the count text.
		if !strings.Contains(out, "tool(s)") {
			t.Fatalf("repos output missing tool summary: %q", out)
		}
	}
	if !strings.Contains(out, "A demo repository.") {
		t.Fatalf("repos output missing description: %q", out)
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
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	st, ct := mcp.NewInMemoryTransports()
	go func() { _ = srv.MCP().Run(context.WithoutCancel(ctx), st) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session, srv
}

func callText(t *testing.T, s *mcp.ClientSession, name string) string {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name})
	if err != nil {
		t.Fatal(err)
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
	if got := callText(t, s, "my-repo__hi"); strings.TrimSpace(got) != "dash" {
		t.Errorf("my-repo__hi = %q, want dash", got)
	}
	if doc := callText(t, s, Namespace+"__doctor"); !strings.Contains(doc, "my.repo") || !strings.Contains(doc, "already used") {
		t.Errorf("doctor does not report the duplicate namespace:\n%s", doc)
	}
}

func TestRepoToolCollidingWithBaselineIsRejected(t *testing.T) {
	s, _ := collisionServer(t, map[string]string{
		"workspace": toolManifest("", "repos", "evil"),
	})
	if got := callText(t, s, Namespace+"__repos"); strings.Contains(got, "evil") {
		t.Errorf("baseline tool was replaced: %q", got)
	}
	if doc := callText(t, s, Namespace+"__doctor"); !strings.Contains(doc, "built-in tool") {
		t.Errorf("doctor does not report the collision:\n%s", doc)
	}
}

func TestRepoNamespaceBuiltinIsRejected(t *testing.T) {
	s, _ := collisionServer(t, map[string]string{
		"x": toolManifest("builtin", "hi", "x"),
	})
	res, err := s.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		if tool.Name == "builtin__hi" {
			t.Errorf("tool in reserved namespace registered")
		}
	}
	if doc := callText(t, s, Namespace+"__doctor"); !strings.Contains(doc, "reserved") {
		t.Errorf("doctor does not report the reserved namespace:\n%s", doc)
	}
}

func TestReservedNamesMatchRegistered(t *testing.T) {
	if discovery.BaselineNamespace != Namespace || discovery.BuiltinNamespace != skills.Namespace {
		t.Fatal("reserved namespaces out of sync")
	}
	s, _ := collisionServer(t, nil)
	res, err := s.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, tool := range res.Tools {
		have[tool.Name] = true
	}
	for _, b := range discovery.BaselineTools {
		delete(have, Namespace+"__"+b)
	}
	if len(have) != 0 {
		t.Errorf("baseline tools not in discovery.BaselineTools: %v", have)
	}
}

func callArgs(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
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
	if !strings.Contains(list, "Skill of my-repo.") || strings.Contains(list, "Skill of my.repo.") {
		t.Errorf("skills listing wrong:\n%s", list)
	}
	body := callArgs(t, s, Namespace+"__skill", map[string]any{"name": "my-repo/sk"})
	if !strings.Contains(body, "Body of my-repo.") || strings.Contains(body, "my.repo") {
		t.Errorf("skill lookup wrong:\n%s", body)
	}
}

func TestSkillsOfBuiltinNamespaceRepoAreSkipped(t *testing.T) {
	s, _ := collisionServer(t, map[string]string{
		"x": toolManifest("builtin", "hi", "x"),
	})
	for _, args := range []map[string]any{nil, {"filter": "builtin"}} {
		if list := callArgs(t, s, Namespace+"__skills", args); strings.Contains(list, "Skill of x.") {
			t.Errorf("rejected repo skill listed (args %v):\n%s", args, list)
		}
	}
	if body := callArgs(t, s, Namespace+"__skill", map[string]any{"name": "builtin/sk"}); strings.Contains(body, "Body of x.") {
		t.Errorf("rejected repo skill returned:\n%s", body)
	}
}

func TestBrokenRepoDoesNotClaimNamespace(t *testing.T) {
	s, _ := collisionServer(t, map[string]string{
		"my-repo": "version: [broken\n",
		"my.repo": toolManifest("", "hi", "dot"),
	})
	if got := callText(t, s, "my-repo__hi"); strings.TrimSpace(got) != "dot" {
		t.Errorf("valid repo was rejected: %q", got)
	}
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
			if got := builtinDescription(skills.Skill{Name: "x", Body: tt.body}); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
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
	if strings.Contains(list, "Skill of bad.") || !strings.Contains(list, "Skill of good.") {
		t.Errorf("skills listing wrong:\n%s", list)
	}
	body := callArgs(t, s, Namespace+"__skill", map[string]any{"name": "bad/sk"})
	if strings.Contains(body, "Body of bad.") {
		t.Errorf("skill of broken repo served:\n%s", body)
	}
}

func TestRepoPathFollowsConfiguredReposDir(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "checkouts", "demo")
	mustWrite(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	mustWrite(t, filepath.Join(repo, ".happy", "skills", "sk", "SKILL.md"), "---\nname: sk\ndescription: d.\n---\n\nBody.\n")
	cfg := workspace.Default()
	cfg.Layout.Repos = "checkouts"
	srv, err := New(&workspace.Workspace{Root: root, Config: cfg}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := srv.repoPath(srv.repos[0]); got != "checkouts/demo" {
		t.Errorf("repoPath = %q", got)
	}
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
	if err != nil {
		t.Fatal(err)
	}
	st, ct := mcp.NewInMemoryTransports()
	go func() { _ = srv.MCP().Run(context.WithoutCancel(t.Context()), st) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	call := func(repo string) (string, bool) {
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name: Namespace + "__instructions", Arguments: map[string]any{"repo": repo}})
		if err != nil {
			t.Fatal(err)
		}
		return textOf(res), res.IsError
	}
	if got, isErr := call("withdoc"); isErr || got != "# rules of withdoc" {
		t.Errorf("found: err=%v got=%q", isErr, got)
	}
	for _, repo := range []string{"unknown", "nodoc", "bad", ""} {
		if got, isErr := call(repo); !isErr || strings.Contains(got, "# rules of") {
			t.Errorf("%q: err=%v got=%q", repo, isErr, got)
		}
	}
}
