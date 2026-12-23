// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

// Package state holds what the project commands share: the project found
// from the working directory and the reason a project is not available. It is
// internal to the devel addon; binaries reach it through the addon's API.
package state

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/session"
)

// State is the project of the current directory. It is safe for concurrent use.
type State struct {
	mu  sync.RWMutex
	prj *pipeline.Project

	dir     string
	found   bool
	openErr error // why the project found at dir could not be opened

	// options names the project file and the meta directory, as the
	// workspace addon is configured. The zero value is the defaults of devel.
	options project.Options
	// openProject opens the project at dir. nil means pipeline.Open with
	// options.
	openProject func(sess *session.Context, dir string) (*pipeline.Project, error)
}

// New returns a State that opens projects with options.
func New(options project.Options) *State {
	return &State{options: options}
}

// finder returns the finder of the options, or the one of devel when the
// options name none.
func (s *State) finder() project.Finder {
	if s.options.Finder.File == "" && s.options.Finder.Detector == nil {
		return pipeline.DefaultFinder()
	}
	return s.options.Finder
}

// Project returns the project of the working directory. It wraps
// pipeline.ErrOpeningProject, and the cause when there is one, if there is none.
func (s *State) Project() (*pipeline.Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.prj == nil {
		if s.openErr != nil {
			return nil, fmt.Errorf("%w: %w", pipeline.ErrOpeningProject, s.openErr)
		}
		return nil, pipeline.ErrOpeningProject
	}
	return s.prj, nil
}

// Found reports whether a project directory was found from the working directory.
func (s *State) Found() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.found
}

func (s *State) markFound(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.dir = dir
	s.found = true
}

func (s *State) open(sess *session.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.found {
		openFn := s.openProject
		if openFn == nil {
			opts := s.options
			openFn = func(sess *session.Context, dir string) (*pipeline.Project, error) {
				return pipeline.Open(sess, dir, opts)
			}
		}
		prj, err := openFn(sess, s.dir)
		if err != nil {
			s.openErr = err
			return err
		}
		s.prj = prj
		s.openErr = nil
		return nil
	}
	return pipeline.ErrOpeningProject
}

// Discover looks for a project from wd and, when one is found, opens it.
// Neither not finding a project nor failing to open one is an error here:
// commands that need a project gate themselves via DisableUnlessProject and
// report the cause, so project-independent commands keep working.
func (s *State) Discover(sess *session.Context, wd string) error {
	return s.discover(sess, wd)
}

func (s *State) discover(sess *session.Context, wd string) error {
	dir, found, err := s.finder().FindProjectDir(wd)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	s.markFound(dir)
	_ = s.open(sess) // the error is kept in s.openErr
	return nil
}

// BeforeAlways applies the --wd flag and discovers the project to work on.
func (s *State) BeforeAlways(sess *session.Context, args action.Args) error {
	if args.Flag("wd").Present() {
		wd, err := AbsWorkDir(args.Flag("wd").String())
		if err != nil {
			return err
		}

		if err := sess.Opts().Set("app.fs.path.wd", wd); err != nil {
			return err
		}
	}

	return s.discover(sess, sess.Get("app.fs.path.wd").String())
}

// AbsWorkDir resolves the --wd value to an absolute path of an existing directory.
func AbsWorkDir(raw string) (string, error) {
	wd, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	if err := checkWorkDir(wd); err != nil {
		return "", err
	}
	return wd, nil
}

// checkWorkDir returns an error unless dir is an existing directory.
func checkWorkDir(dir string) error {
	fi, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("invalid --wd: %w", err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("invalid --wd: %s is not a directory", dir)
	}
	return nil
}

// DisableUnlessProject is the shared first check of project command Disable
// funcs. It must run before any call to Project(). The error names the cause:
// a project that was found but could not be opened, or no project at all.
func (s *State) DisableUnlessProject() error {
	s.mu.RLock()
	openErr := s.openErr
	s.mu.RUnlock()
	if openErr != nil {
		return fmt.Errorf("%w: cannot open project: %w", pipeline.Error, openErr)
	}
	if !s.Found() {
		return fmt.Errorf("%w: not inside a happy project (no project found from the working directory)", pipeline.Error)
	}
	return nil
}

// RequireGo returns an error naming the missing go toolchain.
func RequireGo() error {
	if _, err := exec.LookPath("go"); err != nil {
		return fmt.Errorf("go toolchain not found in PATH: %w", err)
	}
	return nil
}
