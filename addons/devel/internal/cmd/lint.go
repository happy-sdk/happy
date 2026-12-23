// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package cmd

import (
	"fmt"

	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

// Lint returns the lint command. It is disabled, with the cause in the
// message, when there is no project or its linter is disabled.
func Lint(src Source) *command.Command {
	return command.New("lint",
		command.Config{
			Description: "Lint current project",
			Category:    "project",
		}).
		Disable(func(*session.Context) error { return disableLint(src) }).
		Do(func(sess *session.Context, _ action.Args) error { return doLint(src, sess) })
}

func disableLint(src Source) error {
	if err := src.DisableUnlessProject(); err != nil {
		return err
	}
	prj, err := src.Project()
	if err != nil {
		return err
	}
	if !prj.Config().Get("linter.enabled").Value().Bool() {
		return fmt.Errorf("%w: linting disabled", pipeline.Error)
	}
	return nil
}

func doLint(src Source, sess *session.Context) error {
	prj, err := src.Project()
	if err != nil {
		return err
	}
	return prj.Lint(sess)
}
