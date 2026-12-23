// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"github.com/happy-sdk/happy/addons/devel"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

func (s *state) disableTest() error {
	if err := s.disableUnlessProject(); err != nil {
		return err
	}
	return devel.RequireGo()
}

func (s *state) checkTest(sess *session.Context) error {
	return s.disableTest()
}

func (s *state) cmdProjectTest() *command.Command {
	return command.New("test",
		command.Config{
			Description: "Run project tests",
			Category:    "project",
		}).
		Disable(s.checkTest).
		Do(s.doTest)
}

func (s *state) doTest(sess *session.Context, args action.Args) error {
	prj, err := s.Project()
	if err != nil {
		return err
	}
	return prj.Test(sess)
}
