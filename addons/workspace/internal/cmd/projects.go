// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package cmd

import (
	"fmt"
	"io"
	"iter"
	"os"

	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/addons/workspace/pkg/projects"
	"github.com/happy-sdk/happy/pkg/strings/textfmt"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

// Projects is the "projects" command: it lists the projects known on this
// machine. The projects come from env.Projects.
func Projects(env Env) *command.Command {
	return command.New("projects",
		command.Config{
			Category:    "Projects",
			Description: "Manage local projects known to Happy SDK",
		}).
		WithSubCommands(
			cmdProjectsLs(env),
		)
}

func cmdProjectsLs(env Env) *command.Command {
	paths, ignore := discoveryHelp(env.ProjectsKeyPrefix)
	return command.New("ls",
		command.Config{
			Description: "List all projects",
		}).
		WithFlags(
			cli.NewBoolFlag("fresh", false, "Force project discovery, only when caching is enabled", "f"),
			cli.NewBoolFlag("all", false, "List all detectable projects including ones not directly depending on Happy SDK. E.g. git repositories", "a"),
			cli.NewBoolFlag("with-subprojects", false, "List also subprojects", "s"),
		).
		AddInfo(paths).
		AddInfo(ignore).
		Do(func(sess *session.Context, args action.Args) error {
			return runProjectsLs(env.Projects, sess, args)
		})
}

func runProjectsLs(api *projects.API, sess *session.Context, args action.Args) error {
	return listProjects(os.Stdout, args, func(withSubprojects, all, fresh bool) (iter.Seq[project.DirInfo], error) {
		return api.List(sess, withSubprojects, all, fresh)
	})
}

// listProjects reads the ls flags, asks list for the projects and prints them to w.
func listProjects(w io.Writer, args action.Args, list func(withSubprojects, all, fresh bool) (iter.Seq[project.DirInfo], error)) error {
	prjs, err := list(
		args.Flag("with-subprojects").Var().Bool(),
		args.Flag("all").Var().Bool(),
		args.Flag("fresh").Var().Bool(),
	)
	if err != nil {
		return err
	}
	return printProjects(w, prjs)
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

// discoveryHelp returns the help lines that name the discovery options kept
// under prefix; an empty prefix means projects.DefaultKeyPrefix.
func discoveryHelp(prefix string) (paths, ignore string) {
	if prefix == "" {
		prefix = projects.DefaultKeyPrefix
	}
	return "Use: (" + prefix + ".search_paths) to list paths or path patterns for project discovery",
		"Use: (" + prefix + ".search_path_ignore) configuration option to define path patterns to ignore"
}
