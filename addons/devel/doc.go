// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

// Package devel is the devel addon: the commands that maintain a Go project
// (release, test, lint and info) for a binary built on the happy SDK. It
// extends the workspace addon (github.com/happy-sdk/happy/addons/workspace):
// it adds the dev-tool sections to the project file that addon reads, and it
// takes the names of the files from it. Devel needs the workspace addon; the
// workspace addon does not know devel.
//
// # Commands
//
//   - info prints the project directory and its resolved configuration.
//   - lint runs golangci-lint over the Go modules of the project (section "linter").
//   - test runs go test over the Go modules of the project (section "tests").
//   - release bumps, tags and releases the Go modules (sections "releaser",
//     "changelog" and "deps").
//
// All four need a project. Without one, or when its project file is refused,
// they are listed as disabled and say why.
//
// # Switches
//
// [Config] has one field per feature: [Config.NoRelease], [Config.NoTest],
// [Config.NoLint] and [Config.NoInfo]. The zero value keeps every feature. A
// feature that is off registers no command and adds no project file section,
// so a project file that has the section is refused, with the key named.
//
// # A binary with both addons
//
// Create the workspace addon, give it to [New], and wire the result:
//
//	ws, err := workspace.New(workspace.Config{
//		Settings: workspace.Settings{
//			Marker:      ".acme-workspace.yaml",
//			ProjectFile: ".acme.yaml",
//			MetaDir:     ".acme",
//		},
//	})
//	if err != nil {
//		return err
//	}
//	d, err := devel.New(ws, devel.Config{NoRelease: true})
//	if err != nil {
//		return err
//	}
//	a := happy.New(&happy.Settings{
//		Name: "Examplectl",
//		Slug: "examplectl",
//		CLI:  happy.CliSettings{WithGlobalFlags: true},
//	})
//	a.WithAddons(ws.Addon(), d.Addon())
//	a.WithFlags(d.WorkDirFlag())
//	a.BeforeAlways(d.BeforeAlways)
//
// [New] returns an error that names the key when a section of the binary
// conflicts with one of an enabled feature. [Addon] returns the addon alone.
//
// # The project file
//
// The README of the module has the table of every key of the project file with
// its type, its default and the addon that owns it (workspace, devel or
// l10n). The repository's own .happy.yaml is the commented reference. The
// subpackage pkg/gomodule, which finds Go modules and works out releases, can
// be imported without the addon.
package devel
