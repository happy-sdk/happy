// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gomodule

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func skippedTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeModule(t, root, ".", "example.com/x")
	writeModule(t, root, "a", "example.com/x/a")
	writeModule(t, root, "testdata/x", "example.com/x/testdata/x")
	writeModule(t, root, "vendor/y", "example.com/x/vendor/y")
	writeModule(t, root, ".hidden/z", "example.com/x/hidden/z")
	writeModule(t, root, "_skip/w", "example.com/x/skip/w")
	return root
}

func TestLoadAllSkipsNonModuleDirs(t *testing.T) {
	root := skippedTree(t)
	pkgs, err := LoadAll(nil, root)
	if !testutils.NoError(t, err) {
		return
	}
	var got []string
	for _, p := range pkgs {
		got = append(got, p.Import)
	}
	testutils.Equal(t, 2, len(got), got)
	testutils.Equal(t, "example.com/x", got[0])
	testutils.Equal(t, "example.com/x/a", got[1])
}

func TestCountSkipsNonModuleDirs(t *testing.T) {
	n, err := Count(skippedTree(t))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 2, n)
}

func TestCountHiddenRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".work")
	writeModule(t, root, ".", "example.com/x")
	n, err := Count(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 1, n)
}

func TestLoadAllBadGoMod(t *testing.T) {
	bad := func(t *testing.T, root, rel string) {
		t.Helper()
		dir := filepath.Join(root, filepath.FromSlash(rel))
		if !testutils.NoError(t, os.MkdirAll(dir, 0o755)) ||
			!testutils.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("not a go.mod ((\n"), 0o644)) {
			t.FailNow()
		}
	}
	t.Run("skipped dir", func(t *testing.T) {
		root := skippedTree(t)
		bad(t, root, "testdata/broken")
		_, err := LoadAll(nil, root)
		testutils.NoError(t, err)
	})
	t.Run("normal dir", func(t *testing.T) {
		root := skippedTree(t)
		bad(t, root, "b")
		_, err := LoadAll(nil, root)
		testutils.Error(t, err)
	})
}
