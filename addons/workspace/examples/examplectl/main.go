// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

// Command examplectl is a small binary built on the workspace addon. It shows
// what a binary outside the happy repository sets: its own marker file,
// project file and meta directory, one section of the workspace file and one
// section of the project file.
//
// It has the commands of the addon (workspace, projects) and one of its own,
// "show", which prints the section of the project in the current directory.
package main

import (
	"fmt"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/addons/workspace"
	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/app"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

// Team is the "team" section of the workspace file.
type Team struct {
	// Name is the name of the team the workspace belongs to.
	Name settings.String `key:"name" default:"acme" mutation:"mutable" desc:"Name of the team"`
	// Channel is where the team talks.
	Channel settings.String `key:"channel" default:"general" mutation:"mutable" desc:"Chat channel of the team"`
}

// Key names the section.
func (*Team) Key() string { return "team" }

// Blueprint implements settings.Settings.
func (t *Team) Blueprint() (*settings.Blueprint, error) { return settings.New(t) }

// Service is the "service" section of the project file.
type Service struct {
	// Region is where the service runs.
	Region settings.String `key:"region" default:"north" mutation:"mutable" desc:"Region of the service"`
	// Replicas is how many instances run.
	Replicas settings.Int `key:"replicas" default:"1" mutation:"mutable" desc:"Number of instances"`
}

// Key names the section.
func (*Service) Key() string { return "service" }

// Blueprint implements settings.Settings.
func (s *Service) Blueprint() (*settings.Blueprint, error) { return settings.New(s) }

// config is what examplectl gives the workspace addon: its own names and one
// extension for each file.
func config() workspace.Config {
	return workspace.Config{
		Settings: workspace.Settings{
			Marker:      ".acme-workspace.yaml",
			ProjectFile: ".acme.yaml",
			MetaDir:     ".acme",
		},
		WorkspaceExtensions: []wsfile.Extension{&Team{}},
		ProjectExtensions:   []wsfile.Extension{&Service{}},
	}
}

func main() {
	a, err := newApp()
	if err != nil {
		fmt.Println(err)
		return
	}
	a.Run()
}

// newApp builds the application without running it. It fails when the
// configuration of the workspace addon has a conflict.
func newApp() (*app.Main, error) {
	ws, err := workspace.New(config())
	if err != nil {
		return nil, err
	}
	a := happy.New(&happy.Settings{
		Name: "Examplectl",
		Slug: "examplectl",
		// Without the global flags the SDK has no --help/-h flag.
		CLI: happy.CliSettings{WithGlobalFlags: true},
	})
	a.WithAddons(ws.Addon())
	a.WithCommands(cmdShow(ws))
	return a, nil
}

// cmdShow prints the service section of the project in the working directory.
func cmdShow(ws *workspace.Addon) *command.Command {
	return command.New("show", command.Config{
		Description: "Show the service section of the project in the working directory",
	}).Do(func(sess *session.Context, _ action.Args) error {
		prj, err := project.Open(sess, sess.Get("app.fs.path.wd").String(), project.Options{
			Finder:     ws.Finder(),
			MetaDir:    ws.MetaDir(),
			Extensions: ws.ProjectRegistry().Extensions(),
		})
		if err != nil {
			return err
		}
		cnf := prj.Config()
		fmt.Printf("region:   %s\n", cnf.Get("service.region"))
		fmt.Printf("replicas: %s\n", cnf.Get("service.replicas"))
		return nil
	})
}
