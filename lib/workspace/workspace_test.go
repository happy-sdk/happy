// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package workspace_test

import (
	"errors"
	"testing"

	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/lib/workspace"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// TestForwarder checks that the old names exist and are the wsfile ones.
func TestForwarder(t *testing.T) {
	testutils.Equal(t, wsfile.DefaultMarker, workspace.FileName)
	testutils.Equal(t, wsfile.Version, workspace.Version)
	testutils.Equal(t, wsfile.EnvRoot, workspace.EnvRoot)
	testutils.Equal(t, wsfile.EnvRootLegacy, workspace.EnvRootLegacy)
	testutils.Equal(t, wsfile.DefaultRepos, workspace.DefaultRepos)
	testutils.Equal(t, wsfile.DefaultScratch, workspace.DefaultScratch)
	testutils.Equal(t, wsfile.RepoPlaceholder, workspace.RepoPlaceholder)
	testutils.Equal(t, wsfile.DefaultHQData, workspace.DefaultHQData)
	testutils.Equal(t, workspace.EntrypointKept, wsfile.EntrypointKept)
	testutils.Equal(t, workspace.EntrypointWritten, wsfile.EntrypointWritten)

	var (
		_ workspace.Config           = wsfile.Config{}
		_ workspace.HQ               = wsfile.HQ{}
		_ workspace.Owner            = wsfile.Owner{}
		_ workspace.HQLimits         = wsfile.HQLimits{}
		_ workspace.Org              = wsfile.Org{}
		_ workspace.Agents           = wsfile.Agents{}
		_ workspace.Layout           = wsfile.Layout{}
		_ workspace.Repo             = wsfile.Repo{}
		_ workspace.Workspace        = wsfile.Workspace{}
		_ workspace.Checkout         = wsfile.Checkout{}
		_ workspace.EntrypointResult = wsfile.EntrypointResult{}
		_ workspace.EntrypointStatus = wsfile.EntrypointKept
	)
}

func TestForwarderRoundTrip(t *testing.T) {
	root := t.TempDir()
	ws, err := workspace.Create(root, workspace.Default())
	if !testutils.NoError(t, err) {
		return
	}
	loaded, err := workspace.Load(ws.Root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, ws.Root, loaded.Root)

	found, err := workspace.Find(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, ws.Root, found.Root)

	_, err = workspace.Create(root, workspace.Default())
	testutils.Assert(t, errors.Is(err, workspace.ErrExists), "got %v", err)
	testutils.Assert(t, errors.Is(err, wsfile.ErrExists), "got %v", err)

	_, err = workspace.Load(t.TempDir())
	testutils.Assert(t, errors.Is(err, workspace.ErrNotFound), "got %v", err)

	_, err = workspace.Resolve(root)
	testutils.NoError(t, err)
	testutils.NoError(t, workspace.ValidRepoName("repo", "ok"))
}
