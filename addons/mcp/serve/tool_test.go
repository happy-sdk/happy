// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package serve

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/happy-sdk/happy/lib/workspace"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// logServer serves one repo "t" with the given manifest and collects Logf
// output.
func logServer(t *testing.T, manifest string) (*mcp.ClientSession, func() []string) {
	t.Helper()
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "AGENTS.md"), "# workspace\n")
	repo := filepath.Join(root, "src", "t")
	mustWrite(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	mustWrite(t, filepath.Join(repo, ".happy", "mcp.yaml"), manifest)

	var mu sync.Mutex
	var logs []string
	srv, err := New(&workspace.Workspace{Root: root, Config: workspace.Default()}, Options{
		Version: "test",
		Logf: func(format string, args ...any) {
			mu.Lock()
			defer mu.Unlock()
			logs = append(logs, fmtLog(format, args...))
		},
	})
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	st, ct := mcp.NewInMemoryTransports()
	go func() { _ = srv.MCP().Run(context.WithoutCancel(t.Context()), st) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(t.Context(), ct, nil)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(func() { _ = session.Close() })
	return session, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), logs...)
	}
}

func fmtLog(format string, args ...any) string {
	return strings.TrimSpace(fmt.Sprintf(format, args...))
}

const arrayManifest = `version: "1"
namespace: t
tools:
  - name: list
    description: Takes arrays.
    input:
      type: object
      properties:
        plain:
          type: array
          items:
            type: string
        allowed:
          type: array
          items:
            type: string
            pattern: "^-[a-z]+$"
        loose:
          type: array
    exec:
      command: ["echo", "ran"]
`

func TestArrayItemsLeadingDash(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX helpers")
	}
	session, _ := logServer(t, arrayManifest)
	tests := []struct {
		name string
		args map[string]any
		want string // substring of the error; empty means success
	}{
		{"plain items", map[string]any{"plain": []any{"a", "b"}}, ""},
		{"dash item rejected", map[string]any{"plain": []any{"a", "--output=/x"}}, `"plain" must not start with`},
		{"dash item without items schema rejected", map[string]any{"loose": []any{"-x"}}, `"loose" must not start with`},
		{"dash item allowed by items pattern", map[string]any{"allowed": []any{"-v", "-q"}}, ""},
		{"item violating items pattern", map[string]any{"allowed": []any{"-V"}}, "invalid arguments"},
		{"non-dash item violating items pattern", map[string]any{"allowed": []any{"v"}}, "invalid arguments"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "t__list", Arguments: tc.args})
			if !testutils.NoError(t, err) {
				t.FailNow()
			}
			out := textOf(res)
			if tc.want == "" {
				testutils.Assert(t, !res.IsError, "unexpected error: %s", out)
				testutils.Equal(t, "ran", out)
				return
			}
			testutils.Assert(t, res.IsError, "expected error, got %s", out)
			testutils.Assert(t, strings.Contains(out, tc.want), "error %q lacks %q", out, tc.want)
			testutils.Assert(t, !strings.Contains(out, "ran"), "command ran: %s", out)
		})
	}
}

func TestInvalidInputSchemaWithholdsRepo(t *testing.T) {
	session, _ := logServer(t, `version: "1"
namespace: t
tools:
  - name: broken
    description: Has a schema that cannot be compiled.
    input:
      type: object
      properties:
        x:
          type: [not, a, type]
          pattern: "("
    exec:
      command: ["echo", "ran"]
  - name: fine
    description: Valid.
    exec:
      command: ["echo", "ran"]
`)
	res, err := session.ListTools(t.Context(), &mcp.ListToolsParams{})
	if !testutils.NoError(t, err) {
		return
	}
	names := map[string]bool{}
	for _, tool := range res.Tools {
		names[tool.Name] = true
	}
	testutils.Assert(t, !names["t__broken"], "tool with invalid schema was registered")
	// The schema is reported as a manifest issue at load time, so the whole
	// repository is withheld like any other manifest issue.
	testutils.Assert(t, !names["t__fine"], "repository with a manifest issue served a tool")

	_, err = session.CallTool(t.Context(), &mcp.CallToolParams{Name: "t__broken"})
	testutils.Assert(t, err != nil, "calling an unregistered tool succeeded")
}

func TestJSONOutputTruncatedIsAnError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX helpers")
	}
	session, _ := logServer(t, `version: "1"
namespace: t
tools:
  - name: big
    description: Prints more than the output cap.
    output: json
    exec:
      command: ["sh", "-c", "printf '\"'; head -c 2000000 /dev/zero | tr '\\0' a; printf '\"'"]
`)
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "t__big"})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, res.IsError, "truncated json accepted")
	testutils.Assert(t, strings.Contains(textOf(res), "truncated"), "unexpected message: %.200s", textOf(res))
}

func TestToolOutputEdgeCases(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX helpers")
	}
	session, _ := logServer(t, `version: "1"
namespace: t
tools:
  - name: quiet
    description: Prints nothing.
    exec:
      command: ["true"]
  - name: big
    description: Prints more than the output cap.
    exec:
      command: ["sh", "-c", "head -c 2000000 /dev/zero | tr '\\0' a"]
`)
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "t__quiet"})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, !res.IsError, "unexpected error: %s", textOf(res))
	testutils.Equal(t, "(no output, exit 0)", textOf(res))

	res, err = session.CallTool(t.Context(), &mcp.CallToolParams{Name: "t__big"})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, !res.IsError, "unexpected error")
	testutils.Assert(t, strings.Contains(textOf(res), "[output truncated at"), "no truncation note")
}

func TestToolArgumentsEdgeCases(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX helpers")
	}
	session, _ := logServer(t, `version: "1"
namespace: t
tools:
  - name: echo
    description: Prints ran.
    exec:
      command: ["echo", "ran"]
  - name: missing
    description: Command that does not exist.
    exec:
      command: ["happy-no-such-command-for-test"]
`)
	call := func(name string, args any) *mcp.CallToolResult {
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		return res
	}

	// A null argument object means "no arguments".
	res := call("t__echo", json.RawMessage("null"))
	testutils.Assert(t, !res.IsError, "null arguments rejected: %s", textOf(res))
	testutils.Equal(t, "ran", textOf(res))

	// Arguments that are not an object are refused before anything runs.
	res = call("t__echo", []any{1})
	testutils.Assert(t, res.IsError, "array arguments accepted")
	testutils.Assert(t, strings.Contains(textOf(res), "cannot decode arguments"), "unexpected message: %s", textOf(res))
	testutils.Assert(t, !strings.Contains(textOf(res), "ran"), "command ran")

	// A command that cannot start is reported as a tool error.
	res = call("t__missing", nil)
	testutils.Assert(t, res.IsError, "missing command reported success: %s", textOf(res))
}

func TestReposReturnsSnapshot(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "AGENTS.md"), "# workspace\n")
	mustWrite(t, filepath.Join(root, "src", "t", ".git", "HEAD"), "ref: refs/heads/main\n")
	mustWrite(t, filepath.Join(root, "src", "t", ".happy", "mcp.yaml"), toolManifest("t", "x", "y"))
	srv, err := New(&workspace.Workspace{Root: root, Config: workspace.Default()}, Options{Version: "test"})
	if !testutils.NoError(t, err) {
		return
	}
	repos := srv.Repos()
	if !testutils.Len(t, repos, 1) {
		return
	}
	testutils.Equal(t, "t", repos[0].Name)
}

func TestDoctorAndSkillLookupOnBareWorkspace(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "AGENTS.md"), "# workspace\n")
	mustWrite(t, filepath.Join(root, "src", "bare", ".git", "HEAD"), "ref: refs/heads/main\n")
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

	doctor := callText(t, session, Namespace+"__doctor")
	testutils.Assert(t, strings.Contains(doctor, "Not onboarded (no .happy directory): bare"), "doctor: %s", doctor)

	bad := callArgs(t, session, Namespace+"__skill", map[string]any{"name": "nonamespace"})
	testutils.Assert(t, strings.Contains(bad, "name must be <namespace>/<skill>"), "skill: %s", bad)
}

func TestLargeIntegerArgumentIsExact(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses POSIX helpers")
	}
	session, _ := logServer(t, `version: "1"
namespace: t
tools:
  - name: show
    description: Echoes numbers.
    input:
      type: object
      properties:
        id:
          type: integer
        ratio:
          type: number
    exec:
      command: ["echo", "{{ .id }}|{{ .ratio }}"]
`)
	for _, tc := range []struct{ name, args, want string }{
		{"above 2^53", `{"id": 9007199254740993}`, "9007199254740993|"},
		{"ratio", `{"id": 95, "ratio": 0.1}`, "95|0.1"},
		{"exponent id", `{"id": 1e21}`, "1000000000000000000000|"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "t__show", Arguments: json.RawMessage(tc.args)})
			if !testutils.NoError(t, err) {
				t.FailNow()
			}
			testutils.Assert(t, !res.IsError, "unexpected error: %s", textOf(res))
			testutils.Equal(t, tc.want, textOf(res))
		})
	}
}
