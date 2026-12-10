// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gomodule

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestBuildExclusionsNestedModules(t *testing.T) {
	root := t.TempDir() // deliberately not a git repository
	for _, d := range []string{"mod/sub", "mod/plain/deep", "mod/other/inner", "sibling"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"mod/go.mod", "mod/sub/go.mod", "mod/other/inner/go.mod", "sibling/go.mod"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte("module x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got, err := buildExclusions(root, "mod")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	want := []string{":!mod/other/inner/*", ":!mod/sub/*"}
	if !slices.Equal(got, want) {
		t.Fatalf("exclusions = %v, want %v", got, want)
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
			if got := extractPathFromTag(tt.tag); got != tt.want {
				t.Fatalf("extractPathFromTag(%q) = %q, want %q", tt.tag, got, tt.want)
			}
		})
	}
}
