// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package cmd

import (
	"bytes"
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/action"
)

func TestPrintProjectsEmpty(t *testing.T) {
	var buf bytes.Buffer
	if !testutils.NoError(t, printProjects(&buf, slices.Values([]project.DirInfo(nil)))) {
		return
	}
	testutils.ContainsString(t, buf.String(), "no projects found")
	testutils.Assert(t, !strings.Contains(buf.String(), "Path"), "empty table rendered: %q", buf.String())
}

func TestPrintProjectsRows(t *testing.T) {
	var buf bytes.Buffer
	prjs := slices.Values([]project.DirInfo{{Path: "/some/project"}})
	if !testutils.NoError(t, printProjects(&buf, prjs)) {
		return
	}
	testutils.ContainsString(t, buf.String(), "/some/project")
	testutils.ContainsString(t, buf.String(), "Path")
}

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

func TestProjectsCommandShape(t *testing.T) {
	c := Projects(Env{})
	testutils.Equal(t, "projects", c.Name())
}

func TestDiscoveryHelpNamesTheKeys(t *testing.T) {
	paths, ignore := discoveryHelp("")
	testutils.ContainsString(t, paths, "(workspace.projects.search_paths)")
	testutils.ContainsString(t, ignore, "(workspace.projects.search_path_ignore)")
	paths, ignore = discoveryHelp("acme.projects")
	testutils.ContainsString(t, paths, "(acme.projects.search_paths)")
	testutils.ContainsString(t, ignore, "(acme.projects.search_path_ignore)")
}
