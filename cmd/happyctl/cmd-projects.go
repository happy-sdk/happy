// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"fmt"
	"io"
	"iter"
	"os"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/addons/devel"
	"github.com/happy-sdk/happy/addons/devel/project"
	"github.com/happy-sdk/happy/pkg/strings/textfmt"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

func cmdProjects() *command.Command {
	return command.New("projects",
		command.Config{
			Category:    "Projects",
			Description: "Manage local projects known to Happy SDK",
		}).
		WithSubCommands(
			cmdProjectsLs(),
		)
}

func cmdProjectsLs() *command.Command {
	return command.New("ls",
		command.Config{
			Description: "List all projects",
		}).
		WithFlags(
			cli.NewBoolFlag("fresh", false, "Force project discovery, only when caching is enabled", "f"),
			cli.NewBoolFlag("all", false, "List all detectable projects including ones not directly depending on Happy SDK. E.g. git repositories", "a"),
			cli.NewBoolFlag("with-subprojects", false, "List also subprojects", "s"),
		).
		AddInfo("Use: (devel.projects.search_paths) to list paths or path patterns for project discovery").
		AddInfo("Use: (devel.projects.search_path_ignore) configuration option to define path patterns to ignore").
		Do(func(sess *session.Context, args action.Args) error {
			api, err := happy.API[*devel.API](sess)
			if err != nil {
				return err
			}
			prjs, err := api.Projects().List(sess,
				args.Flag("with-subprojects").Var().Bool(),
				args.Flag("all").Var().Bool(),
				args.Flag("fresh").Var().Bool(),
			)
			if err != nil {
				return err
			}
			return printProjects(os.Stdout, prjs)
		})
}

// printProjects writes the project table to w, or a short notice when
// there is nothing to list, instead of an empty table.
func printProjects(w io.Writer, prjs iter.Seq[project.DirInfo]) error {
	table := textfmt.NewTable(
		textfmt.TableTitle("Projects"),
		textfmt.TableWithHeader(),
	)
	table.AddRow("Path", "Version", "Happy Version")
	rows := 0
	for prj := range prjs {
		var ver string
		if prj.DependsOnHappy {
			ver = prj.HappyVersion.String()
		}
		table.AddRow(prj.Path, prj.Version.String(), ver)
		rows++
	}
	if rows == 0 {
		_, err := fmt.Fprintln(w, "no projects found")
		return err
	}
	_, err := fmt.Fprintln(w, table.String())
	return err
}
