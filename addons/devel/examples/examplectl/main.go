// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

// Command examplectl is a small binary built on the workspace addon and the
// devel addon. It names its own files (marker .acme-workspace.yaml, project
// file .acme.yaml, meta directory .acme) and has the commands of both addons:
// workspace and projects from the workspace addon, info, lint, release and
// test from the devel addon.
//
// The features of devel are switched off in code, with the fields of
// [devel.Config]; see newApp.
package main

import (
	"fmt"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/addons/devel"
	"github.com/happy-sdk/happy/addons/workspace"
	"github.com/happy-sdk/happy/sdk/app"
)

func main() {
	a, err := newApp(devel.Config{})
	if err != nil {
		fmt.Println(err)
		return
	}
	a.Run()
}

// workspaceConfig is what examplectl gives the workspace addon: its own names.
func workspaceConfig() workspace.Config {
	return workspace.Config{
		Settings: workspace.Settings{
			Marker:      ".acme-workspace.yaml",
			ProjectFile: ".acme.yaml",
			MetaDir:     ".acme",
		},
	}
}

// newApp builds the application without running it. cnf switches the devel
// features on and off: the zero value keeps them all.
func newApp(cnf devel.Config) (*app.Main, error) {
	ws, err := workspace.New(workspaceConfig())
	if err != nil {
		return nil, err
	}
	// devel takes the names of the files from ws, so they are set once.
	d, err := devel.New(ws, cnf)
	if err != nil {
		return nil, err
	}
	a := happy.New(&happy.Settings{
		Name: "Examplectl",
		Slug: "examplectl",
		// Without the global flags the SDK has no --help/-h flag.
		CLI: happy.CliSettings{WithGlobalFlags: true},
	})
	a.WithAddons(ws.Addon(), d.Addon())
	a.WithFlags(d.WorkDirFlag())
	a.BeforeAlways(d.BeforeAlways)
	return a, nil
}
