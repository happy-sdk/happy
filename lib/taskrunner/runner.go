// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package taskrunner

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xterm "github.com/charmbracelet/x/term"
	"github.com/google/uuid"
)

const (
	progressTaskSteps float64 = 100.0
)

// newProgram is an indirection point so tests can substitute a headless
// program (no real controlling terminal, which most CI/sandboxed test
// environments simply don't have) instead of the real tea.NewProgram.
var newProgram = func(m tea.Model, opts ...tea.ProgramOption) *tea.Program {
	return tea.NewProgram(m, opts...)
}

// newPipe is an indirection point so tests can inject a Pipe failure (os.Pipe
// itself essentially never fails in practice - it'd take fd exhaustion) or a
// pipe whose Close returns an error, deterministically instead of needing to
// provoke either for real.
var newPipe = os.Pipe

// isTerminal reports whether f is a terminal. It is a variable so tests can
// control the environment probe.
var isTerminal = func(f *os.File) bool {
	return f != nil && xterm.IsTerminal(f.Fd())
}

// hasInputTTY reports whether bubbletea can read keyboard input: stdin is a
// terminal, or a controlling terminal (/dev/tty) can be opened.
var hasInputTTY = func() bool {
	if isTerminal(os.Stdin) {
		return true
	}
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

// programOptions returns the bubbletea options for the given environment.
// Without an input terminal it disables input (instead of failing to open
// /dev/tty), and without an output terminal it disables the renderer, so the
// runner works in CI, containers, pipes and cron.
func programOptions(inputTTY, outputTTY bool) []tea.ProgramOption {
	opts := []tea.ProgramOption{tea.WithFPS(120)}
	if !inputTTY {
		opts = append(opts, tea.WithInput(nil))
	}
	if !outputTTY {
		opts = append(opts, tea.WithoutRenderer())
	}
	return opts
}

// Runner runs tasks one after another, in the order they were added, and
// shows their progress. Create one with New.
type Runner struct {
	tasks         []Task
	mu            sync.Mutex
	model         *model
	program       *tea.Program
	capturedLines []string
	failedTasks   []TaskID
	ctx           context.Context
	dur           time.Duration
}

// New returns a Runner. An empty name defaults to "taskrunner". New always
// adds a root task named name, which runs first and reports the number of
// root tasks.
func New(name string) *Runner {
	if name == "" {
		name = "taskrunner"
	}
	// Initialize model
	s := spinner.New(
		spinner.WithSpinner(spinner.Points),
	)
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffed56"))
	p := progress.New(
		progress.WithColors(lipgloss.Color("#ff9800"), lipgloss.Color("#4caf50")),
		progress.WithScaled(true),
		progress.WithWidth(50),
		progress.WithFillCharacters('▰', '▱'),
		progress.WithSpringOptions(120.0, 1.0),
		progress.WithoutPercentage(),
	)

	tr := &Runner{
		tasks:         make([]Task, 0),
		capturedLines: make([]string, 0),
		model: &model{
			spinner:  s,
			progress: p,
		},
	}

	tr.Add(name, func(ex *Executor) (res Result) {
		return Success(fmt.Sprintf("running %d root tasks", len(tr.tasks)))
	})

	return tr
}

// AddTask adds a task to runner.
func (tr *Runner) AddTask(task Task) TaskID {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	tr.tasks = append(tr.tasks, task)
	tr.model.totalTasks++
	if len(task.name) > tr.model.longestTaskNameLength {
		tr.model.longestTaskNameLength = len(task.name)
	}
	return task.id
}

// Add adds a task without any dependencies. A task that returns Skip does not
// block tasks added with AddD that depend on it.
func (tr *Runner) Add(name string, action Action) TaskID {
	task := NewTask(name, action)
	tr.AddTask(task)
	return task.id
}

// AddD adds a task with a dependency on other task. The task is skipped when dep
// failed, or was itself skipped because its own dependency failed. A dep that
// returned Skip on its own does not block it.
func (tr *Runner) AddD(dep TaskID, name string, action Action) TaskID {
	task := NewTask(name, action).DependsOn(dep)
	tr.AddTask(task)
	return task.id
}

// Run executes all tasks and blocks until they complete or the user quits.
// When the user quits, no further task is started, but an action already
// running cannot be cancelled: Run waits for it to return before it does.
//
// While Run is active os.Stdout is redirected: lines written to it are shown
// above the progress display. Use Executor.Stdout or Executor.Println inside
// actions. Run works without a TTY: without an input terminal keyboard input
// is disabled, and without an output terminal the progress renderer is off.
//
// A task whose action is nil or panics gets a Failure result. Run returns an
// error wrapping ErrCompletedWithFailures if any task failed, ErrInterrupted
// if the user quit early, and nil otherwise.
//
// Run may be called again: every call runs all tasks anew, and failures and
// durations of earlier calls are not carried over.
func (tr *Runner) Run() error {
	ctx, done := context.WithCancel(context.Background())
	tr.ctx = ctx
	defer done()

	// Create pipe to capture stdout
	pr, pw, err := newPipe()
	if err != nil {
		return err
	}

	originalStdout := os.Stdout

	// Start bubbletea program
	tr.model.progressTotalSteps = float64(tr.model.totalTasks) * progressTaskSteps

	outputTTY := isTerminal(originalStdout)
	if !outputTTY {
		// Without a renderer bubbletea drops tea.Println: print directly.
		tr.model.plain = originalStdout
	}
	tr.program = newProgram(tr.model, programOptions(hasInputTTY(), outputTTY)...)

	// Start output capture goroutine
	os.Stdout = pw
	defer func() {
		// Restore stdout and clean up
		os.Stdout = originalStdout
		if err := pw.Close(); err != nil {
			slog.Error("error closing pipe writer", slog.String("err", err.Error()))
		}
		if err := pr.Close(); err != nil {
			slog.Error("error closing pipe reader", slog.String("err", err.Error()))
		}
	}()

	go tr.captureOutput(pr)

	// Start task execution goroutine
	executed := make(chan struct{})
	go func() {
		defer close(executed)
		tr.executeTasks(originalStdout)
	}()

	// Run the program
	fm, err := tr.program.Run()

	// The program has quit, normally or not. An action cannot be cancelled:
	// stop starting new tasks and wait for the one in flight, so nothing
	// runs after Run returns.
	done()
	// captureOutput stops reading on done: keep draining the pipe so an
	// action that is still writing cannot block on a full pipe.
	go func() { _, _ = io.Copy(io.Discard, pr) }()
	<-executed

	if err != nil {
		return err
	}

	fmTyped, ok := fm.(model)
	if !ok {
		return fmt.Errorf("%w: unexpected model type", Error)
	}

	if !fmTyped.finished {
		return ErrInterrupted
	}

	if fmTyped.failures > 0 {
		return fmt.Errorf("%w: failed tasks: %d/%d", ErrCompletedWithFailures, fmTyped.failures, fmTyped.totalTasks)
	}
	return nil
}

func (tr *Runner) captureOutput(pr *os.File) {
	// bufio.Reader has no line length limit (unlike bufio.Scanner), so a long
	// line can never stop us from draining the pipe and block the writer.
	reader := bufio.NewReader(pr)
	for {
		select {
		case <-tr.ctx.Done():
			return
		default:
		}
		text, err := reader.ReadString('\n')
		output := strings.TrimRight(text, " \r\n")
		if output != "" {
			for line := range strings.SplitSeq(output, "\n") {
				line := strings.TrimRight(line, " ")
				if line != "" {
					tr.program.Send(OutputMsg("\r" + line))
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func (tr *Runner) executeTasks(originalStdout *os.File) {
	// A Runner may run more than once: forget the previous run's results.
	tr.failedTasks = nil
	tr.dur = 0
	if tr.ctx == nil {
		tr.ctx = context.Background()
	}
	for _, task := range tr.tasks {
		if tr.ctx.Err() != nil {
			return
		}
		e := newExecutor(task.name, tr.program, originalStdout)
		if task.id == uuid.Nil {
			res := Failure("invalid task id")
			res.name = task.name
			tr.program.Send(res)
			continue
		}
		tr.program.Send(SetStatusMsg(task.name))
		if task.dependsOn != uuid.Nil && slices.Contains(tr.failedTasks, task.dependsOn) {
			res := Skip("skip").WithDesc("dependency not satisfied")
			res.id = task.id
			res.name = task.name

			tr.failedTasks = append(tr.failedTasks, task.id)
			tr.program.Send(res)
			continue
		}

		e.program.Send(addTickMsg{})
		start := time.Now()

		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			ticker := time.NewTicker(time.Second / 5)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					e.program.Send(addTickMsg{})
				}
			}
		}()

		res := runAction(task.action, e)
		cancel()
		tr.program.Send(addTickMsg{})

		res.dur = time.Since(start)
		tr.dur += res.dur

		res.id = task.id
		res.name = task.name
		if res.state == FAILURE || res.state == SKIPPED {
			// A task that chose to skip itself ("nothing to commit") did not
			// fail: the tasks after it still run. Only a failure blocks them.
			if res.state == FAILURE {
				tr.failedTasks = append(tr.failedTasks, task.id)
			}
			tr.failedTasks = append(tr.failedTasks, e.skipSubtasks()...)
			tr.program.Send(res)
			continue
		}

		sstate, failedTasks := e.runSubtasks(tr.failedTasks)
		tr.dur += e.dur

		res.dur += e.dur
		tr.failedTasks = append(tr.failedTasks, failedTasks...)
		if sstate == FAILURE {
			tr.failedTasks = append(tr.failedTasks, task.id)
		}
		if sstate > res.state {
			res.state = sstate
		}

		tr.program.Send(res)
	}

	if tr.ctx.Err() != nil {
		return
	}
	// Send all tasks complete message
	tr.program.Send(allTasksCompleteMsg{
		ExecDur: tr.dur,
	})
}
