// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package application_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/app"
	"github.com/happy-sdk/happy/sdk/session"
)

// A panic in the command, or in a before action, ends the run like a failure:
// the exit actions run exactly once and the exit code is 1.
func TestStartPanicIsAFailure(t *testing.T) {
	for name, configure := range map[string]func(m *app.Main, r *run){
		"command": func(m *app.Main, r *run) {
			m.Do(func(*session.Context, action.Args) error { panic("kaboom") })
			m.AfterFailure(func(_ *session.Context, err error) error {
				if err != nil && strings.Contains(err.Error(), "kaboom") {
					r.add("failure")
				}
				return nil
			})
			m.AfterSuccess(func(*session.Context) error { r.add("success"); return nil })
		},
		"before": func(m *app.Main, r *run) {
			m.Do(func(*session.Context, action.Args) error { r.add("do"); return nil })
			m.Before(func(*session.Context, action.Args) error { panic(errors.New("kaboom")) })
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, r := start(t, nil)
			configure(m, r)
			m.Run()
			code, exited := r.exitCode()
			testutils.Assert(t, exited, "exit actions did not run")
			testutils.Equal(t, 1, code)
			want := "exit"
			if name == "command" {
				want = "failure,exit"
			}
			testutils.Equal(t, want, r.trace())
		})
	}
}
