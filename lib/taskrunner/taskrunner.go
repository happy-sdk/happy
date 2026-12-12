// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package taskrunner

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/google/uuid"
)

var (
	Error                    = errors.New("taskrunner")
	ErrCompletedWithFailures = fmt.Errorf("%w: completed with failures", Error)
	// ErrInterrupted is returned by Run when the user quit the program before
	// all tasks completed.
	ErrInterrupted = fmt.Errorf("%w: interrupted", Error)
)

type SetStatusMsg string
type OutputMsg string

type addTickMsg struct {
}

type allTasksCompleteMsg struct {
	ExecDur time.Duration
}

type finalExitMsg struct {
	ExecDur time.Duration
}

type addSubTaskMsg struct {
}

type subTaskProgressStepsMsg struct {
	steps float64
}

var (
	doneStyle = lipgloss.NewStyle().Margin(1, 2)

	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("47"))
	successMark  = successStyle.SetString("✓")
	failStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("202"))
	failMark     = failStyle.SetString("✗")
	noticeStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("33"))
	noticeMark   = noticeStyle.SetString("⚠")
	warnStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("208"))
	warnMark     = warnStyle.SetString("⚠")
	infoStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("117"))
	infoMark     = infoStyle.SetString("☉")
	skipMark     = lipgloss.NewStyle().Foreground(lipgloss.Color("144")).SetString("⚐")

	statusMessageStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#ddc759"))

	nameStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#AAAAAA"))

	descStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#AAAAAA"))

	valueStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF"))
)

// State is the outcome class of a task, ordered from mildest to worst:
// SUCCESS, SKIPPED, INFO, NOTICE, WARNING, FAILURE.
type State uint

// The ordering here matters: executor.go/runner.go pick the "worst" outcome
// across tasks/subtasks via a plain res.state > state comparison, so SKIPPED
// must rank above SUCCESS (a skipped subtask is not a clean success) even
// though it's otherwise the mildest non-success outcome.
const (
	SUCCESS State = iota
	SKIPPED
	INFO
	NOTICE
	WARNING
	FAILURE
)

// Result is the outcome of a task: a state, a one-line message and an
// optional description. Create one with Success, Info, Notice, Warn, Failure
// or Skip. Newlines in messages and descriptions are removed.
//
// When a task queues subtasks, the task's state becomes the worst state among
// its subtasks if any of them is not SUCCESS. SKIPPED ranks above SUCCESS so
// a skipped subtask elevates its parent: it is not a clean success.
type Result struct {
	id                       uuid.UUID
	name                     string
	msg                      string
	dur                      time.Duration
	state                    State
	decription               string
	isSubtask                bool
	subtaskProgressTaskSteps float64
}

// WithDesc returns a copy of r with its description set to desc.
func (r Result) WithDesc(desc string) Result {
	r.decription = normalize(desc)
	return r
}

// Success utility function to create Result with state SUCCESS
func Success(msg string) Result {
	return Result{
		msg:   normalize(msg),
		state: SUCCESS,
	}
}

// Info utility function to create Result with state INFO
func Info(msg string) Result {
	return Result{
		msg:   normalize(msg),
		state: INFO,
	}
}

// Notice utility function to create Result with state NOTICE
func Notice(msg string) Result {
	return Result{
		msg:   normalize(msg),
		state: NOTICE,
	}
}

// Warn utility function to create Result with state WARNING
func Warn(msg string) Result {
	return Result{
		msg:   normalize(msg),
		state: WARNING,
	}
}

// Failure utility function to create Result with state FAILURE
func Failure(msg string) Result {
	return Result{
		msg:   normalize(msg),
		state: FAILURE,
	}
}

// Skip utility function to create Result with state SKIPPED
func Skip(msg string) Result {
	return Result{
		msg:   normalize(msg),
		state: SKIPPED,
	}
}

func normalize(in string) (out string) {
	return strings.ReplaceAll(in, "\n", "")
}
