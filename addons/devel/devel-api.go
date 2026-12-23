// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package devel

import (
	"sync"

	"github.com/happy-sdk/happy/addons/devel/pkg/pipeline"
	"github.com/happy-sdk/happy/addons/workspace/pkg/projects"
	"github.com/happy-sdk/happy/sdk/api"
)

// LegacyProjectsKeyPrefix is the prefix of the options the project discovery
// settings had before they moved to the workspace addon.
const LegacyProjectsKeyPrefix = "devel.projects"

// newProjects returns project discovery that detects projects the way devel
// does and still honours the settings saved under LegacyProjectsKeyPrefix.
func newProjects() *projects.API {
	return projects.New(projects.Config{
		Finder:          pipeline.DefaultFinder(),
		LegacyKeyPrefix: LegacyProjectsKeyPrefix,
	})
}

type API struct {
	api.Provider
	mu       sync.RWMutex
	projects *projects.API
}

func NewAPI() *API {
	return &API{
		projects: newProjects(),
	}
}

func (api *API) Projects() *projects.API {
	api.mu.RLock()
	defer api.mu.RUnlock()
	return api.projects
}
