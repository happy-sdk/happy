// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package state

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/session"
)

func newProjectDir(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	body := "version: \"1\"\n" + extra
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, pipeline.ConfigFileName), []byte(body), 0o600)) {
		t.FailNow()
	}
	return dir
}

// openedState returns a state with the project at dir found and opened.

func TestProjectBeforeOpen(t *testing.T) {
	s := New(project.Options{})
	prj, err := s.Project()
	testutils.ErrorIs(t, err, pipeline.ErrOpeningProject, "Project() want ErrOpeningProject")
	testutils.Nil(t, prj, "Project() must be nil")
	testutils.Assert(t, !s.Found(), "Found() true on zero state")
	testutils.ErrorIs(t, s.open(nil), pipeline.ErrOpeningProject, "open without found")
}

func TestMarkFoundAndOpen(t *testing.T) {
	s := New(project.Options{})
	dir := newProjectDir(t, "")
	s.markFound(dir)
	if !testutils.Assert(t, s.Found(), "Found() false after markFound") {
		t.FailNow()
	}
	_, err := s.Project()
	testutils.ErrorIs(t, err, pipeline.ErrOpeningProject, "Project() before open")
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
	s := &State{openProject: func(_ *session.Context, dir string) (*pipeline.Project, error) {
		gotDir = dir
		return nil, wantErr
	}}
	s.markFound("/some/dir")
	testutils.ErrorIs(t, s.open(nil), wantErr, "open")
	testutils.Equal(t, "/some/dir", gotDir, "seam dir")
	_, err := s.Project()
	testutils.ErrorIs(t, err, pipeline.ErrOpeningProject, "failed open must leave project unset")
}

func TestStateConcurrent(t *testing.T) {
	s := New(project.Options{})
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

func TestDiscover(t *testing.T) {
	dir := newProjectDir(t, "")
	sub := filepath.Join(dir, "a", "b")
	if !testutils.NoError(t, os.MkdirAll(sub, 0o755)) {
		t.FailNow()
	}
	s := New(project.Options{})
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
	none := New(project.Options{})
	if !testutils.NoError(t, none.discover(nil, t.TempDir())) {
		t.FailNow()
	}
	testutils.Assert(t, !none.Found(), "Found() for dir without project")

}

func TestDiscoverOpenFailureIsDeferred(t *testing.T) {
	dir := newProjectDir(t, "")
	wantErr := errors.New("preferences provided key(foo) not found")
	bad := &State{openProject: func(*session.Context, string) (*pipeline.Project, error) { return nil, wantErr }}
	testutils.NoError(t, bad.discover(nil, dir), "discover must not fail the app")
	testutils.Assert(t, bad.Found(), "Found()")
	err := bad.DisableUnlessProject()
	if testutils.ErrorIs(t, err, wantErr, "DisableUnlessProject") {
		testutils.ContainsString(t, err.Error(), "key(foo)")
	}
	_, err = bad.Project()
	testutils.ErrorIs(t, err, wantErr, "Project()")
	testutils.ErrorIs(t, err, pipeline.ErrOpeningProject, "Project()")
}

func TestDisableReasons(t *testing.T) {
	s := New(project.Options{})
	if err := s.DisableUnlessProject(); testutils.Error(t, err, "expected project-not-found reason") {
		testutils.ContainsString(t, err.Error(), "not inside a happy project")
	}
	s.markFound(t.TempDir())
	testutils.NoError(t, s.DisableUnlessProject())
}

func TestCheckWorkDir(t *testing.T) {
	dir := t.TempDir()
	testutils.NoError(t, checkWorkDir(dir), "dir")
	if err := checkWorkDir(dir + "/nonexistent"); testutils.Error(t, err, "missing dir") {
		testutils.ContainsString(t, err.Error(), "--wd")
	}
	f := dir + "/file"
	if !testutils.NoError(t, os.WriteFile(f, nil, 0o600)) {
		t.FailNow()
	}
	if err := checkWorkDir(f); testutils.Error(t, err, "file") {
		testutils.ContainsString(t, err.Error(), "not a directory")
	}
}

func TestAbsWorkDir(t *testing.T) {
	dir := t.TempDir()
	if !testutils.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755)) {
		return
	}
	t.Chdir(dir)
	wd, err := AbsWorkDir("sub")
	if testutils.NoError(t, err, "relative") {
		testutils.Assert(t, filepath.IsAbs(wd), "not absolute: %s", wd)
		testutils.Equal(t, "sub", filepath.Base(wd))
	}
	if !testutils.NoError(t, os.WriteFile("file", nil, 0o600)) {
		return
	}
	_, err = AbsWorkDir("file")
	if testutils.Error(t, err, "file") {
		testutils.ContainsString(t, err.Error(), "not a directory")
	}
	_, err = AbsWorkDir("missing")
	if testutils.Error(t, err, "missing") {
		testutils.ContainsString(t, err.Error(), "--wd")
	}
}

func TestDisableUnlessProjectMissing(t *testing.T) {
	s := New(project.Options{})
	if err := s.DisableUnlessProject(); testutils.Error(t, err) {
		testutils.ErrorIs(t, err, pipeline.Error)
		testutils.ContainsString(t, err.Error(), "not inside a happy project")
	}
}
