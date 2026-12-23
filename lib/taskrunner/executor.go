// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package taskrunner

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"
)

// Executor is passed to an Action. It gives the action access to the running
// program and lets it print output, tick progress and queue subtasks.
//
// While Runner.Run is active os.Stdout is redirected into the runner's
// output; to write to the real terminal use Stdout, or Println to print a
// line above the progress display.
type Executor struct {
	mu       sync.RWMutex
	program  *tea.Program
	stdout   *os.File
	subtasks []Task
	taskName string
	sealed   bool // no more subtasks accepted: set for subtask executors and once runSubtasks starts
	dur      time.Duration
}

func newExecutor(taskName string, program *tea.Program, stdout *os.File) *Executor {
	return &Executor{
		program:  program,
		stdout:   stdout,
		taskName: taskName,
	}
}

// Program returns the bubbletea program that renders the run.
func (e *Executor) Program() *tea.Program {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.program
}

// Stdout returns the process's original standard output, which Run replaced
// with a pipe for the duration of the run.
func (e *Executor) Stdout() *os.File {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.stdout
}

// AddTick adds a tick to the executor which is affecting the executor's progress bar.
func (e *Executor) AddTick() {
	e.mu.RLock()
	defer e.mu.RUnlock()
	e.program.Send(addTickMsg{})
}

// Subtask queues action to run after the current task's action returns.
//
// Subtasks do not nest: the executor passed to a subtask's action is sealed,
// and so is an executor whose subtasks are already running. Calling Subtask
// on a sealed executor is a no-op: nothing is queued, the progress total is
// not changed, and the returned TaskID is the zero value (which, passed to
// SubtaskD as dependency, means "no dependency").
func (e *Executor) Subtask(name string, action Action) TaskID {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.sealed {
		return TaskID{}
	}

	e.program.Send(addSubTaskMsg{})
	task := NewTask(name, action)
	e.subtasks = append(e.subtasks, task)
	return task.id
}

// SubtaskD is like Subtask but the subtask is skipped when dep failed, or when
// dep was itself skipped because its own dependency or parent failed. A dep
// that returned Skip on its own does not block the subtask. It is a no-op on a sealed executor, see Subtask.
func (e *Executor) SubtaskD(dep TaskID, name string, action Action) TaskID {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.sealed {
		return TaskID{}
	}

	e.program.Send(addSubTaskMsg{})

	task := NewTask(name, action).DependsOn(dep)
	e.subtasks = append(e.subtasks, task)
	return task.id
}

// skipSubtasks reports every queued subtask as skipped because its parent
// failed or was skipped. The subtasks were already counted in the total by
// Subtask, so they must be reported to keep executed and total in step. The
// ids of the skipped subtasks are returned so dependants are skipped too.
func (e *Executor) skipSubtasks() (failedTasks []TaskID) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.sealed = true
	if len(e.subtasks) == 0 {
		return nil
	}

	steps := progressTaskSteps / float64(len(e.subtasks))
	for _, task := range e.subtasks {
		e.program.Send(subTaskProgressStepsMsg{steps: steps})
		res := Skip("skip").WithDesc("parent failed")
		res.id = task.id
		res.name = task.name
		res.isSubtask = true
		res.subtaskProgressTaskSteps = steps
		e.program.Send(res)
		failedTasks = append(failedTasks, task.id)
	}
	e.subtasks = nil
	return failedTasks
}

func (e *Executor) runSubtasks(trFailedTasks []TaskID) (state State, failedTasks []TaskID) {
	// The lock is held only to take the queue and seal the executor, never
	// while actions run: an action may call methods of this executor.
	e.mu.Lock()
	e.sealed = true
	subtasks := e.subtasks
	e.subtasks = nil
	program, stdout := e.program, e.stdout
	e.mu.Unlock()

	defer func() {
		program.Send(SetStatusMsg(e.taskName))
	}()

	if len(subtasks) == 0 {
		return SUCCESS, nil
	}

	state = SUCCESS

	subtaskProgressTaskSteps := progressTaskSteps / float64(len(subtasks))
	for _, task := range subtasks {
		ex := newExecutor(task.name, program, stdout)
		ex.sealed = true // subtasks do not nest
		program.Send(SetStatusMsg(task.name))
		program.Send(subTaskProgressStepsMsg{steps: subtaskProgressTaskSteps})

		if task.dependsOn != uuid.Nil &&
			(slices.Contains(trFailedTasks, task.dependsOn) ||
				slices.Contains(failedTasks, task.dependsOn)) {
			res := Skip("skip").WithDesc("dependency not satisfied")
			res.id = task.id
			res.name = task.name
			res.isSubtask = true
			res.subtaskProgressTaskSteps = subtaskProgressTaskSteps
			failedTasks = append(failedTasks, task.id)
			program.Send(res)
			if res.state > state {
				state = res.state
			}
			continue
		}

		start := time.Now()

		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			ticker := time.NewTicker(time.Second / 30)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					program.Send(addTickMsg{})
				}
			}
		}()

		res := runAction(task.action, ex)
		cancel()
		program.Send(addTickMsg{})

		res.dur = time.Since(start)
		e.mu.Lock()
		e.dur += res.dur
		e.mu.Unlock()

		res.name = task.name
		res.isSubtask = true
		res.subtaskProgressTaskSteps = subtaskProgressTaskSteps

		program.Send(res)

		if res.state > state {
			state = res.state
		}
		if res.state == FAILURE {
			failedTasks = append(failedTasks, task.id)
		}
	}

	return state, failedTasks
}

// Println prints a line through the runner's display, formatting its
// arguments like fmt.Println. Use it instead of writing to os.Stdout.
func (e *Executor) Println(a ...any) {
	builder := bytes.Buffer{}
	_, _ = fmt.Fprintln(&builder, a...)
	e.program.Send(OutputMsg(builder.String()))
}
