// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/happy-sdk/happy/addons/devel/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/session"
)

// newProjectDir writes a minimal .happy.yaml (plus extra yaml) into a temp dir.
func newProjectDir(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	body := "version: \"1\"\n" + extra
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, project.ConfigFileName), []byte(body), 0o600)) {
		t.FailNow()
	}
	return dir
}

// openedState returns a state with the project at dir found and opened.
func openedState(t *testing.T, extra string) *state {
	t.Helper()
	s := &state{}
	s.markFound(newProjectDir(t, extra))
	if !testutils.NoError(t, s.open(nil), "open") {
		t.FailNow()
	}
	return s
}

// withGo makes PATH contain (or not contain) a go binary.
func withGo(t *testing.T, present bool) {
	t.Helper()
	if !present {
		t.Setenv("PATH", t.TempDir())
		return
	}
	bin := t.TempDir()
	if !testutils.NoError(t, os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\n"), 0o700)) {
		t.FailNow()
	}
	t.Setenv("PATH", bin)
}

func releaseArgs(t *testing.T, argv ...string) action.Args {
	t.Helper()
	fs, err := varflag.NewFlagSet("release", 0)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	for _, name := range []string{"skip-lint", "skip-tests", "skip-remote-checks", "dirty"} {
		f, err := varflag.Bool(name, false, "")
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		if !testutils.NoError(t, fs.Add(f)) {
			t.FailNow()
		}
	}
	if !testutils.NoError(t, fs.Parse(append([]string{"release"}, argv...))) {
		t.FailNow()
	}
	return action.NewArgs(fs)
}

func TestProjectBeforeOpen(t *testing.T) {
	s := &state{}
	prj, err := s.Project()
	testutils.ErrorIs(t, err, project.ErrOpeningProject, "Project() want ErrOpeningProject")
	testutils.Nil(t, prj, "Project() must be nil")
	testutils.Assert(t, !s.Found(), "Found() true on zero state")
	testutils.ErrorIs(t, s.open(nil), project.ErrOpeningProject, "open without found")
}

func TestMarkFoundAndOpen(t *testing.T) {
	s := &state{}
	dir := newProjectDir(t, "")
	s.markFound(dir)
	if !testutils.Assert(t, s.Found(), "Found() false after markFound") {
		t.FailNow()
	}
	_, err := s.Project()
	testutils.ErrorIs(t, err, project.ErrOpeningProject, "Project() before open")
	if !testutils.NoError(t, s.open(nil)) {
		t.FailNow()
	}
	prj, err := s.Project()
	if !testutils.NoError(t, err) || !testutils.NotNil(t, prj) {
		t.FailNow()
	}
	testutils.Equal(t, dir, prj.Dir().Path, "dir")
}

func TestOpenSeam(t *testing.T) {
	wantErr := errors.New("boom")
	var gotDir string
	s := &state{openProject: func(_ *session.Context, dir string) (*project.Project, error) {
		gotDir = dir
		return nil, wantErr
	}}
	s.markFound("/some/dir")
	testutils.ErrorIs(t, s.open(nil), wantErr, "open")
	testutils.Equal(t, "/some/dir", gotDir, "seam dir")
	_, err := s.Project()
	testutils.ErrorIs(t, err, project.ErrOpeningProject, "failed open must leave project unset")
}

func TestStateConcurrent(t *testing.T) {
	s := &state{}
	dir := newProjectDir(t, "")
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(3)
		go func() { defer wg.Done(); s.markFound(dir) }()
		go func() { defer wg.Done(); _ = s.Found(); _, _ = s.Project() }()
		go func() { defer wg.Done(); _ = s.open(nil) }()
	}
	wg.Wait()
	testutils.Assert(t, s.Found(), "not found after concurrent markFound")
	_, err := s.Project()
	testutils.NoError(t, err, "Project()")
}

func TestDisableProjectMissing(t *testing.T) {
	withGo(t, true)
	s := &state{}
	for name, fn := range map[string]func() error{
		"info":    s.disableUnlessProject,
		"lint":    s.disableLint,
		"release": s.disableRelease,
		"test":    s.disableTest,
	} {
		if err := fn(); testutils.Error(t, err, name) {
			testutils.ContainsString(t, err.Error(), "not inside a happy project", name)
		}
	}
}

func TestDisableLint(t *testing.T) {
	if err := openedState(t, "linter:\n  enabled: false\n").disableLint(); testutils.Error(t, err, "disabled") {
		testutils.ContainsString(t, err.Error(), "linting disabled", "disabled")
	}
	testutils.NoError(t, openedState(t, "linter:\n  enabled: true\n").disableLint(), "enabled")
	// found but never opened
	s := &state{}
	s.markFound(t.TempDir())
	testutils.ErrorIs(t, s.disableLint(), project.ErrOpeningProject, "unopened")
}

func TestDisableRelease(t *testing.T) {
	withGo(t, true)
	if err := openedState(t, "releaser:\n  enabled: false\n").disableRelease(); testutils.Error(t, err, "disabled") {
		testutils.ContainsString(t, err.Error(), "releaser disabled", "disabled")
	}
	testutils.NoError(t, openedState(t, "releaser:\n  enabled: true\n").disableRelease(), "enabled")
	s := openedState(t, "releaser:\n  enabled: true\n")
	withGo(t, false)
	if err := s.disableRelease(); testutils.Error(t, err, "no go") {
		testutils.ContainsString(t, err.Error(), "go toolchain not found", "no go")
	}
}

func TestDisableTest(t *testing.T) {
	s := openedState(t, "")
	withGo(t, true)
	testutils.NoError(t, s.disableTest(), "with go")
	withGo(t, false)
	if err := s.disableTest(); testutils.Error(t, err, "no go") {
		testutils.ContainsString(t, err.Error(), "go toolchain not found", "no go")
	}
}

func TestBeforeRelease(t *testing.T) {
	const both = "linter:\n  enabled: true\ntests:\n  enabled: true\n"
	const neither = "linter:\n  enabled: false\ntests:\n  enabled: false\n"
	enabled := func(s *state, key string) bool {
		prj, _ := s.Project()
		return prj.Config().Get(key).Value().Bool()
	}
	cases := []struct {
		name        string
		cfg         string
		argv        []string
		lint, tests bool
	}{
		{"no flags", both, nil, true, true},
		{"skip-lint", both, []string{"--skip-lint"}, false, true},
		{"skip-tests", both, []string{"--skip-tests"}, true, false},
		{"skip both", both, []string{"--skip-lint", "--skip-tests"}, false, false},
		{"skip but disabled stays disabled", neither, []string{"--skip-lint", "--skip-tests"}, false, false},
		{"disabled without flags stays disabled", neither, nil, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := openedState(t, tc.cfg)
			if !testutils.NoError(t, s.beforeRelease(nil, releaseArgs(t, tc.argv...))) {
				t.FailNow()
			}
			testutils.Equal(t, tc.lint, enabled(s, "linter.enabled"), "linter.enabled")
			testutils.Equal(t, tc.tests, enabled(s, "tests.enabled"), "tests.enabled")
		})
	}
	// project not open
	testutils.ErrorIs(t, (&state{}).beforeRelease(nil, releaseArgs(t)), project.ErrOpeningProject, "unopened")
}

func TestDoReleaseArgumentOrder(t *testing.T) {
	cases := []struct {
		argv          []string
		dirty, remote bool
	}{
		{nil, false, false},
		{[]string{"--dirty"}, true, false},
		{[]string{"--skip-remote-checks"}, false, true},
		{[]string{"--dirty", "--skip-remote-checks"}, true, true},
	}
	for _, tc := range cases {
		s := openedState(t, "")
		calls := 0
		s.release = func(_ *session.Context, prj *project.Project, dirty, remote bool) error {
			calls++
			testutils.NotNil(t, prj, "nil project")
			testutils.Assert(t, dirty == tc.dirty && remote == tc.remote,
				"argv %v: dirty=%v remote=%v, want %v %v", tc.argv, dirty, remote, tc.dirty, tc.remote)
			return nil
		}
		if !testutils.NoError(t, s.doRelease(nil, releaseArgs(t, tc.argv...))) {
			t.FailNow()
		}
		testutils.Equal(t, 1, calls, "release call count")
	}
	wantErr := errors.New("release failed")
	s := openedState(t, "")
	s.release = func(*session.Context, *project.Project, bool, bool) error { return wantErr }
	testutils.ErrorIs(t, s.doRelease(nil, releaseArgs(t)), wantErr)
	testutils.ErrorIs(t, (&state{}).doRelease(nil, releaseArgs(t)), project.ErrOpeningProject, "unopened")
}

func TestCommandConstructors(t *testing.T) {
	s := &state{}
	for name, c := range map[string]interface{ Name() string }{
		"info":     s.cmdProjectInfo(),
		"lint":     s.cmdProjectLint(),
		"release":  s.cmdProjectRelease(),
		"test":     s.cmdProjectTest(),
		"projects": cmdProjects(),
	} {
		if name != "projects" {
			testutils.Equal(t, name, c.Name(), "name")
		}
	}
}

func TestInfoTable(t *testing.T) {
	s := openedState(t, "linter:\n  enabled: true\n")
	prj, err := s.Project()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	out, err := infoTable(prj)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	for _, want := range []string{"dir.path", prj.Dir().Path, "dir.has_config_file", "config.linter.enabled", "Schema version"} {
		testutils.ContainsString(t, out, want, "output missing %q", want)
	}
}

func TestDiscover(t *testing.T) {
	dir := newProjectDir(t, "")
	sub := filepath.Join(dir, "a", "b")
	if !testutils.NoError(t, os.MkdirAll(sub, 0o755)) {
		t.FailNow()
	}
	s := &state{}
	if !testutils.NoError(t, s.discover(nil, sub)) {
		t.FailNow()
	}
	if !testutils.Assert(t, s.Found(), "project not found from subdirectory") {
		t.FailNow()
	}
	prj, err := s.Project()
	if testutils.NoError(t, err) && testutils.NotNil(t, prj) {
		testutils.Equal(t, dir, prj.Dir().Path, "project dir")
	}

	// No project: no error, not found, Project() still errors.
	none := &state{}
	if !testutils.NoError(t, none.discover(nil, t.TempDir())) {
		t.FailNow()
	}
	testutils.Assert(t, !none.Found(), "Found() for dir without project")

}

func TestDiscoverOpenFailureIsDeferred(t *testing.T) {
	dir := newProjectDir(t, "")
	wantErr := errors.New("preferences provided key(foo) not found")
	bad := &state{openProject: func(*session.Context, string) (*project.Project, error) { return nil, wantErr }}
	testutils.NoError(t, bad.discover(nil, dir), "discover must not fail the app")
	testutils.Assert(t, bad.Found(), "Found()")
	err := bad.disableUnlessProject()
	if testutils.ErrorIs(t, err, wantErr, "disableUnlessProject") {
		testutils.ContainsString(t, err.Error(), "key(foo)")
	}
	_, err = bad.Project()
	testutils.ErrorIs(t, err, wantErr, "Project()")
	testutils.ErrorIs(t, err, project.ErrOpeningProject, "Project()")
}
