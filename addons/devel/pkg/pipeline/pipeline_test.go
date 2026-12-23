// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package pipeline

import (
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestOpenDist(t *testing.T) {
	sess := testSession(t)
	dir := t.TempDir()
	writeConfig(t, dir)

	prj, err := Open(sess, dir)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, filepath.Join(dir, prj.Config().Get("releaser.dist").String()), prj.Dist())
}

func TestGoModulesCaches(t *testing.T) {
	sess := testSession(t)
	dir := t.TempDir()
	writeConfig(t, dir)
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/x\n\ngo 1.24\n")
	writeFile(t, filepath.Join(dir, "a", "go.mod"), "module example.com/x/a\n\ngo 1.24\n")

	prj, err := Open(sess, dir)
	if !testutils.NoError(t, err) {
		return
	}
	first, err := prj.GoModules(sess)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 2, len(first))

	// A module added after the first call must not appear: the result is cached.
	writeFile(t, filepath.Join(dir, "b", "go.mod"), "module example.com/x/b\n\ngo 1.24\n")
	second, err := prj.GoModules(sess)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 2, len(second))
	testutils.Assert(t, &first[0] == &second[0], "expected the same slice on the second call")
}

func TestGoModulesError(t *testing.T) {
	sess := testSession(t)
	dir := t.TempDir()
	writeConfig(t, dir)
	writeFile(t, filepath.Join(dir, "a", "go.mod"), "not a go.mod\n")

	prj, err := Open(sess, dir)
	if !testutils.NoError(t, err) {
		return
	}
	mods, err := prj.GoModules(sess)
	testutils.Assert(t, err != nil, "expected an error")
	testutils.Assert(t, mods == nil, "expected no modules")
}
