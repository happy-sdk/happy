// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package devel

import (
	"errors"
	"fmt"
	"slices"

	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/addons/devel/projects"
	"github.com/happy-sdk/happy/addons/workspace"
	"github.com/happy-sdk/happy/pkg/devel/goutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
	"github.com/happy-sdk/happy/sdk/addon"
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
	// NoRelease switches off the release feature: the "releaser",
	// "changelog" and "deps" sections of the project file.
	NoRelease bool
	// NoTest switches off the test feature: the "tests" section.
	NoTest bool
	// NoLint switches off the lint feature: the "linter" section.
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

// Addon returns the devel addon. It takes the names of the files from ws,
// adds the project file sections of the enabled features to it and sets its
// rule that a Go module that depends on happy is a project. It fails, naming
// the key, when a section conflicts with one of the binary's own, and when ws
// already has a project detector. Create it before the workspace addon's
// Finder or ProjectRegistry are read, and before the application runs.
func Addon(ws *workspace.Addon, cnf Config) (*addon.Addon, error) {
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
	s := cnf.Settings
	api := NewAPI()
	return addon.New("Devel").
		WithConfig(addon.Config{
			Slug: "devel",
		}).
		WithSettings(&s).
		ProvideAPI(api).
		OnRegister(func(sess session.Register) error {
			return nil
		}), nil
}
