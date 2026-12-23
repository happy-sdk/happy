// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

// Deprecated: Package workspace moved to
// github.com/happy-sdk/happy/addons/workspace/lib/wsfile, package wsfile. This
// module only forwards the old names to it and will not get new ones; import
// wsfile instead.
package workspace

import "github.com/happy-sdk/happy/addons/workspace/lib/wsfile"

// Deprecated: use wsfile.DefaultMarker.
const FileName = wsfile.DefaultMarker

// Deprecated: use wsfile.Version.
const Version = wsfile.Version

// Deprecated: use wsfile.RepoPlaceholder.
const RepoPlaceholder = wsfile.RepoPlaceholder

// Deprecated: use wsfile.DefaultRepos.
const DefaultRepos = wsfile.DefaultRepos

// Deprecated: use wsfile.DefaultScratch.
const DefaultScratch = wsfile.DefaultScratch

// Deprecated: use wsfile.DefaultHQData.
const DefaultHQData = wsfile.DefaultHQData

// Deprecated: use wsfile.EnvRoot.
const EnvRoot = wsfile.EnvRoot

// Deprecated: use wsfile.EnvRootLegacy.
const EnvRootLegacy = wsfile.EnvRootLegacy

// Deprecated: use wsfile.EntrypointWritten.
const EntrypointWritten = wsfile.EntrypointWritten

// Deprecated: use wsfile.EntrypointKept.
const EntrypointKept = wsfile.EntrypointKept

var (
	// Deprecated: use wsfile.Error.
	Error = wsfile.Error
	// Deprecated: use wsfile.ErrConfig.
	ErrConfig = wsfile.ErrConfig
	// Deprecated: use wsfile.ErrNotFound.
	ErrNotFound = wsfile.ErrNotFound
	// Deprecated: use wsfile.ErrExists.
	ErrExists = wsfile.ErrExists
	// Deprecated: use wsfile.DefaultEntrypoints.
	DefaultEntrypoints = wsfile.DefaultEntrypoints
)

type (
	// Deprecated: use wsfile.Config.
	Config = wsfile.Config
	// Deprecated: use wsfile.HQ.
	HQ = wsfile.HQ
	// Deprecated: use wsfile.Owner.
	Owner = wsfile.Owner
	// Deprecated: use wsfile.HQLimits.
	HQLimits = wsfile.HQLimits
	// Deprecated: use wsfile.Org.
	Org = wsfile.Org
	// Deprecated: use wsfile.Agents.
	Agents = wsfile.Agents
	// Deprecated: use wsfile.Layout.
	Layout = wsfile.Layout
	// Deprecated: use wsfile.Repo.
	Repo = wsfile.Repo
	// Deprecated: use wsfile.Workspace.
	Workspace = wsfile.Workspace
	// Deprecated: use wsfile.Checkout.
	Checkout = wsfile.Checkout
	// Deprecated: use wsfile.EntrypointStatus.
	EntrypointStatus = wsfile.EntrypointStatus
	// Deprecated: use wsfile.EntrypointResult.
	EntrypointResult = wsfile.EntrypointResult
)

// Deprecated: use wsfile.Default.
func Default() Config { return wsfile.Default() }

// Deprecated: use wsfile.ValidRepoName.
func ValidRepoName(field, name string) error { return wsfile.ValidRepoName(field, name) }

// Deprecated: use wsfile.Find.
func Find(start string) (*Workspace, error) { return wsfile.Find(start) }

// Deprecated: use wsfile.Resolve.
func Resolve(explicit string) (*Workspace, error) { return wsfile.Resolve(explicit) }

// Deprecated: use wsfile.Load.
func Load(root string) (*Workspace, error) { return wsfile.Load(root) }

// Deprecated: use wsfile.Create.
func Create(root string, cnf Config) (*Workspace, error) { return wsfile.Create(root, cnf) }
