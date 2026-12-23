// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/cli/command"
	"github.com/happy-sdk/happy/sdk/session"
)

// newProjectDir writes a minimal .happy.yaml (plus extra yaml) into a temp dir.
func newProjectDir(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	body := "version: \"1\"\n" + extra
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, pipeline.ConfigFileName), []byte(body), 0o600)) {
		t.FailNow()
	}
	return dir
}

// stubSource stands for the project of the current directory, as the devel
// addon provides it.
type stubSource struct {
	prj   *pipeline.Project
	found bool
}

func (f stubSource) Project() (*pipeline.Project, error) {
	if f.prj == nil {
		return nil, pipeline.ErrOpeningProject
	}
	return f.prj, nil
}

func (f stubSource) DisableUnlessProject() error {
	if !f.found {
		return fmt.Errorf("%w: not inside a happy project (no project found from the working directory)", pipeline.Error)
	}
	return nil
}

// openedState returns a source with the project opened.
func openedState(t *testing.T, extra string) stubSource {
	t.Helper()
	prj, err := pipeline.Open(nil, newProjectDir(t, extra), project.Options{})
	if !testutils.NoError(t, err, "open") {
		t.FailNow()
	}
	return stubSource{prj: prj, found: true}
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

func TestDisableProjectMissing(t *testing.T) {
	withGo(t, true)
	s := stubSource{}
	for name, fn := range map[string]func(Source) error{
		"lint":    disableLint,
		"release": disableRelease,
		"test":    disableTest,
	} {
		if err := fn(s); testutils.Error(t, err, name) {
			testutils.ContainsString(t, err.Error(), "not inside a happy project", name)
		}
	}
}

func TestDisableLint(t *testing.T) {
	if err := disableLint(openedState(t, "linter:\n  enabled: false\n")); testutils.Error(t, err, "disabled") {
		testutils.ContainsString(t, err.Error(), "linting disabled", "disabled")
	}
	testutils.NoError(t, disableLint(openedState(t, "linter:\n  enabled: true\n")), "enabled")
	// found but never opened
	s := stubSource{found: true}
	testutils.ErrorIs(t, disableLint(s), pipeline.ErrOpeningProject, "unopened")
}

func TestDisableRelease(t *testing.T) {
	withGo(t, true)
	if err := disableRelease(openedState(t, "releaser:\n  enabled: false\n")); testutils.Error(t, err, "disabled") {
		testutils.ContainsString(t, err.Error(), "releaser disabled", "disabled")
	}
	testutils.NoError(t, disableRelease(openedState(t, "releaser:\n  enabled: true\n")), "enabled")
	s := openedState(t, "releaser:\n  enabled: true\n")
	withGo(t, false)
	if err := disableRelease(s); testutils.Error(t, err, "no go") {
		testutils.ContainsString(t, err.Error(), "go toolchain not found", "no go")
	}
}

func TestDisableTest(t *testing.T) {
	s := openedState(t, "")
	withGo(t, true)
	testutils.NoError(t, disableTest(s), "with go")
	withGo(t, false)
	if err := disableTest(s); testutils.Error(t, err, "no go") {
		testutils.ContainsString(t, err.Error(), "go toolchain not found", "no go")
	}
}

func TestBeforeRelease(t *testing.T) {
	const both = "linter:\n  enabled: true\ntests:\n  enabled: true\n"
	const neither = "linter:\n  enabled: false\ntests:\n  enabled: false\n"
	enabled := func(s stubSource, key string) bool {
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
			if !testutils.NoError(t, beforeRelease(s, releaseArgs(t, tc.argv...))) {
				t.FailNow()
			}
			testutils.Equal(t, tc.lint, enabled(s, "linter.enabled"), "linter.enabled")
			testutils.Equal(t, tc.tests, enabled(s, "tests.enabled"), "tests.enabled")
		})
	}
	// project not open
	testutils.ErrorIs(t, beforeRelease(stubSource{}, releaseArgs(t)), pipeline.ErrOpeningProject, "unopened")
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
		fn := func(_ *session.Context, prj *pipeline.Project, dirty, remote bool) error {
			calls++
			testutils.NotNil(t, prj, "nil project")
			testutils.Assert(t, dirty == tc.dirty && remote == tc.remote,
				"argv %v: dirty=%v remote=%v, want %v %v", tc.argv, dirty, remote, tc.dirty, tc.remote)
			return nil
		}
		if !testutils.NoError(t, doRelease(s, fn, nil, releaseArgs(t, tc.argv...))) {
			t.FailNow()
		}
		testutils.Equal(t, 1, calls, "release call count")
	}
	wantErr := errors.New("release failed")
	s := openedState(t, "")
	fail := func(*session.Context, *pipeline.Project, bool, bool) error { return wantErr }
	testutils.ErrorIs(t, doRelease(s, fail, nil, releaseArgs(t)), wantErr)
	testutils.ErrorIs(t, doRelease(stubSource{}, nil, nil, releaseArgs(t)), pipeline.ErrOpeningProject, "unopened")
}

func TestCommandConstructors(t *testing.T) {
	s := stubSource{}
	for name, c := range map[string]*command.Command{
		"lint":    Lint(s),
		"release": Release(s),
		"test":    Test(s),
	} {
		testutils.Equal(t, name, c.Name(), "name")
	}
}

func TestActionsWithoutProject(t *testing.T) {
	s := stubSource{}
	testutils.ErrorIs(t, doLint(s, nil), pipeline.ErrOpeningProject, "lint")
	testutils.ErrorIs(t, doTest(s, nil), pipeline.ErrOpeningProject, "test")
}

func TestCommandGates(t *testing.T) {
	s := stubSource{}
	for name, err := range map[string]error{
		"lint":    disableLint(s),
		"release": disableRelease(s),
		"test":    disableTest(s),
	} {
		testutils.ErrorIs(t, err, pipeline.Error, name)
	}

	withGo(t, true)
	ok := openedState(t, "linter:\n  enabled: true\nreleaser:\n  enabled: true\n")
	testutils.NoError(t, disableLint(ok), "lint")
	testutils.NoError(t, disableRelease(ok), "release")
	testutils.NoError(t, disableTest(ok), "test")

	off := openedState(t, "linter:\n  enabled: false\nreleaser:\n  enabled: false\n")
	testutils.ErrorIs(t, disableLint(off), pipeline.Error, "lint disabled")
	testutils.ErrorIs(t, disableRelease(off), pipeline.Error, "release disabled")
}
