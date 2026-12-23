// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"fmt"

	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

func (s *state) disableLint() error {
	if err := s.disableUnlessProject(); err != nil {
		return err
	}
	prj, err := s.Project()
	if err != nil {
		return err
	}
	if !prj.Config().Get("linter.enabled").Value().Bool() {
		return fmt.Errorf("%w: linting disabled", pipeline.Error)
	}
	return nil
}

func (s *state) checkLint(sess *session.Context) error {
	return s.disableLint()
}

func (s *state) cmdProjectLint() *command.Command {
	return command.New("lint",
		command.Config{
			Description: "Lint current project",
			Category:    "project",
		}).
		Disable(s.checkLint).
		Do(s.doLint)
}

func (s *state) doLint(sess *session.Context, args action.Args) error {
	prj, err := s.Project()
	if err != nil {
		return err
	}
	return prj.Lint(sess)
}
