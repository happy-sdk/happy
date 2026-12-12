// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package changelog_test

import (
	"testing"

	"github.com/happy-sdk/happy/lib/changelog"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// TestNewCommitFromCommitsExternal proves that an importer can build Commits
// and classify them, which was impossible with only unexported fields.
func TestNewCommitFromCommitsExternal(t *testing.T) {
	r, err := changelog.FromCommits([]changelog.Commit{
		changelog.NewCommit("a", "afull", "Jane", "fix(x): one\n\nBREAKING CHANGE: gone"),
	})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, r.HasPatchUpdate(), "expected fix to be a patch update")
	testutils.Assert(t, r.HasMajorUpdate(), "expected a major update")
}
