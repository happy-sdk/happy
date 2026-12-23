// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestActionsWithoutProject(t *testing.T) {
	s := &state{}
	args := releaseArgs(t)
	testutils.ErrorIs(t, s.doLint(nil, args), pipeline.ErrOpeningProject, "lint")
	testutils.ErrorIs(t, s.doTest(nil, args), pipeline.ErrOpeningProject, "test")
	var buf bytes.Buffer
	testutils.ErrorIs(t, s.doInfo(&buf), pipeline.ErrOpeningProject, "info")
	testutils.Equal(t, 0, buf.Len(), "info must print nothing")
}

func TestDoInfoPrints(t *testing.T) {
	s := openedState(t, "linter:\n  enabled: true\n")
	prj, _ := s.Project()
	var buf bytes.Buffer
	if !testutils.NoError(t, s.doInfo(&buf)) {
		return
	}
	testutils.ContainsString(t, buf.String(), prj.Dir().Path)
	testutils.ContainsString(t, buf.String(), "config.linter.enabled")
}

func TestAbsWorkDir(t *testing.T) {
	dir := t.TempDir()
	if !testutils.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755)) {
		return
	}
	t.Chdir(dir)
	wd, err := absWorkDir("sub")
	if testutils.NoError(t, err, "relative") {
		testutils.Assert(t, filepath.IsAbs(wd), "not absolute: %s", wd)
		testutils.Equal(t, "sub", filepath.Base(wd))
	}
	if !testutils.NoError(t, os.WriteFile("file", nil, 0o600)) {
		return
	}
	_, err = absWorkDir("file")
	if testutils.Error(t, err, "file") {
		testutils.ContainsString(t, err.Error(), "not a directory")
	}
	_, err = absWorkDir("missing")
	if testutils.Error(t, err, "missing") {
		testutils.ContainsString(t, err.Error(), "--wd")
	}
}
