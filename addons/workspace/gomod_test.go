// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package workspace_test

import (
	"os"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"golang.org/x/mod/modfile"
)

// The layering: addons/devel depends on this module, never the other way.
func TestGoModDoesNotRequireDevel(t *testing.T) {
	data, err := os.ReadFile("go.mod")
	if !testutils.NoError(t, err) {
		return
	}
	f, err := modfile.Parse("go.mod", data, nil)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, len(f.Require) > 0, "go.mod has requirements")
	for _, r := range f.Require {
		testutils.Assert(t, !strings.HasPrefix(r.Mod.Path, "github.com/happy-sdk/happy/addons/devel"),
			"go.mod requires "+r.Mod.Path)
	}
}
