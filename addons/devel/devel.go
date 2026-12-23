// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package devel

import (
	"errors"

	"github.com/happy-sdk/happy/addons/devel/projects"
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

func Addon(s Settings) *addon.Addon {
	api := NewAPI()
	return addon.New("Devel").
		WithConfig(addon.Config{
			Slug: "devel",
		}).
		WithSettings(&s).
		ProvideAPI(api).
		OnRegister(func(sess session.Register) error {
			return nil
		})
}
