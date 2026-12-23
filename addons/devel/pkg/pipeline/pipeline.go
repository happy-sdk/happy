// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

// Package pipeline holds the release, lint, test and verify tasks of a
// project. The project itself, its detection and its configuration come from
// the workspace addon, addons/workspace/pkg/project.
package pipeline

import (
	"path/filepath"
	"sync"

	"github.com/happy-sdk/happy/addons/devel/pkg/gomodule"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/sdk/session"
)

const (
	// ConfigFileName is the default name of the project file.
	ConfigFileName = project.DefaultFileName
	// ConfigVersion is the newest project file schema version this build reads.
	ConfigVersion = project.ConfigVersion
	// ConfigVersionMin is the oldest project file schema version this build
	// still reads.
	ConfigVersionMin = project.ConfigVersionMin
)

var (
	// Error is wrapped by the errors of the project.
	Error = project.Error
	// ErrOpeningProject is wrapped by the errors of opening a project.
	ErrOpeningProject = project.ErrOpeningProject
)

// Project is an opened project with the release, lint, test and verify
// tasks. The core project is embedded, so Dir and Config are its.
type Project struct {
	*project.Project

	mu        sync.Mutex
	gomodules []*gomodule.Package
	dist      string
}

// Open opens the project at dir. Without Options it detects projects the way
// devel does (DefaultFinder) and reads the sections of devel
// (ProjectExtensions). Options that name no extensions get those as well.
func Open(sess *session.Context, dir string, opts ...project.Options) (*Project, error) {
	opt := project.Options{Finder: DefaultFinder()}
	if len(opts) > 0 {
		opt = opts[len(opts)-1]
	}
	if opt.Extensions == nil {
		opt.Extensions = ProjectExtensions(opt.MetaDir)
	}
	core, err := project.Open(sess, dir, opt)
	if err != nil {
		return nil, err
	}
	return Wrap(core), nil
}

// Wrap adds the tasks to an opened core project.
func Wrap(core *project.Project) *Project {
	return &Project{
		Project: core,
		dist:    filepath.Join(core.Dir().Path, core.Config().Get("releaser.dist").String()),
	}
}

// Dist returns the release output directory.
func (prj *Project) Dist() string { return prj.dist }

// GoModules returns the Go modules of the project, found once.
func (prj *Project) GoModules(sess *session.Context) ([]*gomodule.Package, error) {
	prj.mu.Lock()
	defer prj.mu.Unlock()

	if prj.gomodules != nil {
		return prj.gomodules, nil
	}

	modules, err := gomodule.LoadAll(sess, prj.Dir().Path)
	if err != nil {
		return nil, err
	}

	prj.gomodules = modules
	return modules, nil
}
