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

	accept[workspace.Config](wsfile.Config{})
	accept[workspace.HQ](wsfile.HQ{})
	accept[workspace.Owner](wsfile.Owner{})
	accept[workspace.HQLimits](wsfile.HQLimits{})
	accept[workspace.Org](wsfile.Org{})
	accept[workspace.Agents](wsfile.Agents{})
	accept[workspace.Layout](wsfile.Layout{})
	accept[workspace.Repo](wsfile.Repo{})
	accept[workspace.Workspace](wsfile.Workspace{})
	accept[workspace.Checkout](wsfile.Checkout{})
	accept[workspace.EntrypointResult](wsfile.EntrypointResult{})
	accept[workspace.EntrypointStatus](wsfile.EntrypointKept)
}

// accept compiles only when its argument is assignable to T. Both types are
// named, so this holds only if workspace.T is an alias of the wsfile type.
func accept[T any](T) {}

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
