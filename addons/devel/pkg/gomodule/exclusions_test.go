// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gomodule

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestBuildExclusionsNestedModules(t *testing.T) {
	root := t.TempDir() // deliberately not a git repository
	for _, d := range []string{"mod/sub", "mod/plain/deep", "mod/other/inner", "sibling"} {
		if !testutils.NoError(t, os.MkdirAll(filepath.Join(root, d), 0o755)) {
			t.FailNow()
		}
	}
	for _, f := range []string{"mod/go.mod", "mod/sub/go.mod", "mod/other/inner/go.mod", "sibling/go.mod"} {
		if !testutils.NoError(t, os.WriteFile(filepath.Join(root, f), []byte("module x\n"), 0o644)) {
			t.FailNow()
		}
	}

	got, err := buildExclusions(root, "mod")
	if !testutils.NoError(t, err) {
		return
	}
	slices.Sort(got)
	want := []string{":!mod/other/inner/*", ":!mod/sub/*"}
	if !testutils.Assert(t, slices.Equal(got, want), "exclusions = %v, want %v", got, want) {
		return
	}
}

func TestExtractPathFromTag(t *testing.T) {
	tests := []struct{ tag, want string }{
		{"addons/devel/v1.2.3", "addons/devel"},
		{"addons/devel/v1.2.3-beta.1", "addons/devel"},
		{"v1.2.3", ""},
		{"nover", ""},
		{"a/b/c", "a/b/c"},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.tag, func(t *testing.T) {
			got := extractPathFromTag(tt.tag)
			testutils.Equal(t, tt.want, got, "extractPathFromTag(%q)", tt.tag)
		})
	}
}
