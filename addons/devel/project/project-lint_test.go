// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package project

import (
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestIsIgnoredModule(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "repo")

	tests := []struct {
		name   string
		ignore string
		mod    string
		want   bool
	}{
		{"no ignore list", "", "addons/foo", false},
		{"exact match", "addons/foo", "addons/foo", true},
		{"nested under pattern", "addons/foo", "addons/foo/sub/deep", true},
		{"prefix of sibling name is not a match", "foo", "foobar", false},
		{"sibling with shared prefix nested", "addons/foo", "addons/foobar/x", false},
		{"parent of pattern is not a match", "addons/foo", "addons", false},
		{"one of several patterns", "a\x1fb/c", "b/c/d", true},
		{"trailing slash", "addons/foo/", "addons/foo", true},
		{"leading dot slash", "./addons/foo", "addons/foo", true},
		{"double slash", "addons//foo", "addons/foo", true},
		{"dot matches nothing", ".", "addons/foo", false},
		{"dot slash matches nothing", "./", "addons/foo", false},
		{"parent escape matches nothing", "../repo/addons/foo", "addons/foo", false},
		{"absolute matches nothing", "/addons/foo", "addons/foo", false},
		{"unrelated", "a\x1fb/c", "d", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prefs := map[string]string{}
			if tt.ignore != "" {
				prefs["ignore"] = tt.ignore
			}
			profile, err := configProfile(t, prefs)
			if !testutils.NoError(t, err) {
				return
			}
			prj := &Project{cnf: profile}
			prj.dir.Path = root
			got := prj.isIgnoredModule(filepath.Join(root, tt.mod))
			testutils.Equal(t, tt.want, got, "isIgnoredModule(%q) with ignore=%q", tt.mod, tt.ignore)
		})
	}
}

func TestIsIgnoredModuleProjectRoot(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "repo")
	profile, err := configProfile(t, map[string]string{"ignore": "foo"})
	if !testutils.NoError(t, err) {
		return
	}
	prj := &Project{cnf: profile}
	prj.dir.Path = root
	testutils.Assert(t, !prj.isIgnoredModule(root), "project root must not be ignored by a non-empty pattern")
}
