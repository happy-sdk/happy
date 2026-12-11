// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package taskrunner

import (
	"errors"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestRunnerRecoversBadActions(t *testing.T) {
	ok := func(ex *Executor) (res Result) { return Success("ok") }
	boom := func(ex *Executor) (res Result) { panic("boom") }

	// Subtask failures are counted twice: the subtask itself and its parent,
	// which takes on the failed state.
	tests := []struct {
		name  string
		want  string
		build func(tr *Runner, ran *bool)
	}{
		{"root nil action", "failed tasks: 1/", func(tr *Runner, ran *bool) {
			id := tr.Add("bad", nil)
			tr.AddD(id, "dependent", func(ex *Executor) (res Result) { *ran = true; return Success("ok") })
			tr.Add("after", ok)
		}},
		{"root panicking action", "failed tasks: 1/", func(tr *Runner, ran *bool) {
			id := tr.Add("bad", boom)
			tr.AddD(id, "dependent", func(ex *Executor) (res Result) { *ran = true; return Success("ok") })
			tr.Add("after", ok)
		}},
		{"subtask nil action", "failed tasks: 2/", func(tr *Runner, ran *bool) {
			tr.Add("parent", func(ex *Executor) (res Result) {
				id := ex.Subtask("bad", nil)
				ex.SubtaskD(id, "dependent", func(ex *Executor) (res Result) { *ran = true; return Success("ok") })
				return Success("ok")
			})
			tr.Add("after", ok)
		}},
		{"subtask panicking action", "failed tasks: 2/", func(tr *Runner, ran *bool) {
			tr.Add("parent", func(ex *Executor) (res Result) {
				id := ex.Subtask("bad", boom)
				ex.SubtaskD(id, "dependent", func(ex *Executor) (res Result) { *ran = true; return Success("ok") })
				return Success("ok")
			})
			tr.Add("after", ok)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withHeadlessNewProgram(t)
			tr := New("root")
			var dependentRan bool
			tt.build(tr, &dependentRan)

			err := tr.Run()
			testutils.Error(t, err)
			testutils.Assert(t, errors.Is(err, ErrCompletedWithFailures), "expected ErrCompletedWithFailures, got %v", err)
			testutils.Assert(t, strings.Contains(err.Error(), tt.want), "expected %q, got %v", tt.want, err)
			testutils.Assert(t, !dependentRan, "dependent task must be skipped")
		})
	}
}
