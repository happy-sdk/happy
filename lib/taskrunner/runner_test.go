// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package taskrunner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestRunnerNewDefaultsName(t *testing.T) {
	tr := New("")
	testutils.Equal(t, 1, len(tr.tasks), "expected New to register one root reporter task")
	testutils.Equal(t, "taskrunner", tr.tasks[0].name, "expected default name fallback")
}

func TestRunnerNewCustomName(t *testing.T) {
	tr := New("my-runner")
	testutils.Equal(t, "my-runner", tr.tasks[0].name, "expected the given name to be used")
	testutils.Equal(t, 1, tr.model.totalTasks, "expected model.totalTasks to count the root task")
}

func TestRunnerAddTaskTracksLongestName(t *testing.T) {
	tr := New("root")
	before := tr.model.totalTasks
	id := tr.Add("a-longer-task-name", func(ex *Executor) (res Result) { return Success("ok") })

	testutils.NotEqual(t, uuid.Nil, id, "expected a non-nil task id")
	testutils.Equal(t, before+1, tr.model.totalTasks, "expected totalTasks to increment")
	testutils.Equal(t, len("a-longer-task-name"), tr.model.longestTaskNameLength, "expected longestTaskNameLength to track the longer name")

	tr.Add("x", func(ex *Executor) (res Result) { return Success("ok") })
	testutils.Equal(t, len("a-longer-task-name"), tr.model.longestTaskNameLength, "a shorter task name must not shrink longestTaskNameLength")
}

func TestRunnerAddD(t *testing.T) {
	tr := New("root")
	dep := tr.Add("first", func(ex *Executor) (res Result) { return Success("ok") })
	second := tr.AddD(dep, "second", func(ex *Executor) (res Result) { return Success("ok") })

	testutils.NotEqual(t, uuid.Nil, second, "expected a non-nil task id")
	last := tr.tasks[len(tr.tasks)-1]
	testutils.Equal(t, dep, last.dependsOn, "expected AddD to record the dependency")
}

// newTestRunnerProgram wires a Runner's program to a real (headless)
// bubbletea program without going through Run()'s stdout-piping machinery,
// so executeTasks/captureOutput can be exercised directly and
// deterministically.
func newRunnerWithHeadlessProgram(t *testing.T, tr *Runner, drive func(p *tea.Program)) model {
	t.Helper()
	return runHeadless(t, *tr.model, func(p *tea.Program) {
		tr.program = p
		drive(p)
	})
}

func TestRunnerExecuteTasksAllSucceed(t *testing.T) {
	tr := New("root")
	tr.Add("task1", func(ex *Executor) (res Result) { return Success("ok") })
	tr.Add("task2", func(ex *Executor) (res Result) { return Success("ok") })

	final := newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) {
		tr.executeTasks(os.Stdout)
	})

	testutils.Equal(t, 0, final.failures, "expected no failures")
	testutils.Equal(t, 0, len(tr.failedTasks), "expected no failed task ids recorded")
}

func TestRunnerExecuteTasksSkipsDependentOnFailure(t *testing.T) {
	tr := New("root")
	failID := tr.Add("fails", func(ex *Executor) (res Result) { return Failure("boom") })
	var ranDependent bool
	tr.AddD(failID, "dependent", func(ex *Executor) (res Result) {
		ranDependent = true
		return Success("should not run")
	})

	final := newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) {
		tr.executeTasks(os.Stdout)
	})

	testutils.Assert(t, !ranDependent, "expected the dependent task's action never to run")
	testutils.Assert(t, final.failures >= 1, "expected at least one recorded failure")
	testutils.Assert(t, final.skipped >= 1, "expected the dependent task to be recorded as skipped")
	testutils.Equal(t, 2, len(tr.failedTasks), "expected both the failing and the skipped task ids recorded")
}

func TestRunnerExecuteTasksInvalidTaskID(t *testing.T) {
	tr := New("root")
	// Task{} is unreachable through the public API (NewTask always sets a
	// real uuid), but tr.tasks is a plain slice in this same package, so
	// this exercises executeTasks' defensive "invalid task id" branch
	// directly.
	tr.tasks = append(tr.tasks, Task{name: "broken"})

	final := newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) {
		tr.executeTasks(os.Stdout)
	})

	testutils.Assert(t, final.failures >= 1, "expected the invalid task to be recorded as a failure")
}

func TestRunnerExecuteTasksAggregatesSubtaskFailure(t *testing.T) {
	tr := New("root")
	tr.Add("parent", func(ex *Executor) (res Result) {
		ex.Subtask("child", func(ex *Executor) (res Result) { return Failure("child failed") })
		return Success("parent ok")
	})

	final := newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) {
		tr.executeTasks(os.Stdout)
	})

	testutils.Assert(t, final.failures >= 1, "expected the subtask failure to be reflected")
	// executeTasks records both the failing subtask's own id (via
	// runSubtasks' returned failedTasks) and the parent task's id (since
	// sstate == FAILURE), so both end up in tr.failedTasks.
	testutils.Equal(t, 2, len(tr.failedTasks), "expected both the subtask's and the parent task's ids recorded")
}

// TestRunnerExecuteTasksAllSubtasksSkippedElevatesParent is the end-to-end
// version of the runSubtasks fix: a parent task that itself runs fine but
// whose only subtask never actually runs (because that subtask depends on
// an unrelated, already-failed earlier task) must have its own result
// elevated to SKIPPED - not silently reported as if it were a plain success.
func TestRunnerExecuteTasksAllSubtasksSkippedElevatesParent(t *testing.T) {
	tr := New("root")
	failID := tr.Add("fails", func(ex *Executor) (res Result) { return Failure("boom") })
	tr.Add("parent", func(ex *Executor) (res Result) {
		ex.SubtaskD(failID, "child", func(ex *Executor) (res Result) {
			return Success("should not run")
		})
		return Success("parent ok")
	})

	final := newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) {
		tr.executeTasks(os.Stdout)
	})

	testutils.Assert(t, final.skipped >= 1, "expected the parent's result to be elevated to SKIPPED")
}

func TestRunnerExecuteTasksTicksDuringSlowAction(t *testing.T) {
	tr := New("root")
	tr.Add("slow", func(ex *Executor) (res Result) {
		// Long enough for executeTasks' 1/5s ticker to fire at least once
		// before the action returns and cancels it.
		time.Sleep(250 * time.Millisecond)
		return Success("ok")
	})

	final := newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) {
		tr.executeTasks(os.Stdout)
	})
	testutils.Assert(t, final.progressCompletedSteps > 0, "expected at least one tick to have been processed")
}

// recorderModel is a minimal tea.Model that just records every message it
// receives, for tests that need to inspect exact message content (e.g.
// captureOutput's line-splitting) rather than the real model's derived
// counters.
type recorderModel struct {
	mu *recorderState
}

type recorderState struct {
	messages []tea.Msg
}

func newRecorderModel() (*recorderModel, *recorderState) {
	st := &recorderState{}
	return &recorderModel{mu: st}, st
}

func (m *recorderModel) Init() tea.Cmd { return nil }
func (m *recorderModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.mu.messages = append(m.mu.messages, msg)
	if km, ok := msg.(tea.KeyMsg); ok && km.String() == "q" {
		return m, tea.Quit
	}
	return m, nil
}
func (m *recorderModel) View() tea.View { return tea.NewView("") }

func TestRunnerCaptureOutputSplitsAndTrimsLines(t *testing.T) {
	rec, st := newRecorderModel()
	p := tea.NewProgram(rec, tea.WithInput(nil), tea.WithoutRenderer())

	pr, pw, err := os.Pipe()
	testutils.NoError(t, err)

	tr := &Runner{}
	ctx, cancel := context.WithCancel(context.Background())
	tr.ctx = ctx
	tr.program = p

	done := make(chan tea.Model, 1)
	go func() {
		fm, err := p.Run()
		testutils.NoError(t, err)
		done <- fm
	}()

	go tr.captureOutput(pr)

	_, err = pw.WriteString("first line  \nsecond line\n\nthird\n")
	testutils.NoError(t, err)
	testutils.NoError(t, pw.Close())

	// Give captureOutput a moment to drain, then stop it via ctx (belt and
	// braces alongside the pipe EOF, which alone already makes Scan return
	// false) and quit the program.
	time.Sleep(50 * time.Millisecond)
	cancel()
	p.Send(tea.KeyPressMsg{Text: "q", Code: 'q'})
	<-done
	_ = pr.Close()

	var got []string
	for _, msg := range st.messages {
		if om, ok := msg.(OutputMsg); ok {
			got = append(got, strings.TrimPrefix(string(om), "\r"))
		}
	}
	testutils.Equal(t, 3, len(got), "expected 3 non-empty output lines, got %v", got)
	if len(got) == 3 {
		testutils.Equal(t, "first line", got[0], "expected trailing spaces trimmed")
		testutils.Equal(t, "second line", got[1], "unexpected line")
		testutils.Equal(t, "third", got[2], "expected the blank line to be dropped")
	}
}

func TestRunnerCaptureOutputStopsOnContextDone(t *testing.T) {
	rec, _ := newRecorderModel()
	p := tea.NewProgram(rec, tea.WithInput(nil), tea.WithoutRenderer())

	pr, pw, err := os.Pipe()
	testutils.NoError(t, err)
	defer func() { _ = pw.Close() }()
	defer func() { _ = pr.Close() }()

	tr := &Runner{}
	ctx, cancel := context.WithCancel(context.Background())
	tr.ctx = ctx
	tr.program = p

	done := make(chan tea.Model, 1)
	go func() {
		fm, err := p.Run()
		testutils.NoError(t, err)
		done <- fm
	}()

	captureDone := make(chan struct{})
	go func() {
		tr.captureOutput(pr)
		close(captureDone)
	}()

	cancel()
	select {
	case <-captureDone:
	case <-time.After(2 * time.Second):
		t.Fatal("captureOutput did not stop after ctx cancellation")
	}

	p.Send(tea.KeyPressMsg{Text: "q", Code: 'q'})
	<-done
}

// withHeadlessNewProgram makes Run() build its *tea.Program headlessly (no
// real controlling terminal, which most CI/sandboxed test environments
// don't have) for the duration of the test.
func withHeadlessNewProgram(t *testing.T) {
	t.Helper()
	old := newProgram
	newProgram = func(m tea.Model, opts ...tea.ProgramOption) *tea.Program {
		opts = append(opts, tea.WithInput(nil), tea.WithoutRenderer())
		return old(m, opts...)
	}
	t.Cleanup(func() { newProgram = old })
}

func TestRunnerRunAllSucceed(t *testing.T) {
	withHeadlessNewProgram(t)
	tr := New("root")
	tr.Add("task", func(ex *Executor) (res Result) { return Success("ok") })

	err := tr.Run()
	testutils.NoError(t, err)
}

func TestRunnerRunReportsFailures(t *testing.T) {
	withHeadlessNewProgram(t)
	tr := New("root")
	tr.Add("task", func(ex *Executor) (res Result) { return Failure("boom") })

	err := tr.Run()
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, ErrCompletedWithFailures), "expected ErrCompletedWithFailures")
}

// quitsImmediatelyModel is a tea.Model unrelated to this package's model
// type, used to exercise Run()'s "unexpected model type" defensive branch:
// tr.program.Run() legitimately returns whatever model the *tea.Program
// was actually constructed with, so substituting a different one via
// newProgram is enough to trigger it without needing production changes.
type quitsImmediatelyModel struct{}

func (quitsImmediatelyModel) Init() tea.Cmd                         { return tea.Quit }
func (m quitsImmediatelyModel) Update(tea.Msg) (tea.Model, tea.Cmd) { return m, tea.Quit }
func (quitsImmediatelyModel) View() tea.View                        { return tea.NewView("") }

func TestRunnerRunUnexpectedModelType(t *testing.T) {
	old := newProgram
	newProgram = func(m tea.Model, opts ...tea.ProgramOption) *tea.Program {
		opts = append(opts, tea.WithInput(nil), tea.WithoutRenderer())
		return old(quitsImmediatelyModel{}, opts...)
	}
	t.Cleanup(func() { newProgram = old })

	tr := New("root")
	tr.Add("task", func(ex *Executor) (res Result) { return Success("ok") })

	err := tr.Run()
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, Error), "expected the base taskrunner Error to be wrapped")
}

// brokenReader always fails, used to make the real *tea.Program's Run()
// return a genuine (non-model-related) error deterministically.
type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errors.New("broken read") }

func TestRunnerRunProgramError(t *testing.T) {
	old := newProgram
	newProgram = func(m tea.Model, opts ...tea.ProgramOption) *tea.Program {
		opts = append(opts, tea.WithInput(brokenReader{}), tea.WithoutRenderer())
		return old(m, opts...)
	}
	t.Cleanup(func() { newProgram = old })

	tr := New("root")
	tr.Add("task", func(ex *Executor) (res Result) { return Success("ok") })

	err := tr.Run()
	testutils.Error(t, err)
	testutils.Assert(t, !errors.Is(err, Error), "expected a raw bubbletea error, not one of taskrunner's own")
}

func TestRunnerRunPipeError(t *testing.T) {
	old := newPipe
	wantErr := errors.New("pipe failure")
	newPipe = func() (*os.File, *os.File, error) { return nil, nil, wantErr }
	t.Cleanup(func() { newPipe = old })

	tr := New("root")
	err := tr.Run()
	testutils.Assert(t, errors.Is(err, wantErr), "expected the pipe error to be returned as-is")
}

func TestRunnerRunLogsPipeCloseError(t *testing.T) {
	withHeadlessNewProgram(t)

	old := newPipe
	newPipe = func() (*os.File, *os.File, error) {
		pr, pw, err := old()
		if err != nil {
			return pr, pw, err
		}
		// Close both ends up front so Run()'s own deferred Close() calls
		// hit "file already closed", exercising both error-logging branches.
		_ = pw.Close()
		_ = pr.Close()
		return pr, pw, nil
	}
	t.Cleanup(func() { newPipe = old })

	tr := New("root")
	tr.Add("task", func(ex *Executor) (res Result) { return Success("ok") })

	// Only asserting this doesn't panic/hang: the double-close is logged via
	// slog, not returned as an error, so Run()'s own return value here isn't
	// the point of this test.
	_ = tr.Run()
}

func TestRunnerRunLongOutputLine(t *testing.T) {
	old := newProgram
	var mu sync.Mutex
	var outs []string
	newProgram = func(m tea.Model, opts ...tea.ProgramOption) *tea.Program {
		opts = append(opts, tea.WithInput(nil), tea.WithoutRenderer(),
			tea.WithFilter(func(_ tea.Model, msg tea.Msg) tea.Msg {
				if om, ok := msg.(OutputMsg); ok {
					mu.Lock()
					outs = append(outs, string(om))
					mu.Unlock()
				}
				return msg
			}))
		return old(m, opts...)
	}
	t.Cleanup(func() { newProgram = old })

	long := strings.Repeat("a", 200000)
	tr := New("root")
	tr.Add("task", func(ex *Executor) (res Result) {
		fmt.Println(long)
		fmt.Println("after")
		return Success("ok")
	})

	errc := make(chan error, 1)
	go func() { errc <- tr.Run() }()
	select {
	case err := <-errc:
		testutils.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Run hung on a very long output line")
	}

	mu.Lock()
	defer mu.Unlock()
	var gotLong, gotAfter bool
	for _, o := range outs {
		gotLong = gotLong || o == "\r"+long
		gotAfter = gotAfter || o == "\rafter"
	}
	testutils.Assert(t, gotLong, "expected long line to be forwarded")
	testutils.Assert(t, gotAfter, "expected later line to be forwarded")
}

func TestProgramOptionsFallback(t *testing.T) {
	// Each option is opaque, so assert on the count: FPS always, plus one per
	// missing terminal.
	for _, tc := range []struct {
		name        string
		in, out     bool
		wantOptions int
	}{
		{"tty both", true, true, 1},
		{"no input tty", false, true, 2},
		{"no output tty", true, false, 2},
		{"neither", false, false, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testutils.Equal(t, tc.wantOptions, len(programOptions(tc.in, tc.out)))
		})
	}
}

// TestRunWithoutTTY runs the real tea.NewProgram (no newProgram hook) with
// the environment probes reporting no terminal.
func TestRunWithoutTTY(t *testing.T) {
	oldIn, oldTerm := hasInputTTY, isTerminal
	hasInputTTY = func() bool { return false }
	isTerminal = func(*os.File) bool { return false }
	t.Cleanup(func() { hasInputTTY, isTerminal = oldIn, oldTerm })

	tr := New("root")
	tr.Add("task", func(ex *Executor) (res Result) { return Success("ok") })
	testutils.NoError(t, tr.Run())
}

func TestRunnerRunInterrupted(t *testing.T) {
	withHeadlessNewProgram(t)
	tr := New("root")
	var laterRan atomic.Bool
	tr.Add("slow", func(ex *Executor) (res Result) {
		ex.program.Send(tea.KeyPressMsg{Code: 'q', Text: "q"})
		time.Sleep(300 * time.Millisecond)
		return Success("ok")
	})
	tr.Add("later", func(ex *Executor) (res Result) {
		laterRan.Store(true)
		return Success("ok")
	})

	err := tr.Run()
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, ErrInterrupted), "expected ErrInterrupted, got %v", err)
	time.Sleep(500 * time.Millisecond)
	testutils.Assert(t, !laterRan.Load(), "task started after the run was interrupted")
}

func TestRunnerRunWaitsForInFlightAction(t *testing.T) {
	withHeadlessNewProgram(t)
	tr := New("root")
	var finished atomic.Bool
	tr.Add("slow", func(ex *Executor) (res Result) {
		ex.program.Send(tea.KeyPressMsg{Code: 'q', Text: "q"})
		time.Sleep(300 * time.Millisecond)
		finished.Store(true)
		return Success("ok")
	})

	err := tr.Run()
	testutils.Assert(t, errors.Is(err, ErrInterrupted), "expected ErrInterrupted, got %v", err)
	testutils.Assert(t, finished.Load(), "Run returned while the action was still running")

	// A second Run right after must not race with the first one.
	err = tr.Run()
	testutils.Assert(t, errors.Is(err, ErrInterrupted), "expected ErrInterrupted, got %v", err)
}

func TestRunnerSkipsSubtasksOfFailedOrSkippedParent(t *testing.T) {
	for name, tc := range map[string]struct {
		parent  func() Result
		skipped int
	}{
		"failure": {func() Result { return Failure("x") }, 2},
		"skip":    {func() Result { return Skip("x") }, 3},
	} {
		parent := tc.parent
		t.Run(name, func(t *testing.T) {
			var ran bool
			tr := New("root")
			tr.Add("p", func(ex *Executor) Result {
				ex.Subtask("s1", func(*Executor) Result { ran = true; return Success("ok") })
				ex.Subtask("s2", func(*Executor) Result { ran = true; return Success("ok") })
				return parent()
			})
			final := runHeadless(t, *tr.model, func(p *tea.Program) {
				tr.program = p
				tr.model.progressTotalSteps = float64(tr.model.totalTasks) * progressTaskSteps
				tr.executeTasks(os.Stdout)
			})
			testutils.Assert(t, !ran, "subtasks of a failed parent must not run")
			testutils.Equal(t, 4, final.totalTasks, "expected root, parent and two subtasks in total")
			testutils.Equal(t, final.totalTasks, final.executedTasks, "expected every counted task to be reported")
			testutils.Equal(t, tc.skipped, final.skipped, "expected both subtasks reported as skipped")
		})
	}
}

// TestRunWithoutTTYPrintsOutput checks that, with stdout a plain file, Run
// writes result lines, task output and the final report to it.
func TestRunWithoutTTYPrintsOutput(t *testing.T) {
	oldIn, oldTerm := hasInputTTY, isTerminal
	hasInputTTY = func() bool { return false }
	isTerminal = func(*os.File) bool { return false }
	t.Cleanup(func() { hasInputTTY, isTerminal = oldIn, oldTerm })

	f, err := os.CreateTemp(t.TempDir(), "stdout")
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(func() { _ = f.Close() })
	oldStdout := os.Stdout
	os.Stdout = f
	t.Cleanup(func() { os.Stdout = oldStdout })

	tr := New("root")
	tr.Add("a", func(ex *Executor) (res Result) {
		ex.Println("hello")
		fmt.Println("world")
		return Success("fine")
	})
	tr.Add("b", func(ex *Executor) (res Result) { return Failure("bad") })
	runErr := tr.Run()
	os.Stdout = oldStdout

	testutils.Error(t, runErr)
	testutils.Assert(t, errors.Is(runErr, ErrCompletedWithFailures), "got %v", runErr)

	data, err := os.ReadFile(f.Name())
	if !testutils.NoError(t, err) {
		return
	}
	out := string(data)
	for _, want := range []string{"root", "a", "b", "fine", "bad", "hello", "world", "FAILURES", "= 1"} {
		testutils.Assert(t, strings.Contains(out, want), "output lacks %q:\n%s", want, out)
	}
	testutils.Assert(t, !strings.Contains(out, "\x1b"), "output has ANSI sequences:\n%q", out)
}

// syncBuffer is a strings.Builder safe for the program goroutine to write
// while the test goroutine reads after the program has quit.
type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestRunnerSkipDescriptionWhenDependencyFailed(t *testing.T) {
	tr := New("root")
	out := &syncBuffer{}
	tr.model.plain = out
	failID := tr.Add("fails", func(ex *Executor) (res Result) { return Failure("boom") })
	tr.AddD(failID, "dependent", func(ex *Executor) (res Result) { return Success("should not run") })

	newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) {
		tr.executeTasks(os.Stdout)
	})

	got := out.String()
	testutils.Assert(t, strings.Contains(got, "dependency not satisfied"),
		"expected skipped task to be described as 'dependency not satisfied', got: %q", got)
}

func TestRunnerSubtaskSkipDescriptionWhenDependencyFailed(t *testing.T) {
	tr := New("root")
	out := &syncBuffer{}
	tr.model.plain = out
	failID := tr.Add("fails", func(ex *Executor) (res Result) { return Failure("boom") })
	tr.Add("parent", func(ex *Executor) (res Result) {
		ex.SubtaskD(failID, "child", func(ex *Executor) (res Result) {
			return Success("should not run")
		})
		return Success("parent ok")
	})

	newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) {
		tr.executeTasks(os.Stdout)
	})

	got := out.String()
	var found bool
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "child") && strings.Contains(line, "dependency not satisfied") {
			found = true
		}
	}
	testutils.Assert(t, found, "expected skipped subtask to be described as 'dependency not satisfied', got: %q", got)
}

func TestRunnerParentKeepsWorseOwnState(t *testing.T) {
	tests := []struct {
		name                   string
		parent, child          func(string) Result
		warnings, skips, infos int
	}{
		{"warn parent, skipped child", Warn, Skip, 1, 1, 0},
		{"warn parent, info child", Warn, Info, 1, 0, 1},
		{"notice parent, info child", Notice, Info, 0, 0, 1},
		{"success parent, skipped child", Success, Skip, 0, 2, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tr := New("root")
			tr.Add("parent", func(ex *Executor) Result {
				ex.Subtask("child", func(ex *Executor) Result { return tc.child("c") })
				return tc.parent("p")
			})
			final := newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) {
				tr.executeTasks(os.Stdout)
			})
			testutils.Equal(t, tc.warnings, final.warnings, "warnings")
			testutils.Equal(t, tc.skips, final.skipped, "skipped")
			testutils.Equal(t, tc.infos, final.infos, "infos")
		})
	}
}

func TestRunnerExecuteTasksTwiceForgetsEarlierFailures(t *testing.T) {
	tr := New("root")
	calls := 0
	flaky := tr.Add("flaky", func(ex *Executor) (res Result) {
		calls++
		if calls == 1 {
			return Failure("first time")
		}
		return Success("ok")
	})
	depRuns := 0
	tr.AddD(flaky, "dep", func(ex *Executor) (res Result) {
		depRuns++
		return Success("ok")
	})

	newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) { tr.executeTasks(os.Stdout) })
	testutils.Equal(t, 0, depRuns, "dependant must be skipped after the first failure")
	testutils.Equal(t, 2, len(tr.failedTasks), "expected failing and skipped ids after the first pass")

	newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) { tr.executeTasks(os.Stdout) })
	testutils.Equal(t, 1, depRuns, "dependant must run once its dependency succeeds")
	testutils.Equal(t, 0, len(tr.failedTasks), "failures of an earlier run must not carry over")
}

func TestRunnerExecuteTasksTwiceDoesNotSumDurations(t *testing.T) {
	tr := New("root")
	tr.Add("task", func(ex *Executor) (res Result) { return Success("ok") })

	// Pretend an earlier run took an hour; a new run must not add to it.
	tr.dur = time.Hour
	newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) { tr.executeTasks(os.Stdout) })
	testutils.Assert(t, tr.dur > 0 && tr.dur < time.Hour, "duration of an earlier run must not carry over, got %s", tr.dur)
}

func TestRunnerTasksAfterASkippedSubtaskStillRun(t *testing.T) {
	tr := New("root")
	out := &syncBuffer{}
	tr.model.plain = out
	parent := tr.Add("parent", func(ex *Executor) (res Result) {
		ex.Subtask("nothing to commit", func(ex *Executor) (res Result) { return Skip("clean") })
		return Success("parent ok")
	})
	tr.AddD(parent, "after", func(ex *Executor) (res Result) { return Success("ran") })

	newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) {
		tr.executeTasks(os.Stdout)
	})

	got := out.String()
	testutils.Assert(t, !strings.Contains(got, "dependency not satisfied"),
		"a task that skipped itself must not block what follows, got: %q", got)
	testutils.Assert(t, strings.Contains(got, "ran"), "expected the dependent task to run, got: %q", got)
}

func TestRunnerSelfSkipDoesNotBlockDependent(t *testing.T) {
	tr := New("root")
	skipID := tr.Add("self-skips", func(ex *Executor) (res Result) { return Skip("nothing to do") })
	var ran bool
	tr.AddD(skipID, "dependent", func(ex *Executor) (res Result) {
		ran = true
		return Success("ok")
	})

	newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) {
		tr.executeTasks(os.Stdout)
	})

	testutils.Assert(t, ran, "expected the dependent of a self-skipped task to run")
	testutils.Equal(t, 0, len(tr.failedTasks), "expected a self-skip not to be recorded as failed")
}

func TestRunnerSkipByFailedDependencyChains(t *testing.T) {
	tr := New("root")
	failID := tr.Add("fails", func(ex *Executor) (res Result) { return Failure("boom") })
	var ranB, ranC bool
	b := tr.AddD(failID, "b", func(ex *Executor) (res Result) {
		ranB = true
		return Success("ok")
	})
	tr.AddD(b, "c", func(ex *Executor) (res Result) {
		ranC = true
		return Success("ok")
	})

	newRunnerWithHeadlessProgram(t, tr, func(p *tea.Program) {
		tr.executeTasks(os.Stdout)
	})

	testutils.Assert(t, !ranB, "expected b to be skipped")
	testutils.Assert(t, !ranC, "expected c to be skipped because b was skipped by a failed dependency")
	testutils.Equal(t, 3, len(tr.failedTasks), "expected the failure and both skipped tasks recorded")
}
