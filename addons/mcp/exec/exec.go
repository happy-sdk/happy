// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

// Package exec runs the commands declared by a repository's agent manifest.
//
// Manifests declare commands that execute on a maintainer's machine. That is
// the point of them, and it is also the risk, so this package is deliberately
// narrow:
//
//   - argv only, never a shell
//   - inputs interpolate into separate argv entries, never into a command line
//   - an array input expands to one argv entry per element when its
//     placeholder is a whole entry; arrays elsewhere (including the executable),
//     and objects, are errors
//   - only fields declared in the tool's input schema may be referenced
//   - the working directory must resolve inside the declaring repository
//   - every run is bounded by a timeout and killed as a process group
package exec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	Error          = errors.New("exec")
	ErrOutsideRepo = fmt.Errorf("%w: path escapes repository", Error)
	ErrUnknownArg  = fmt.Errorf("%w: unknown input", Error)
	ErrTimeout     = fmt.Errorf("%w: timed out", Error)
)

// DefaultTimeout bounds a tool that declares none.
const DefaultTimeout = 2 * time.Minute

// killGrace is how long a timed-out command gets to exit after SIGTERM before
// it is killed.
const killGrace = 500 * time.Millisecond

// MaxOutput caps captured output so a runaway command cannot exhaust memory or
// blow past what a client will accept in one response.
const MaxOutput = 1 << 20 // 1 MiB

// placeholder matches {{ .field }} with optional surrounding spaces.
var placeholder = regexp.MustCompile(`\{\{\s*\.([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// Placeholders returns the input names referenced by {{ .name }} in s, in
// order of appearance.
func Placeholders(s string) []string {
	var names []string
	for _, m := range placeholder.FindAllStringSubmatch(s, -1) {
		names = append(names, m[1])
	}
	return names
}

// Request is one command to run on behalf of a declarative tool.
type Request struct {
	// RepoDir is the repository root. Everything must resolve inside it.
	RepoDir string
	// Command is argv. Entries may contain {{ .field }} placeholders.
	Command []string
	// Cwd is repository-relative and may contain placeholders.
	Cwd string
	// Args are conditional argv additions.
	Args []ArgRule
	// Inputs are the validated tool arguments available to placeholders.
	Inputs map[string]any
	// Declared is the set of input names the tool's schema declares. A
	// placeholder naming a declared input the caller omitted renders empty;
	// one naming anything outside this set is a manifest bug and fails. When
	// nil every unsupplied placeholder is treated as a bug.
	Declared map[string]bool
	// Timeout bounds the run.
	Timeout time.Duration
}

// ArgRule appends Add when If interpolates to a non-empty value.
//
// In If, a boolean false input counts as empty, so "{{ .force }}" with
// force=false adds nothing while force=true does. Numbers are not falsy: 0 is
// a real value and satisfies If. Outside If, false still renders as "false".
type ArgRule struct {
	If  string
	Add []string
}

// Result is the outcome of a run. A non-zero exit is a result, not an error:
// the output is what the caller wanted, and an agent needs to see it.
type Result struct {
	Output    string
	ExitCode  int
	Truncated bool
	Duration  time.Duration
}

// Run executes the request. It returns an error only when the request itself
// is invalid or the command could not be started or completed - a command that
// runs and fails reports through Result.ExitCode.
func Run(ctx context.Context, req Request) (*Result, error) {
	if len(req.Command) == 0 {
		return nil, fmt.Errorf("%w: empty command", Error)
	}

	// The executable is a single entry: an array may not choose it.
	exe, err := interpolate(req.Command[0], req.Inputs, req.Declared)
	if err != nil {
		return nil, err
	}
	rest, err := interpolateAll(req.Command[1:], req.Inputs, req.Declared)
	if err != nil {
		return nil, err
	}
	argv := append([]string{exe}, rest...)
	for _, rule := range req.Args {
		cond, err := interpolateEntry(rule.If, withoutFalse(req.Inputs), req.Declared)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(strings.Join(cond, "")) == "" {
			continue
		}
		add, err := interpolateAll(rule.Add, req.Inputs, req.Declared)
		if err != nil {
			return nil, err
		}
		argv = append(argv, add...)
	}

	cwd, err := interpolate(req.Cwd, req.Inputs, req.Declared)
	if err != nil {
		return nil, err
	}
	dir, err := resolveCwd(req.RepoDir, cwd)
	if err != nil {
		return nil, err
	}

	timeout := req.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	// Kill the whole group: a build or test command spawns children, and
	// cancelling only the parent leaves them running past the timeout.
	configureProcessGroup(cmd)
	cmd.Cancel = func() error { return terminateGroup(cmd) }
	// A command may trap SIGTERM or leave grandchildren holding the output
	// pipe. After the grace period Wait force-kills the leader and closes the
	// pipes, and killGroup below finishes off the rest of the group.
	cmd.WaitDelay = killGrace

	buf := &cappedBuffer{max: MaxOutput}
	cmd.Stdout = buf
	cmd.Stderr = buf

	started := time.Now()
	runErr := cmd.Run()
	elapsed := time.Since(started)
	if ctx.Err() != nil {
		killGroup(cmd)
	}

	res := &Result{Duration: elapsed}
	res.Output = string(buf.buf)
	res.Truncated = buf.truncated

	if runErr != nil {
		var exitErr *exec.ExitError
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return res, fmt.Errorf("%w after %s", ErrTimeout, timeout)
		case ctx.Err() != nil:
			return res, fmt.Errorf("%w: cancelled: %w", Error, ctx.Err())
		case errors.As(runErr, &exitErr):
			res.ExitCode = exitErr.ExitCode()
		default:
			return res, fmt.Errorf("%w: %s", Error, runErr.Error())
		}
	}
	return res, nil
}

// cappedBuffer retains at most max bytes and discards the rest, while still
// reporting full writes so the child never blocks on a full pipe.
type cappedBuffer struct {
	buf       []byte
	max       int
	truncated bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if room := c.max - len(c.buf); len(p) <= room {
		c.buf = append(c.buf, p...)
	} else {
		if room > 0 {
			c.buf = append(c.buf, p[:room]...)
		}
		c.truncated = true
	}
	return len(p), nil
}

// resolveCwd confines the working directory to the repository. A manifest that
// points outside its own root is rejected rather than clamped, because the
// intent is unrecoverable at that point.
func resolveCwd(repoDir, cwd string) (string, error) {
	root, err := filepath.Abs(repoDir)
	if err != nil {
		return "", err
	}
	if cwd == "" {
		cwd = "."
	}
	if filepath.IsAbs(cwd) {
		return "", fmt.Errorf("%w: cwd %q must be repository-relative", ErrOutsideRepo, cwd)
	}
	joined := filepath.Clean(filepath.Join(root, cwd))
	rel, err := filepath.Rel(root, joined)
	if err != nil {
		return "", fmt.Errorf("%w: %q", ErrOutsideRepo, cwd)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %q resolves outside %s", ErrOutsideRepo, cwd, root)
	}
	// The lexical check cannot see symlinks: resolve both sides and re-check.
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("%w: resolve repository %s: %v", Error, root, err)
	}
	realJoined, err := filepath.EvalSymlinks(joined)
	if err != nil {
		return "", fmt.Errorf("%w: cwd %q: %v", Error, cwd, err)
	}
	rel, err = filepath.Rel(realRoot, realJoined)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %q resolves outside %s", ErrOutsideRepo, cwd, root)
	}
	return realJoined, nil
}

// interpolateAll interpolates each entry; an entry that is exactly one
// placeholder bound to an array expands to one argv entry per element.
// withoutFalse returns inputs with boolean false values removed, so that a
// declared false input renders empty in an if condition.
func withoutFalse(inputs map[string]any) map[string]any {
	out := make(map[string]any, len(inputs))
	for k, v := range inputs {
		if b, ok := v.(bool); ok && !b {
			continue
		}
		out[k] = v
	}
	return out
}

func interpolateAll(in []string, inputs map[string]any, declared map[string]bool) ([]string, error) {
	out := make([]string, 0, len(in))
	for _, s := range in {
		v, err := interpolateEntry(s, inputs, declared)
		if err != nil {
			return nil, err
		}
		out = append(out, v...)
	}
	return out, nil
}

// interpolateEntry returns the argv entries for s. Only an entry consisting of
// a single placeholder may be bound to an array; its elements (scalars only)
// become separate entries, each used verbatim and never re-interpolated.
func interpolateEntry(s string, inputs map[string]any, declared map[string]bool) ([]string, error) {
	if m := placeholder.FindStringSubmatch(s); m != nil && m[0] == strings.TrimSpace(s) {
		if arr, ok := inputs[m[1]].([]any); ok {
			out := make([]string, 0, len(arr))
			for _, el := range arr {
				switch el.(type) {
				case []any, map[string]any:
					return nil, fmt.Errorf("%w: array input %q has a non-scalar element", Error, m[1])
				}
				out = append(out, valueString(el))
			}
			return out, nil
		}
	}
	v, err := interpolate(s, inputs, declared)
	if err != nil {
		return nil, err
	}
	return []string{v}, nil
}

// interpolate substitutes {{ .field }} from inputs.
//
// An omitted but declared input renders empty, which is how optional arguments
// stay optional. Referencing a field the schema never declares is an error
// rather than an empty string: that is a manifest bug, and silently producing
// a command with a hole in it and running it anyway is the worst way to
// surface one.
func interpolate(s string, inputs map[string]any, declared map[string]bool) (string, error) {
	if s == "" || !strings.Contains(s, "{{") {
		return s, nil
	}
	// Leftover "{{" is judged on the template, never on substituted values:
	// a value is data and may legitimately contain "{{".
	if strings.Contains(placeholder.ReplaceAllString(s, ""), "{{") {
		return "", fmt.Errorf("%w: unresolved placeholder in %q", Error, s)
	}
	var bad, unsupported string
	out := placeholder.ReplaceAllStringFunc(s, func(match string) string {
		name := placeholder.FindStringSubmatch(match)[1]
		v, ok := inputs[name]
		if !ok {
			if !declared[name] && bad == "" {
				bad = name
			}
			return ""
		}
		switch v.(type) {
		case []any, map[string]any:
			if unsupported == "" {
				unsupported = name
			}
			return ""
		}
		return valueString(v)
	})
	if unsupported != "" {
		return "", fmt.Errorf("%w: input %q is an array or object; an array may only be a whole argv entry ({{ .%s }} alone), objects are not supported", Error, unsupported, unsupported)
	}
	if bad != "" {
		return "", fmt.Errorf("%w: %q is not among the declared inputs", ErrUnknownArg, bad)
	}
	return out, nil
}

func valueString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case json.Number:
		// Keeps the digits the caller sent, so ids above 2^53 survive.
		return numberString(t)
	case float64:
		// Never exponent notation: 95 is "95", not "95.000000" or "9.5e+01",
		// and 1e21 is a plain digit string.
		return formatFloat(t)
	default:
		// Arrays and objects are rejected before they reach here.
		return fmt.Sprint(t)
	}
}

// numberString renders a JSON number without exponent notation. Plain
// integers are passed through verbatim; anything else goes through float64.
func numberString(n json.Number) string {
	s := n.String()
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		return strconv.FormatInt(i, 10)
	}
	if !strings.ContainsAny(s, ".eE") {
		return s // integer outside int64, digits intact
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return s
	}
	return formatFloat(f)
}

// formatFloat renders f without exponent notation. Whole values print their
// exact digits (2^63 is 9223372036854775808, not 9223372036854776000).
func formatFloat(f float64) string {
	if f == math.Trunc(f) && !math.IsInf(f, 0) {
		return new(big.Float).SetFloat64(f).Text('f', 0)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}
