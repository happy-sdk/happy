// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package pipeline

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tr "github.com/happy-sdk/happy/lib/taskrunner"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// taskLine is one result line of the taskrunner's plain output.
type taskLine struct {
	mark string // ✓ success, ✗ failure, ⚐ skipped, ☉ info
	name string
	msg  string
}

// runTasks runs tasks through a taskrunner and returns the result line of
// every task, in order, plus the error of the run. Tasks expose no getters,
// so the results are read from the runner's plain (non-terminal) output.
func runTasks(t *testing.T, tasks []tr.Task) ([]taskLine, error) {
	t.Helper()
	out, err := os.CreateTemp(t.TempDir(), "taskrunner-out")
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	defer func() { _ = out.Close() }()

	orig := os.Stdout
	os.Stdout = out
	r := tr.New("test")
	for _, task := range tasks {
		r.AddTask(task)
	}
	runErr := r.Run()
	os.Stdout = orig

	raw, err := os.ReadFile(out.Name())
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	var lines []taskLine
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimSpace(line)
		if i := strings.LastIndex(line, " ["); i >= 0 && strings.HasSuffix(line, "]") {
			line = line[:i]
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.Contains("✓✗⚐☉⚠", fields[0]) {
			continue
		}
		lines = append(lines, taskLine{mark: fields[0], name: fields[1], msg: strings.Join(fields[2:], " ")})
	}
	// The first line is the runner's own summary.
	if len(lines) > 0 && lines[0].name == "test" {
		lines = lines[1:]
	}
	return lines, runErr
}

func findLine(lines []taskLine, name string) (taskLine, bool) {
	for _, l := range lines {
		if l.name == name {
			return l, true
		}
	}
	return taskLine{}, false
}

// tinyProject creates a project of a passing module "good", a module "bad"
// with a failing test and an ignored module "skipme" with a failing test.
// The fake linter fails in a directory containing a file named lint-fails.
func tinyProject(t *testing.T, extraConfig string) *Project {
	t.Helper()
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOPROXY", "off")

	root := t.TempDir()
	mod := func(dir, name, body string) {
		writeFile(t, filepath.Join(root, dir, "go.mod"), "module example.com/"+name+"\n\ngo 1.24\n")
		writeFile(t, filepath.Join(root, dir, name+".go"), "package "+name+"\n\nfunc One() int { return 1 }\n")
		writeFile(t, filepath.Join(root, dir, name+"_test.go"),
			"package "+name+"\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n"+body+"\n}\n")
	}
	mod("good", "good", "\tif One() != 1 {\n\t\tt.Fatal(\"bad\")\n\t}")
	mod("bad", "bad", "\tt.Fatal(\"always fails\")")
	mod("skipme", "skipme", "\tt.Fatal(\"must never run\")")
	writeFile(t, filepath.Join(root, "bad", "lint-fails"), "")
	writeFile(t, filepath.Join(root, "skipme", "lint-fails"), "")

	bin := filepath.Join(t.TempDir(), "golangci-lint")
	script := "#!/bin/sh\necho \"$@\" > \"$(dirname \"$0\")/args-$(basename \"$PWD\")\"\n" +
		"[ -e lint-fails ] && { echo 'lint finding'; exit 1; }\nexit 0\n"
	writeFile(t, bin, script)
	if !testutils.NoError(t, os.Chmod(bin, 0o755)) {
		t.FailNow()
	}

	writeFile(t, filepath.Join(root, ConfigFileName), fmt.Sprintf(`version: "1"
ignore:
  - skipme
linter:
  enabled: true
  golangci-lint:
    enabled: true
    path: %s
    disable:
      - noisy
      - loud
%s`, bin, extraConfig))

	prj, err := Open(testSession(t), root)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return prj
}

func TestLintTasks(t *testing.T) {
	prj := tinyProject(t, "")
	tasks := prj.lintTasks(testSession(t))
	lines, err := runTasks(t, tasks)
	testutils.Assert(t, err != nil, "a failing linter must fail the run")

	// "linting" plus one task per module that is not ignored.
	testutils.Equal(t, 3, len(lines), "lines: %+v", lines)
	l, ok := findLine(lines, "linting")
	testutils.Assert(t, ok && l.mark == "✓", "%+v", l)
	l, ok = findLine(lines, "good/")
	testutils.Assert(t, ok && l.mark == "✓", "%+v", l)
	l, ok = findLine(lines, "bad/")
	testutils.Assert(t, ok && l.mark == "✗", "%+v", l)
	_, ok = findLine(lines, "skipme/")
	testutils.Assert(t, !ok, "an ignored module produced a task")

	args, err := os.ReadFile(filepath.Join(filepath.Dir(prj.Config().Get("linter.golangci-lint.path").String()), "args-good"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "run --disable=noisy,loud ./...", strings.TrimSpace(string(args)))
}

func TestLintTasksDisabled(t *testing.T) {
	prj := tinyProject(t, "")
	profile, err := configProfile(t, map[string]string{"linter.enabled": "false"})
	if !testutils.NoError(t, err) {
		return
	}
	prj.SetConfig(profile)
	// A disabled linter is a single skipped task and nothing else.
	lines, err := runTasks(t, prj.lintTasks(testSession(t)))
	testutils.NoError(t, err)
	testutils.Equal(t, 1, len(lines), "lines: %+v", lines)
	testutils.Equal(t, taskLine{mark: "⚐", name: "linting", msg: "linting disabled"}, lines[0])

	testutils.Assert(t, errors.Is(prj.Lint(testSession(t)), Error), "Lint of a disabled linter must return the project error")
}

func TestLintRuns(t *testing.T) {
	prj := tinyProject(t, "")
	discardStdout(t)
	testutils.Error(t, prj.Lint(testSession(t)), "bad module lints with findings")
}

func TestTestRuns(t *testing.T) {
	prj := tinyProject(t, "tests:\n  enabled: true\n")
	discardStdout(t)
	testutils.Error(t, prj.Test(testSession(t)), "bad module has a failing test")

	prj = tinyProject(t, "tests:\n  enabled: false\n")
	testutils.NoError(t, prj.Test(testSession(t)))
}

// discardStdout silences the runner's output for the rest of the test.
func discardStdout(t *testing.T) {
	t.Helper()
	devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	orig := os.Stdout
	os.Stdout = devnull
	t.Cleanup(func() {
		os.Stdout = orig
		_ = devnull.Close()
	})
}

func TestTestTasks(t *testing.T) {
	prj := tinyProject(t, "tests:\n  enabled: true\n")
	lines, err := runTasks(t, prj.testTasks(testSession(t)))
	testutils.Assert(t, err != nil, "a failing go test must fail the run")

	testutils.Equal(t, 3, len(lines), "lines: %+v", lines)
	l, ok := findLine(lines, "tests")
	testutils.Assert(t, ok && l.mark == "✓", "%+v", l)
	l, ok = findLine(lines, "good/")
	testutils.Assert(t, ok && l.mark == "✓" && strings.Contains(l.msg, "full"), "%+v", l)
	l, ok = findLine(lines, "bad/")
	testutils.Assert(t, ok && l.mark == "✗", "%+v", l)
	_, ok = findLine(lines, "skipme/")
	testutils.Assert(t, !ok, "an ignored module produced a task")
}

func TestTestTasksDisabled(t *testing.T) {
	prj := tinyProject(t, "tests:\n  enabled: false\n")
	lines, _ := runTasks(t, prj.testTasks(testSession(t)))
	testutils.Equal(t, 1, len(lines), "lines: %+v", lines)
	testutils.Equal(t, taskLine{mark: "⚐", name: "tests", msg: "tests disabled"}, lines[0])
}

// A module without packages must not run go test with an empty -coverpkg.
func TestTestTasksModuleWithoutPackages(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/empty\n\ngo 1.24\n")
	writeFile(t, filepath.Join(root, ConfigFileName), "version: \"1\"\ntests:\n  enabled: true\n")
	prj, err := Open(testSession(t), root)
	if !testutils.NoError(t, err) {
		return
	}
	lines, err := runTasks(t, prj.testTasks(testSession(t)))
	testutils.NoError(t, err)
	l, ok := findLine(lines, filepath.Base(root))
	testutils.Assert(t, ok && l.mark == "☉" && strings.Contains(l.msg, "no packages"), "%+v", lines)
}

func TestVerifyTasks(t *testing.T) {
	prj := tinyProject(t, "")
	mods, err := prj.GoModules(testSession(t))
	if !testutils.NoError(t, err) {
		return
	}
	for _, m := range mods {
		// Nothing is released this run, so verify has nothing to build.
		m.NeedsRelease = false
	}
	lines, err := runTasks(t, prj.verifyTasks(testSession(t)))
	testutils.NoError(t, err)
	testutils.Equal(t, 3, len(lines), "lines: %+v", lines)
	l, ok := findLine(lines, "verify")
	testutils.Assert(t, ok && l.mark == "✓", "%+v", l)
	for _, name := range []string{"good/", "bad/"} {
		l, ok = findLine(lines, name)
		testutils.Assert(t, ok && l.mark == "☉" && strings.Contains(l.msg, "not released"), "%s: %+v", name, l)
	}
	_, ok = findLine(lines, "skipme/")
	testutils.Assert(t, !ok, "an ignored module produced a task")

	// An internal module is informational even when it is released.
	for _, m := range mods {
		m.NeedsRelease = true
		m.IsInternal = true
	}
	lines, err = runTasks(t, prj.verifyTasks(testSession(t)))
	testutils.NoError(t, err)
	l, ok = findLine(lines, "good/")
	testutils.Assert(t, ok && l.mark == "☉" && strings.Contains(l.msg, "internal"), "%+v", l)
}

// A module released this run is built and tested with go.work off.
func TestVerifyTasksReleasedModules(t *testing.T) {
	prj := tinyProject(t, "")
	mods, err := prj.GoModules(testSession(t))
	if !testutils.NoError(t, err) {
		return
	}
	for _, m := range mods {
		m.NeedsRelease = true
		m.NextReleaseTag = m.TagPrefix + "v1.2.3"
	}
	lines, err := runTasks(t, prj.verifyTasks(testSession(t)))
	testutils.Assert(t, err != nil, "a failing test must fail verify")
	testutils.Equal(t, 3, len(lines), "lines: %+v", lines)
	l, ok := findLine(lines, "good/")
	testutils.Assert(t, ok && l.mark == "✓" && strings.Contains(l.msg, "built and tested against v1.2.3"), "%+v", l)
	l, ok = findLine(lines, "bad/")
	testutils.Assert(t, ok && l.mark == "✗", "%+v", l)
}

func TestVerifyTasksDisabled(t *testing.T) {
	prj := tinyProject(t, "")
	profile, err := configProfile(t, map[string]string{"releaser.verify.enabled": "false"})
	if !testutils.NoError(t, err) {
		return
	}
	prj.SetConfig(profile)
	lines, _ := runTasks(t, prj.verifyTasks(testSession(t)))
	testutils.Equal(t, 1, len(lines), "lines: %+v", lines)
	testutils.Equal(t, taskLine{mark: "⚐", name: "verify", msg: "verify disabled"}, lines[0])
}

func TestVerifyEnv(t *testing.T) {
	t.Setenv("GOWORK", "on")
	env := verifyEnv()
	// The last entry of a key wins in an exec environment.
	last := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		last[k] = v
	}
	testutils.Equal(t, "off", last["GOWORK"])
	testutils.Equal(t, "direct", last["GOPROXY"])
	testutils.Equal(t, "off", last["GOSUMDB"])
}

func TestGradeCoverage(t *testing.T) {
	tests := []struct {
		cov   float64
		want  tr.Result
		label string
	}{
		{0, tr.Warn("coverage[ 0%      ]: no coverage"), "none"},
		{0.1, tr.Warn("coverage[ 0.10%   ]: very-low"), "very-low"},
		{24.9, tr.Warn("coverage[ 24.90%  ]: very-low"), "very-low"},
		{25, tr.Notice("coverage[ 25.00%  ]: low"), "low"},
		{49.9, tr.Notice("coverage[ 49.90%  ]: low"), "low"},
		{50, tr.Info("coverage[ 50.00%  ]: moderate"), "moderate"},
		{79.9, tr.Info("coverage[ 79.90%  ]: moderate"), "moderate"},
		{80, tr.Success("coverage[ 80.00%  ]: high"), "high"},
		{99.9, tr.Success("coverage[ 99.90%  ]: high"), "high"},
		{100, tr.Success("coverage[ 100.00% ]: full"), "full"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%v", tt.cov), func(t *testing.T) {
			testutils.Assert(t, tt.want == gradeCoverage(tt.cov), "grade of %v (%s): got %s", tt.cov, tt.label, resultString(gradeCoverage(tt.cov)))
		})
	}
}
