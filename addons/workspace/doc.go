// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

// Package workspace is the workspace addon: the commands that create and
// maintain a workspace of repository checkouts and that list projects, for a
// binary built on the happy SDK. The module versions the whole workspace
// feature together: the workspace file library in lib/wsfile, the project
// model in pkg/project and pkg/projects, and the addon built on them.
//
// # Files
//
// A workspace is a directory with a marker file, the workspace file. A project
// is a directory with a project file, or a git repository. A meta directory
// holds the files tools generate for a project. A binary names all three once,
// with [Settings]; the defaults are [DefaultMarker], [DefaultProjectFile] and
// [DefaultMetaDir]. The names are set in code and never saved, because a name
// decides how a file is parsed: a binary has one marker per workspace and one
// project file per project, it refuses a file with a key it does not know,
// and it does not recognise a directory that has only a file of another name.
//
// # Configuration
//
// A binary gives the addon one [Config] and creates the addon with [New]:
//
//	ws, err := workspace.New(workspace.Config{
//		Settings: workspace.Settings{
//			Marker:      ".acme-workspace.yaml",
//			ProjectFile: ".acme.yaml",
//			MetaDir:     ".acme",
//		},
//		WorkspaceExtensions: []wsfile.Extension{&Team{}},
//		ProjectExtensions:   []wsfile.Extension{&Service{}},
//	})
//	if err != nil {
//		return err
//	}
//	app.WithAddons(ws.Addon())
//
// An extension is a Go struct that describes a top-level section of the file
// as settings and names it with a Key method (see [wsfile.Extension]). Happy
// wins: an extension that takes a key of the file itself, or a key another
// extension takes, is an error that names the key, returned by [New] before
// any file is read. Addons that build on this one add their sections of the
// project file with [Addon.ExtendProject].
//
// # Commands and switches
//
// The addon adds the commands "workspace" (init, info, clone, sync) and
// "projects" (ls). "workspace init" creates a workspace and refuses a
// directory that is not empty, hidden entries included, before it asks or
// writes anything: a workspace root that already holds files is most often a
// mistake, and checkouts inside a project break the tools that resolve a
// project root by ascending. [Config.AllowNonEmptyInit] lifts the rule for a
// binary that turns existing checkouts into a workspace. The other switches
// are [Config.DisableWorkspaceCommand], [Config.DisableProjectsCommand] and
// [Config.InitAtTopLevel], which also mounts "init" at the top level.
//
// # Layering
//
// The library in lib/wsfile can be used without the addon: it imports neither
// the SDK nor the addon, and a test keeps it so. The addon depends on the
// library, and addons for a toolchain depend on the addon, never the other
// way. [Config.ProjectDetector] is the hook such an addon uses to make more
// directories projects.
//
// The example binary in examples/examplectl shows the whole of it.
package workspace
