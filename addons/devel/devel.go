// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package devel

import (
	"errors"
	"fmt"
	"slices"

	"github.com/happy-sdk/happy/addons/devel/internal/cmd"
	"github.com/happy-sdk/happy/addons/devel/internal/state"
	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/addons/workspace"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/addons/workspace/pkg/projects"
	"github.com/happy-sdk/happy/pkg/devel/goutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/pkg/version"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/addon"
	"github.com/happy-sdk/happy/sdk/cli"
	"github.com/happy-sdk/happy/sdk/session"
)

var (
	Error = errors.New("devel")
)

type Settings struct {
	// Projects holds the project discovery settings as they were saved
	// under "devel.projects.*" before discovery moved to the workspace
	// addon. They stay declared so that saved preferences still load, and
	// a value set here still applies: discovery reads it in preference to
	// the "workspace.projects.*" one.
	//
	// Deprecated: set the discovery settings in the workspace addon's
	// Settings.
	Projects projects.Settings `key:"projects"`
}

func (s *Settings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

// ProjectDetector is the rule that a Go module that depends on happy is a
// project. Pass it as workspace.Config.ProjectDetector; the workspace addon
// itself knows no such rule.
func ProjectDetector(dir string) (version.Version, bool, error) {
	return goutils.DependsOnHappy(dir)
}

// Config is what a binary gives the devel addon. The zero value switches on
// every feature, so each switch is a "No" field: a feature is on unless the
// binary turns it off.
//
// A feature that is off registers no command and adds no section to the
// project file, so a project file that has the section is refused with the
// unknown key named.
type Config struct {
	// Settings are the settings devel owns. The names of the files come from
	// the workspace addon, not from here.
	Settings Settings
	// NoRelease switches off the release feature: the release command and
	// the "releaser", "changelog" and "deps" sections of the project file.
	NoRelease bool
	// NoTest switches off the test feature: the test command and the "tests" section.
	NoTest bool
	// NoLint switches off the lint feature: the lint command and the "linter" section.
	NoLint bool
	// NoInfo switches off the info feature. It has no project file section.
	NoInfo bool
}

// sections returns the keys of the project file sections the switches enable.
func (c Config) sections() []string {
	var keys []string
	if !c.NoRelease {
		keys = append(keys, pipeline.KeyReleaser, pipeline.KeyChangelog, pipeline.KeyDeps)
	}
	if !c.NoTest {
		keys = append(keys, pipeline.KeyTests)
	}
	if !c.NoLint {
		keys = append(keys, pipeline.KeyLinter)
	}
	return keys
}

// Devel is the devel addon and the project of the current directory. Create
// it with New, give Addon to WithAddons, WorkDirFlag to WithFlags and
// BeforeAlways to the application's BeforeAlways: the application then knows
// the project the commands work on.
type Devel struct {
	addon *addon.Addon
	state *state.State
	cnf   Config
}

// New creates the devel addon. It takes the names of the files from ws, adds
// the project file sections of the enabled features to it and sets its rule
// that a Go module that depends on happy is a project. It fails, naming the
// key, when a section conflicts with one of the binary's own, and when ws
// already has a project detector. Create it before the workspace addon's
// Finder or ProjectRegistry are read, and before the application runs.
func New(ws *workspace.Addon, cnf Config) (*Devel, error) {
	if ws == nil {
		return nil, fmt.Errorf("%w: no workspace addon", Error)
	}
	keys := cnf.sections()
	for _, ext := range pipeline.ProjectExtensions(ws.MetaDir()) {
		if !slices.Contains(keys, ext.Key()) {
			continue
		}
		if err := ws.ExtendProject(ext); err != nil {
			return nil, fmt.Errorf("%w: %w", Error, err)
		}
	}
	if err := ws.SetProjectDetector(ProjectDetector); err != nil {
		return nil, fmt.Errorf("%w: %w", Error, err)
	}
	st := state.New(project.Options{
		Finder:     ws.Finder(),
		MetaDir:    ws.MetaDir(),
		Extensions: ws.ProjectRegistry().Extensions(),
	})
	s := cnf.Settings
	api := NewAPI()
	a := addon.New("Devel").
		WithConfig(addon.Config{
			Slug: "devel",
		}).
		WithSettings(&s).
		ProvideAPI(api).
		OnRegister(func(sess session.Register) error {
			return nil
		})
	if !cnf.NoInfo {
		a.ProvideCommands(cmd.Info(st))
	}
	if !cnf.NoLint {
		a.ProvideCommands(cmd.Lint(st))
	}
	if !cnf.NoRelease {
		a.ProvideCommands(cmd.Release(st))
	}
	if !cnf.NoTest {
		a.ProvideCommands(cmd.Test(st))
	}
	return &Devel{addon: a, state: st, cnf: cnf}, nil
}

// Addon returns the addon to give to WithAddons. It provides the commands the
// Config switches on that need no wiring in the binary.
func (d *Devel) Addon() *addon.Addon { return d.addon }

// WorkDirFlag returns the --wd flag, the directory the project is looked for
// from. Give it to the application's WithFlags.
func (d *Devel) WorkDirFlag() varflag.FlagCreateFunc {
	return cli.NewStringFlag("wd", ".", "Working directory")
}

// BeforeAlways applies --wd and discovers the project to work on. Give it to
// the application's BeforeAlways. Not finding a project, or failing to open
// one, is not an error: commands that need a project are disabled and say why.
func (d *Devel) BeforeAlways(sess *session.Context, args action.Args) error {
	return d.state.BeforeAlways(sess, args)
}

// Project returns the project of the current directory. Before BeforeAlways
// has run, or when there is none or it cannot be opened, the error wraps
// pipeline.ErrOpeningProject.
func (d *Devel) Project() (*pipeline.Project, error) { return d.state.Project() }

// Found reports whether a project directory was found from the working directory.
func (d *Devel) Found() bool { return d.state.Found() }

// DisableUnlessProject returns nil when a project is open, and otherwise the
// cause: no project from the working directory, or the error of its project
// file. It is the first check of the Disable func of a project command.
func (d *Devel) DisableUnlessProject() error { return d.state.DisableUnlessProject() }

// RequireGo returns an error unless the go toolchain is in PATH. It is a
// check for the Disable func of commands that run go.
func RequireGo() error { return state.RequireGo() }

// Addon returns the devel addon alone, for a binary that does not use the
// project of the current directory itself. See New.
func Addon(ws *workspace.Addon, cnf Config) (*addon.Addon, error) {
	d, err := New(ws, cnf)
	if err != nil {
		return nil, err
	}
	return d.Addon(), nil
}
