// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package cmd

import (
	"fmt"

	"github.com/happy-sdk/happy/addons/devel/internal/state"
	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

// releaseFunc runs the release of a project.
type releaseFunc func(sess *session.Context, prj *pipeline.Project, allowDirty, skipRemoteChecks bool) error

// Release returns the release command. It is disabled, with the cause in the
// message, when there is no project, the go toolchain is missing or the
// releaser of the project is disabled.
func Release(src Source) *command.Command {
	return release(src, nil)
}

// release builds the command. A nil fn runs prj.Release.
func release(src Source, fn releaseFunc) *command.Command {
	return command.New("release",
		command.Config{
			Description: "Release current project",
			Category:    "project",
		}).
		Disable(func(*session.Context) error { return disableRelease(src) }).
		WithFlags(
			cli.NewBoolFlag("skip-lint", false, "skip running linters"),
			cli.NewBoolFlag("skip-tests", false, "skip running tests"),
			cli.NewBoolFlag("skip-remote-checks", false, "skip running remote checks"),
			cli.NewBoolFlag("dirty", false, "allow dirty working directory"),
		).
		Before(func(_ *session.Context, args action.Args) error { return beforeRelease(src, args) }).
		Do(func(sess *session.Context, args action.Args) error { return doRelease(src, fn, sess, args) })
}

func disableRelease(src Source) error {
	if err := src.DisableUnlessProject(); err != nil {
		return err
	}
	if err := state.RequireGo(); err != nil {
		return err
	}
	prj, err := src.Project()
	if err != nil {
		return err
	}
	if !prj.Config().Get("releaser.enabled").Value().Bool() {
		return fmt.Errorf("%w: releaser disabled", pipeline.Error)
	}
	return nil
}

func beforeRelease(src Source, args action.Args) error {
	prj, err := src.Project()
	if err != nil {
		return err
	}
	if prj.Config().Get("linter.enabled").Value().Bool() &&
		args.Flag("skip-lint").Var().Bool() {
		if err := prj.Config().Set("linter.enabled", false); err != nil {
			return err
		}
	}
	if prj.Config().Get("tests.enabled").Value().Bool() &&
		args.Flag("skip-tests").Var().Bool() {
		if err := prj.Config().Set("tests.enabled", false); err != nil {
			return err
		}
	}
	return nil
}

func doRelease(src Source, fn releaseFunc, sess *session.Context, args action.Args) error {
	prj, err := src.Project()
	if err != nil {
		return err
	}
	if fn == nil {
		fn = func(sess *session.Context, prj *pipeline.Project, allowDirty, skipRemoteChecks bool) error {
			return prj.Release(sess, allowDirty, skipRemoteChecks)
		}
	}
	return fn(sess, prj,
		args.Flag("dirty").Var().Bool(),
		args.Flag("skip-remote-checks").Var().Bool(),
	)
}
