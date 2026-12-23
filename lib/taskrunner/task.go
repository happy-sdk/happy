// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package taskrunner

import (
	"fmt"

	"github.com/google/uuid"
)

// Action is the work of a task. It receives the Executor of its task, which
// it can use to print output, tick progress and queue subtasks, and returns
// the Result of the task. A nil Action, or one that panics, yields a Failure
// result instead of crashing the process.
type Action func(ex *Executor) (res Result)

// TaskID identifies a task within a Runner. The zero value means "no task".
type TaskID = uuid.UUID

// Task is a named Action with an optional dependency on another task. Create
// one with NewTask; the zero Task is invalid and is reported as a failure.
type Task struct {
	name      string
	id        uuid.UUID
	action    Action
	dependsOn TaskID
}

// NewTask returns a Task with a fresh ID that runs action under name.
func NewTask(name string, action Action) Task {
	return Task{
		name:      name,
		id:        uuid.New(),
		action:    action,
		dependsOn: uuid.Nil,
	}
}

// DependsOn returns a copy of t that is skipped when dep failed, or when dep was
// itself skipped because its own dependency or parent failed. A dep that
// returned Skip on its own did not fail and does not block t.
func (t Task) DependsOn(dep TaskID) Task {
	t.dependsOn = dep
	return t
}

// ID returns the unique ID of the task.
func (t Task) ID() TaskID {
	return t.id
}

// runAction runs action and converts a nil action or a panic inside it into a
// Failure result, so a misbehaving task cannot kill the process while the
// terminal is under bubbletea control.
func runAction(action Action, ex *Executor) (res Result) {
	if action == nil {
		return Failure("task has no action")
	}
	defer func() {
		if r := recover(); r != nil {
			res = Failure(fmt.Sprintf("panic: %v", r))
		}
	}()
	return action(ex)
}
