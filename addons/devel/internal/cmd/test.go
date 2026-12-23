// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package cmd

import (
	"github.com/happy-sdk/happy/addons/devel/internal/state"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

// Test returns the test command. It is disabled, with the cause in the
// message, when there is no project or the go toolchain is missing.
func Test(src Source) *command.Command {
	return command.New("test",
		command.Config{
			Description: "Run project tests",
			Category:    "project",
		}).
		Disable(func(*session.Context) error { return disableTest(src) }).
		Do(func(sess *session.Context, _ action.Args) error { return doTest(src, sess) })
}

func disableTest(src Source) error {
	if err := src.DisableUnlessProject(); err != nil {
		return err
	}
	return state.RequireGo()
}

func doTest(src Source, sess *session.Context) error {
	prj, err := src.Project()
	if err != nil {
		return err
	}
	return prj.Test(sess)
}
