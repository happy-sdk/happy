// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

func (s *state) cmdProjectTest() *command.Command {
	return command.New("test",
		command.Config{
			Description: "Run project tests",
			Category:    "project",
		}).
		Disable(func(sess *session.Context) error {
			if err := s.disableUnlessProject(); err != nil {
				return err
			}
			return requireGo()
		}).
		Do(func(sess *session.Context, args action.Args) error {
			prj, err := s.Project()
			if err != nil {
				return err
			}
			return prj.Test(sess)
		})
}
