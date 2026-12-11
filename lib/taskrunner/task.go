// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package taskrunner

import (
	"fmt"

	"github.com/google/uuid"
)

type Action func(ex *Executor) (res Result)

type TaskID = uuid.UUID

type Task struct {
	name      string
	id        uuid.UUID
	action    Action
	dependsOn TaskID
}

func NewTask(name string, action Action) Task {
	return Task{
		name:      name,
		id:        uuid.New(),
		action:    action,
		dependsOn: uuid.Nil,
	}
}

func (t Task) DependsOn(dep TaskID) Task {
	t.dependsOn = dep
	return t
}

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
