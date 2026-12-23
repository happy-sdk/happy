// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

// Package projects forwards to the project discovery of the workspace addon,
// addons/workspace/pkg/projects.
//
// Deprecated: use github.com/happy-sdk/happy/addons/workspace/pkg/projects.
package projects

import (
	wsprojects "github.com/happy-sdk/happy/addons/workspace/pkg/projects"

	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
)

var (
	// Error is wrapped by the errors of project discovery.
	Error = wsprojects.Error
	// ErrNoProjectsFound is returned when discovery finds nothing.
	ErrNoProjectsFound = wsprojects.ErrNoProjectsFound
)

// LegacyKeyPrefix is the prefix of the options the discovery settings had
// before they moved to the workspace addon.
const LegacyKeyPrefix = "devel.projects"

// Settings configures project discovery.
type Settings = wsprojects.Settings

// API lists the projects.
type API = wsprojects.API

// New returns an API that detects projects the way devel does (the default
// project file name, a Go module that depends on happy is a project), reads
// the settings of the workspace addon, and still honours the ones saved under
// "devel.projects".
func New() *API {
	return wsprojects.New(wsprojects.Config{
		Finder:          pipeline.DefaultFinder(),
		LegacyKeyPrefix: LegacyKeyPrefix,
	})
}
