// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/happy-sdk/happy/addons/devel/project"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/session"
)

// newProjectDir writes a minimal .happy.yaml (plus extra yaml) into a temp dir.
func newProjectDir(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	body := "version: \"1\"\n" + extra
	if err := os.WriteFile(filepath.Join(dir, project.ConfigFileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// openedState returns a state with the project at dir found and opened.
func openedState(t *testing.T, extra string) *state {
	t.Helper()
	s := &state{}
	s.markFound(newProjectDir(t, extra))
	if err := s.open(nil); err != nil {
		t.Fatalf("open: %v", err)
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
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func releaseArgs(t *testing.T, argv ...string) action.Args {
	t.Helper()
	fs, err := varflag.NewFlagSet("release", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"skip-lint", "skip-tests", "skip-remote-checks", "dirty"} {
		f, err := varflag.Bool(name, false, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := fs.Add(f); err != nil {
			t.Fatal(err)
		}
	}
	if err := fs.Parse(append([]string{"release"}, argv...)); err != nil {
		t.Fatal(err)
	}
	return action.NewArgs(fs)
}

func TestProjectBeforeOpen(t *testing.T) {
	s := &state{}
	prj, err := s.Project()
	if !errors.Is(err, project.ErrOpeningProject) || prj != nil {
		t.Errorf("Project() = %v, %v; want ErrOpeningProject", prj, err)
	}
	if s.Found() {
		t.Error("Found() true on zero state")
	}
	if err := s.open(nil); !errors.Is(err, project.ErrOpeningProject) {
		t.Errorf("open without found = %v", err)
	}
}

func TestMarkFoundAndOpen(t *testing.T) {
	s := &state{}
	dir := newProjectDir(t, "")
	s.markFound(dir)
	if !s.Found() {
		t.Fatal("Found() false after markFound")
	}
	if _, err := s.Project(); !errors.Is(err, project.ErrOpeningProject) {
		t.Errorf("Project() before open = %v", err)
	}
	if err := s.open(nil); err != nil {
		t.Fatal(err)
	}
	prj, err := s.Project()
	if err != nil || prj == nil {
		t.Fatalf("Project() = %v, %v", prj, err)
	}
	if prj.Dir().Path != dir {
		t.Errorf("dir = %q, want %q", prj.Dir().Path, dir)
	}
}

func TestOpenSeam(t *testing.T) {
	wantErr := errors.New("boom")
	var gotDir string
	s := &state{openProject: func(_ *session.Context, dir string) (*project.Project, error) {
		gotDir = dir
		return nil, wantErr
	}}
	s.markFound("/some/dir")
	if err := s.open(nil); !errors.Is(err, wantErr) {
		t.Errorf("open = %v, want %v", err, wantErr)
	}
	if gotDir != "/some/dir" {
		t.Errorf("seam dir = %q", gotDir)
	}
	if _, err := s.Project(); !errors.Is(err, project.ErrOpeningProject) {
		t.Errorf("failed open must leave project unset, got %v", err)
	}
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
	if !s.Found() {
		t.Error("not found after concurrent markFound")
	}
	if _, err := s.Project(); err != nil {
		t.Errorf("Project(): %v", err)
	}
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
		err := fn()
		if err == nil || !strings.Contains(err.Error(), "not inside a happy project") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestDisableLint(t *testing.T) {
	if err := openedState(t, "linter:\n  enabled: false\n").disableLint(); err == nil ||
		!strings.Contains(err.Error(), "linting disabled") {
		t.Errorf("disabled: got %v", err)
	}
	if err := openedState(t, "linter:\n  enabled: true\n").disableLint(); err != nil {
		t.Errorf("enabled: got %v", err)
	}
	// found but never opened
	s := &state{}
	s.markFound(t.TempDir())
	if err := s.disableLint(); !errors.Is(err, project.ErrOpeningProject) {
		t.Errorf("unopened: got %v", err)
	}
}

func TestDisableRelease(t *testing.T) {
	withGo(t, true)
	if err := openedState(t, "releaser:\n  enabled: false\n").disableRelease(); err == nil ||
		!strings.Contains(err.Error(), "releaser disabled") {
		t.Errorf("disabled: got %v", err)
	}
	if err := openedState(t, "releaser:\n  enabled: true\n").disableRelease(); err != nil {
		t.Errorf("enabled: got %v", err)
	}
	s := openedState(t, "releaser:\n  enabled: true\n")
	withGo(t, false)
	if err := s.disableRelease(); err == nil || !strings.Contains(err.Error(), "go toolchain not found") {
		t.Errorf("no go: got %v", err)
	}
}

func TestDisableTest(t *testing.T) {
	s := openedState(t, "")
	withGo(t, true)
	if err := s.disableTest(); err != nil {
		t.Errorf("with go: %v", err)
	}
	withGo(t, false)
	if err := s.disableTest(); err == nil || !strings.Contains(err.Error(), "go toolchain not found") {
		t.Errorf("no go: got %v", err)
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
			if err := s.beforeRelease(nil, releaseArgs(t, tc.argv...)); err != nil {
				t.Fatal(err)
			}
			if got := enabled(s, "linter.enabled"); got != tc.lint {
				t.Errorf("linter.enabled = %v, want %v", got, tc.lint)
			}
			if got := enabled(s, "tests.enabled"); got != tc.tests {
				t.Errorf("tests.enabled = %v, want %v", got, tc.tests)
			}
		})
	}
	// project not open
	if err := (&state{}).beforeRelease(nil, releaseArgs(t)); !errors.Is(err, project.ErrOpeningProject) {
		t.Errorf("unopened: got %v", err)
	}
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
			if prj == nil {
				t.Error("nil project")
			}
			if dirty != tc.dirty || remote != tc.remote {
				t.Errorf("argv %v: dirty=%v remote=%v, want %v %v", tc.argv, dirty, remote, tc.dirty, tc.remote)
			}
			return nil
		}
		if err := s.doRelease(nil, releaseArgs(t, tc.argv...)); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Errorf("release called %d times", calls)
		}
	}
	wantErr := errors.New("release failed")
	s := openedState(t, "")
	s.release = func(*session.Context, *project.Project, bool, bool) error { return wantErr }
	if err := s.doRelease(nil, releaseArgs(t)); !errors.Is(err, wantErr) {
		t.Errorf("got %v", err)
	}
	if err := (&state{}).doRelease(nil, releaseArgs(t)); !errors.Is(err, project.ErrOpeningProject) {
		t.Errorf("unopened: got %v", err)
	}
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
		if name != "projects" && c.Name() != name {
			t.Errorf("name = %q, want %q", c.Name(), name)
		}
	}
}

func TestInfoTable(t *testing.T) {
	s := openedState(t, "linter:\n  enabled: true\n")
	prj, err := s.Project()
	if err != nil {
		t.Fatal(err)
	}
	out, err := infoTable(prj)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"dir.path", prj.Dir().Path, "dir.has_config_file", "config.linter.enabled", "Schema version"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestDiscover(t *testing.T) {
	dir := newProjectDir(t, "")
	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &state{}
	if err := s.discover(nil, sub); err != nil {
		t.Fatal(err)
	}
	if !s.Found() {
		t.Fatal("project not found from subdirectory")
	}
	prj, err := s.Project()
	if err != nil || prj.Dir().Path != dir {
		t.Errorf("Project() = %v, %v; want dir %s", prj, err, dir)
	}

	// No project: no error, not found, Project() still errors.
	none := &state{}
	if err := none.discover(nil, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if none.Found() {
		t.Error("Found() for dir without project")
	}

	// Open failure is propagated.
	wantErr := errors.New("open failed")
	bad := &state{openProject: func(*session.Context, string) (*project.Project, error) { return nil, wantErr }}
	if err := bad.discover(nil, dir); !errors.Is(err, wantErr) {
		t.Errorf("got %v", err)
	}
}
