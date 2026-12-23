// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

// Package wsfile reads, writes and describes a development workspace: a
// directory holding several repository checkouts side by side, plus the
// developer's own scratch space.
//
// A workspace is local state, not a repository. It is marked by a marker file
// (by default .happy-workspace.yaml) rather than by being a git checkout,
// which keeps it from being mistaken for a project and keeps checkouts from
// being nested inside another repository - nesting breaks tools that resolve
// a project root by ascending, and does so silently.
//
//	<root>/
//	├── .happy-workspace.yaml
//	├── src/          repository checkouts   (layout.repos)
//	└── workspace/    personal scratch space (layout.scratch, optional, no default on load)
//
// Nothing here is specific to any organization. The marker names where
// repositories come from, so the same tooling serves any set of repositories
// developed together.
//
// # The marker and its name
//
// A [Format] carries the marker file name and the extensions. One marker
// belongs to one workspace. The name decides how a file is parsed, so a
// binary chooses it once: a directory that has only a marker of another name
// is not a workspace. The zero Format uses [DefaultMarker]. [Format.Create]
// writes a new marker and its directories, [Format.Load] reads the marker of
// a root, [Format.Find] ascends from a directory and [Format.Resolve] picks
// a root from an explicit path, the environment (EnvRoot) or the working
// directory.
//
// The file holds a [Config]: the version, the organization, the layout, the
// agent files, the declared repositories and the sections of happy-hq. A key
// the format does not know is an error that names it. [Workspace.Checkouts]
// and [Workspace.Missing] compare the declared repositories with what is on
// disk; [Workspace.EnsureEntrypoints] writes the agent entrypoints.
//
// # Extensions
//
// A binary adds its own top-level sections with an [Extension]: a struct that
// describes the section as settings (see pkg/settings) and names it with a
// Key method. Build the checked set with [NewRegistry] and give it to the
// [Format]. Happy's own keys win: an extension that takes a key of the file,
// or a key another extension takes, is an error that names the key, returned
// before any file is read. Extensions are top-level sections only.
//
// [Section] and [SectionOf] read a section into a copy of the extension;
// [SetSection] and [SetSectionOf] change it. The file is held as a [Document],
// a node tree, so a rewrite keeps the comments, the order of the keys and the
// sections nobody registered.
//
// # Layering
//
// The package imports neither the SDK nor the workspace addon, only
// pkg/settings and what that needs, and a test keeps it so. A program can use
// it alone; the addon in the parent module adds the commands.
package wsfile
