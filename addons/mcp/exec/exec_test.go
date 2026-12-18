// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package exec

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestInterpolate(t *testing.T) {
	inputs := map[string]any{
		"module":    "pkg/vars",
		"threshold": float64(95),
		"ratio":     1.5,
		"on":        true,
		"empty":     "",
	}

	for _, tt := range []struct {
		name, in, want string
	}{
		{"plain", "go test", "go test"},
		{"simple", "{{ .module }}", "pkg/vars"},
		{"no spaces", "{{.module}}", "pkg/vars"},
		{"embedded", "./{{ .module }}/...", "./pkg/vars/..."},
		{"integer renders without decimals", "{{ .threshold }}", "95"},
		{"non-integer keeps precision", "{{ .ratio }}", "1.5"},
		{"bool", "{{ .on }}", "true"},
		{"empty stays empty", "{{ .empty }}", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := interpolate(tt.in, inputs, nil)
			if !testutils.NoError(t, err, "unexpected error") {
				return
			}
			testutils.Equal(t, tt.want, got)
		})
	}
}

// A placeholder naming a field the schema does not declare is a manifest bug.
// Substituting an empty string would produce a command with a hole in it and
// run it anyway, which is the worst possible way to surface that.
func TestInterpolateRejectsUndeclaredField(t *testing.T) {
	_, err := interpolate("{{ .nope }}", map[string]any{"module": "pkg/vars"}, nil)
	testutils.ErrorIs(t, err, ErrUnknownArg)
}

// Inputs are substituted into argv entries, never parsed as a command line, so
// shell metacharacters are inert data.
func TestInterpolateDoesNotInterpretShellMetacharacters(t *testing.T) {
	got, err := interpolate("{{ .module }}", map[string]any{"module": "pkg/vars; rm -rf /"}, nil)
	if !testutils.NoError(t, err, "unexpected error") {
		return
	}
	testutils.Equal(t, "pkg/vars; rm -rf /", got, "want the value passed through verbatim")
}

func TestResolveCwdConfinesToRepository(t *testing.T) {
	// resolveCwd returns symlink-resolved paths. Reach the repository through
	// a symlink, as macOS temp dirs (/var -> /private/var) are, so the test
	// holds on every platform.
	realRoot, err := filepath.EvalSymlinks(t.TempDir())
	if !testutils.NoError(t, err) {
		return
	}
	root := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(realRoot, root); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	t.Run("relative stays inside", func(t *testing.T) {
		if !testutils.NoError(t, os.MkdirAll(filepath.Join(root, "pkg", "vars"), 0o755)) {
			return
		}
		got, err := resolveCwd(root, "pkg/vars")
		if !testutils.NoError(t, err, "unexpected error") {
			return
		}
		testutils.Equal(t, filepath.Join(realRoot, "pkg", "vars"), got)
	})

	t.Run("empty means repository root", func(t *testing.T) {
		got, err := resolveCwd(root, "")
		if !testutils.NoError(t, err, "unexpected error") {
			return
		}
		testutils.Equal(t, realRoot, got)
	})

	for _, cwd := range []string{"..", "../sibling", "pkg/../../escape", "/etc"} {
		t.Run("rejects "+cwd, func(t *testing.T) {
			_, err := resolveCwd(root, cwd)
			testutils.ErrorIs(t, err, ErrOutsideRepo, "cwd %q", cwd)
		})
	}
}

func TestRunCapturesOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell-free echo equivalent")
	}
	res, err := Run(t.Context(), Request{
		RepoDir: t.TempDir(),
		Command: []string{"echo", "hello"},
	})
	if !testutils.NoError(t, err, "unexpected error") {
		return
	}
	if !testutils.Equal(t, "hello", strings.TrimSpace(res.Output)) {
		return
	}
	testutils.Equal(t, 0, res.ExitCode, "exit code")
}

// A non-zero exit is the answer to "do the tests pass", not a failure of the
// tool, so it must come back as a result with output intact.
func TestRunReportsExitCodeWithoutError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX-only helper")
	}
	res, err := Run(t.Context(), Request{
		RepoDir: t.TempDir(),
		Command: []string{"sh", "-c", "echo failing >&2; exit 3"},
	})
	if !testutils.NoError(t, err, "unexpected error") {
		return
	}
	if !testutils.Equal(t, 3, res.ExitCode, "exit code") {
		return
	}
	testutils.ContainsString(t, res.Output, "failing", "stderr should be captured, got %q", res.Output)
}

func TestRunAppliesConditionalArgs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX-only helper")
	}
	req := Request{
		RepoDir:  t.TempDir(),
		Command:  []string{"echo", "base"},
		Args:     []ArgRule{{If: "{{ .run }}", Add: []string{"-run", "{{ .run }}"}}},
		Declared: map[string]bool{"run": true},
	}

	req.Inputs = map[string]any{"run": ""}
	res, err := Run(t.Context(), req)
	if !testutils.NoError(t, err, "unexpected error") {
		return
	}
	if !testutils.Equal(t, "base", strings.TrimSpace(res.Output), "empty condition must add nothing") {
		return
	}

	req.Inputs = map[string]any{"run": "TestX"}
	res, err = Run(t.Context(), req)
	if !testutils.NoError(t, err, "unexpected error") {
		return
	}
	testutils.Equal(t, "base -run TestX", strings.TrimSpace(res.Output), "want the conditional args appended")
}

func TestRunTimesOut(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX-only helper")
	}
	_, err := Run(t.Context(), Request{
		RepoDir: t.TempDir(),
		Command: []string{"sleep", "30"},
		Timeout: 150 * time.Millisecond,
	})
	testutils.ErrorIs(t, err, ErrTimeout)
}

func TestRunRejectsEscapingCwd(t *testing.T) {
	_, err := Run(context.Background(), Request{
		RepoDir: t.TempDir(),
		Command: []string{"echo", "hi"},
		Cwd:     "../..",
	})
	testutils.ErrorIs(t, err, ErrOutsideRepo)
}

func TestInterpolateBraceInValueIsData(t *testing.T) {
	got, err := interpolate("{{ .x }}", map[string]any{"x": "a {{ b"}, map[string]bool{"x": true})
	if !testutils.NoError(t, err, "unexpected error") {
		return
	}
	if !testutils.Equal(t, "a {{ b", got) {
		return
	}
	_, err = interpolate("{{ .x }} {{", map[string]any{"x": "v"}, map[string]bool{"x": true})
	testutils.Error(t, err, "stray {{ in template must still fail")
}

func TestResolveCwdRejectsSymlinkEscape(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	if err := os.Symlink(other, filepath.Join(root, "l")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	_, err := resolveCwd(root, "l")
	if !testutils.ErrorIs(t, err, ErrOutsideRepo) {
		return
	}
	if !testutils.NoError(t, os.Mkdir(filepath.Join(root, "in"), 0o755)) {
		return
	}
	if !testutils.NoError(t, os.Symlink("in", filepath.Join(root, "ok"))) {
		return
	}
	_, err = resolveCwd(root, "ok")
	if !testutils.NoError(t, err, "inside symlink rejected") {
		return
	}
	_, err = resolveCwd(root, "missing")
	testutils.Error(t, err, "missing cwd: want a non-outside error")
	testutils.Assert(t, !errors.Is(err, ErrOutsideRepo), "missing cwd: got %v, want a non-outside error", err)
}

func TestCappedBuffer(t *testing.T) {
	b := &cappedBuffer{max: 10}
	for _, w := range []string{"01234", "56789"} {
		n, err := b.Write([]byte(w))
		if !testutils.NoError(t, err, "Write") || !testutils.Equal(t, 5, n, "Write n") {
			return
		}
	}
	if !testutils.Assert(t, !b.truncated, "exactly max: truncated") || !testutils.Equal(t, "0123456789", string(b.buf), "exactly max: buf") {
		return
	}
	n, err := b.Write([]byte("x"))
	if !testutils.NoError(t, err, "Write") || !testutils.Equal(t, 1, n, "Write n") {
		return
	}
	if !testutils.Assert(t, b.truncated, "over max: truncated") || !testutils.Equal(t, 10, len(b.buf), "over max: len") {
		return
	}
	big := &cappedBuffer{max: 4}
	n, _ = big.Write(make([]byte, 1<<20))
	testutils.Equal(t, 1<<20, n, "large write n")
	testutils.Equal(t, 4, len(big.buf), "large write retained len")
	testutils.Assert(t, cap(big.buf) <= 1024, "large write retained cap=%d", cap(big.buf))
}

func TestRunExpandsArrayPlaceholderPerElement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses echo")
	}
	res, err := Run(context.Background(), Request{
		RepoDir:  ".",
		Command:  []string{"echo", "{{ .a }}", "end"},
		Inputs:   map[string]any{"a": []any{"x", "y z", float64(3), ""}},
		Declared: map[string]bool{"a": true},
	})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "x y z 3  end\n", res.Output)
}

func TestInterpolateAllArrayElementsStaySeparateArgv(t *testing.T) {
	got, err := interpolateAll([]string{"cmd", "{{ .a }}"},
		map[string]any{"a": []any{"x; rm", "{{ .b }}"}}, map[string]bool{"a": true, "b": true})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "cmd|x; rm|{{ .b }}", strings.Join(got, "|"))
}

func TestArrayAndObjectRejectedWhereTheyCannotExpand(t *testing.T) {
	inputs := map[string]any{
		"a": []any{"x", "y"},
		"c": map[string]any{"k": float64(1)},
		"n": []any{[]any{"x"}},
	}
	declared := map[string]bool{"a": true, "c": true, "n": true}
	for _, in := range []string{"pre-{{ .a }}", "{{ .c }}", "{{ .a }}{{ .a }}"} {
		_, err := interpolate(in, inputs, declared)
		testutils.Error(t, err, in)
	}
	for _, in := range []string{"{{ .c }}", "{{ .n }}", "x={{ .a }}"} {
		_, err := interpolateAll([]string{in}, inputs, declared)
		testutils.Error(t, err, in)
	}
}

func TestRunArrayCondition(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses echo")
	}
	run := func(a any) string {
		res, err := Run(context.Background(), Request{
			RepoDir:  ".",
			Command:  []string{"echo", "base"},
			Args:     []ArgRule{{If: "{{ .a }}", Add: []string{"--f", "{{ .a }}"}}},
			Inputs:   map[string]any{"a": a},
			Declared: map[string]bool{"a": true},
		})
		if !testutils.NoError(t, err) {
			return ""
		}
		return res.Output
	}
	testutils.Equal(t, "base\n", run([]any{}))
	testutils.Equal(t, "base --f p q\n", run([]any{"p", "q"}))
}

func TestRunRejectsArrayAsExecutable(t *testing.T) {
	for name, a := range map[string][]any{"empty": {}, "elements": {"echo", "x"}} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("Run panicked: %v", r)
				}
			}()
			_, err := Run(context.Background(), Request{
				RepoDir:  ".",
				Command:  []string{"{{ .a }}"},
				Inputs:   map[string]any{"a": a},
				Declared: map[string]bool{"a": true},
			})
			if !testutils.Error(t, err) {
				return
			}
			testutils.Assert(t, errors.Is(err, Error), "want exec.Error, got %v", err)
		})
	}
}

func TestRunRejectsEmptyExecutable(t *testing.T) {
	_, err := Run(context.Background(), Request{
		RepoDir:  ".",
		Command:  []string{"{{ .a }}", "x"},
		Declared: map[string]bool{"a": true},
	})
	testutils.Error(t, err)
}

func TestRunIfTreatsFalseAsEmpty(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX-only helper")
	}
	run := func(t *testing.T, args []ArgRule, v any) string {
		t.Helper()
		res, err := Run(t.Context(), Request{
			RepoDir:  t.TempDir(),
			Command:  []string{"echo", "x"},
			Args:     args,
			Inputs:   map[string]any{"flag": v},
			Declared: map[string]bool{"flag": true},
		})
		if !testutils.NoError(t, err) {
			return ""
		}
		return strings.TrimSpace(res.Output)
	}
	cond := []ArgRule{{If: "{{ .flag }}", Add: []string{"-v"}}}
	testutils.Equal(t, "x", run(t, cond, false), "false must not satisfy if")
	testutils.Equal(t, "x -v", run(t, cond, true), "true must satisfy if")
	testutils.Equal(t, "x -v", run(t, cond, float64(0)), "0 is a value and satisfies if")

	plain := []ArgRule{{If: "{{ .flag }}", Add: []string{"{{ .flag }}"}}}
	testutils.Equal(t, "x true", run(t, plain, true))
	testutils.Equal(t, "x false", run(t, []ArgRule{{If: "go", Add: []string{"{{ .flag }}"}}}, false), "false renders as an argument")
}

func TestValueStringNumbers(t *testing.T) {
	for _, tt := range []struct {
		name string
		in   any
		want string
	}{
		{"number above 2^53", json.Number("9007199254740993"), "9007199254740993"},
		{"number above int64", json.Number("9223372036854775808"), "9223372036854775808"},
		{"number decimal", json.Number("0.1"), "0.1"},
		{"number trailing zero", json.Number("95.0"), "95"},
		{"number exponent", json.Number("1e21"), "1000000000000000000000"},
		{"float 2^63", float64(1 << 63), "9223372036854775808"},
		{"float 1e21", float64(1e21), "1000000000000000000000"},
		{"float 95", float64(95), "95"},
		{"float 0.1", 0.1, "0.1"},
		{"float negative", float64(-3), "-3"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testutils.Equal(t, tt.want, valueString(tt.in))
		})
	}
}
