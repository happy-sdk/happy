// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"bytes"
	"errors"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/devel/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/action"
)

func lsArgs(t *testing.T, argv ...string) action.Args {
	t.Helper()
	fs, err := varflag.NewFlagSet("ls", 0)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	for _, name := range []string{"fresh", "all", "with-subprojects"} {
		f, err := varflag.Bool(name, false, "")
		if !testutils.NoError(t, err) || !testutils.NoError(t, fs.Add(f)) {
			t.FailNow()
		}
	}
	if !testutils.NoError(t, fs.Parse(append([]string{"ls"}, argv...))) {
		t.FailNow()
	}
	return action.NewArgs(fs)
}

func TestActionsWithoutProject(t *testing.T) {
	s := &state{}
	args := releaseArgs(t)
	testutils.ErrorIs(t, s.doLint(nil, args), project.ErrOpeningProject, "lint")
	testutils.ErrorIs(t, s.doTest(nil, args), project.ErrOpeningProject, "test")
	var buf bytes.Buffer
	testutils.ErrorIs(t, s.doInfo(&buf), project.ErrOpeningProject, "info")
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

func TestListProjectsFlags(t *testing.T) {
	cases := []struct {
		argv            []string
		sub, all, fresh bool
	}{
		{nil, false, false, false},
		{[]string{"--with-subprojects"}, true, false, false},
		{[]string{"--all"}, false, true, false},
		{[]string{"--fresh"}, false, false, true},
		{[]string{"--all", "--fresh", "--with-subprojects"}, true, true, true},
	}
	for _, tc := range cases {
		var buf bytes.Buffer
		calls := 0
		err := listProjects(&buf, lsArgs(t, tc.argv...), func(sub, all, fresh bool) (iter.Seq[project.DirInfo], error) {
			calls++
			testutils.Assert(t, sub == tc.sub && all == tc.all && fresh == tc.fresh,
				"argv %v: got %v %v %v", tc.argv, sub, all, fresh)
			return slices.Values([]project.DirInfo{{Path: "/p/one"}, {Path: "/p/two"}}), nil
		})
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, 1, calls, "list calls")
		for _, want := range []string{"Projects", "Path", "Version", "Happy Version", "/p/one", "/p/two"} {
			testutils.ContainsString(t, buf.String(), want)
		}
		testutils.Assert(t, strings.Index(buf.String(), "/p/one") < strings.Index(buf.String(), "/p/two"), "row order")
	}
	wantErr := errors.New("list failed")
	var buf bytes.Buffer
	err := listProjects(&buf, lsArgs(t), func(bool, bool, bool) (iter.Seq[project.DirInfo], error) { return nil, wantErr })
	testutils.ErrorIs(t, err, wantErr)
	testutils.Equal(t, 0, buf.Len(), "nothing printed on error")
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
