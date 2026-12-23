// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package workspace

import (
	"fmt"
	"slices"
	"sync"

	"github.com/happy-sdk/happy/addons/workspace/internal/cmd"
	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/addons/workspace/pkg/projects"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/addon"
	"github.com/happy-sdk/happy/sdk/api"
	"github.com/happy-sdk/happy/sdk/cli/command"
)

// Config is everything a binary gives the workspace addon.
type Config struct {
	// Settings names the marker file, the project file and the meta
	// directory. Empty names are the defaults.
	Settings Settings
	// WorkspaceExtensions are the sections of the workspace file the binary
	// adds.
	WorkspaceExtensions []wsfile.Extension
	// ProjectExtensions are the sections of the project file the binary adds.
	ProjectExtensions []wsfile.Extension
	// ProjectDetector is an extra rule that makes a directory a project,
	// besides having the project file or being a git repository. It is nil
	// by default: the core knows no such rule. An addon for a toolchain sets
	// it, for example "a Go module that depends on a given library".
	ProjectDetector project.Detector
	// LegacyProjectsKeys is the prefix of the options an earlier release
	// kept the discovery settings under. A value set there still applies.
	// Empty means there is none.
	LegacyProjectsKeys string
	// DisableProjectsCommand removes the "projects" command. It is on by
	// default.
	DisableProjectsCommand bool
	// DisableWorkspaceCommand removes the "workspace" command. It is on by
	// default.
	DisableWorkspaceCommand bool
	// InitAtTopLevel also mounts "init" at the top level of the binary. It
	// does exactly what "workspace init" does. It is off by default.
	InitAtTopLevel bool
	// AllowNonEmptyInit lets "init" create a workspace in a directory that
	// already has entries. By default "init" refuses a directory that is not
	// empty, before it asks or writes anything.
	AllowNonEmptyInit bool
}

// projectsKeyPrefix is where the addon's "projects" settings group appears
// in the runtime options.
const projectsKeyPrefix = projects.DefaultKeyPrefix

// projectCoreKeys are the top-level keys of the project file that belong to
// the workspace addon. An extension cannot take one.
var projectCoreKeys = project.CoreKeys

// Addon is the workspace addon before it is registered. Create it with New;
// New reports every conflict between names and extensions, before any file is
// read.
type Addon struct {
	marker, projectFile, metaDir string
	noWorkspaceCmd, topLevelInit bool
	noProjectsCmd                bool
	allowNonEmptyInit            bool
	legacyKeys                   string
	projectSettings              projects.Settings
	finder                       project.Finder
	projectsAPI                  *projects.API

	mu         sync.RWMutex
	wsExts     []wsfile.Extension
	projExts   []wsfile.Extension
	wsRegistry *wsfile.Registry
	projReg    *wsfile.Registry
}

// New checks cnf and returns the addon. It fails when a name is not a plain
// name, when an extension is nil or malformed, when an extension takes a key
// of the file itself and when two extensions of one file have the same key.
// The error names the key.
func New(cnf Config) (*Addon, error) {
	marker, projectFile, metaDir, err := cnf.Settings.names()
	if err != nil {
		return nil, err
	}
	a := &Addon{
		marker: marker, projectFile: projectFile, metaDir: metaDir,
		noWorkspaceCmd: cnf.DisableWorkspaceCommand, topLevelInit: cnf.InitAtTopLevel,
		noProjectsCmd:     cnf.DisableProjectsCommand,
		allowNonEmptyInit: cnf.AllowNonEmptyInit,
		legacyKeys:        cnf.LegacyProjectsKeys,
		projectSettings:   cnf.Settings.Projects,
		finder:            project.Finder{File: projectFile, Detector: cnf.ProjectDetector},
	}
	a.projectsAPI = projects.New(projects.Config{
		Finder:          a.finder,
		KeyPrefix:       projectsKeyPrefix,
		LegacyKeyPrefix: cnf.LegacyProjectsKeys,
	})
	if a.wsRegistry, err = wsfile.NewRegistry(wsfile.Reserved(wsfile.CoreKeys()), cnf.WorkspaceExtensions...); err != nil {
		return nil, fmt.Errorf("workspace file: %w", err)
	}
	if a.projReg, err = wsfile.NewRegistry(projectCoreKeys, cnf.ProjectExtensions...); err != nil {
		return nil, fmt.Errorf("project file: %w", err)
	}
	a.wsExts = slices.Clone(cnf.WorkspaceExtensions)
	a.projExts = slices.Clone(cnf.ProjectExtensions)
	return a, nil
}

// ExtendProject adds a section to the project file. It is for addons that
// extend the workspace addon they depend on. The error names the key; on an
// error nothing is added. Call it before the application runs.
func (a *Addon) ExtendProject(ext wsfile.Extension) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	exts := append(slices.Clone(a.projExts), ext)
	reg, err := wsfile.NewRegistry(projectCoreKeys, exts...)
	if err != nil {
		return fmt.Errorf("project file: %w", err)
	}
	a.projExts, a.projReg = exts, reg
	return nil
}

// SetProjectDetector sets the extra rule that makes a directory a project. It
// is for addons that extend the workspace addon they depend on; the same rule
// can be given as Config.ProjectDetector. It fails when a rule is already set.
// Call it before the application runs.
func (a *Addon) SetProjectDetector(d project.Detector) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.finder.Detector != nil {
		return fmt.Errorf("%w: a project detector is already set", ErrConfig)
	}
	a.finder.Detector = d
	a.projectsAPI.SetDetector(d)
	return nil
}

// Finder returns the finder that detects projects with the project file name
// and the detector of the Config.
func (a *Addon) Finder() project.Finder { return a.finder }

// Projects returns the API that lists the projects.
func (a *Addon) Projects() *projects.API { return a.projectsAPI }

// Marker is the file name of the workspace marker.
func (a *Addon) Marker() string { return a.marker }

// ProjectFile is the file name of the project file.
func (a *Addon) ProjectFile() string { return a.projectFile }

// MetaDir is the name of the meta directory.
func (a *Addon) MetaDir() string { return a.metaDir }

// Format returns the format of the workspace file with the extensions of the
// binary.
func (a *Addon) Format() wsfile.Format {
	return wsfile.Format{Marker: a.marker, Registry: a.wsRegistry}
}

// ProjectRegistry returns the checked extensions of the project file,
// including those added with ExtendProject.
func (a *Addon) ProjectRegistry() *wsfile.Registry {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.projReg
}

// API is what other code gets from the application with
// happy.API[*workspace.API](sess).
type API struct {
	api.Provider
	owner *Addon
}

// Marker is the file name of the workspace marker.
func (a *API) Marker() string { return a.owner.Marker() }

// ProjectFile is the file name of the project file.
func (a *API) ProjectFile() string { return a.owner.ProjectFile() }

// MetaDir is the name of the meta directory.
func (a *API) MetaDir() string { return a.owner.MetaDir() }

// Finder returns the finder that detects projects.
func (a *API) Finder() project.Finder { return a.owner.Finder() }

// Projects returns the API that lists the projects.
func (a *API) Projects() *projects.API { return a.owner.Projects() }

// Format is the format of the workspace file.
func (a *API) Format() wsfile.Format { return a.owner.Format() }

// ProjectRegistry returns the checked extensions of the project file.
func (a *API) ProjectRegistry() *wsfile.Registry { return a.owner.ProjectRegistry() }

// Addon returns the addon to give to WithAddons. It registers the settings,
// the API and the commands the Config switches on.
func (a *Addon) Addon() *addon.Addon {
	keys := projectsKeyPrefix
	if a.legacyKeys != "" {
		keys = a.legacyKeys
	}
	env := cmd.Env{Format: a.Format(), Projects: a.projectsAPI, ProjectsKeyPrefix: keys, AllowNonEmptyInit: a.allowNonEmptyInit}
	var cmds []*command.Command
	if !a.noWorkspaceCmd {
		cmds = append(cmds, cmd.Workspace(env))
	}
	if !a.noProjectsCmd {
		cmds = append(cmds, cmd.Projects(env))
	}
	if a.topLevelInit {
		cmds = append(cmds, cmd.Init(env))
	}
	return addon.New("Workspace").
		WithConfig(addon.Config{Slug: "workspace"}).
		WithSettings(&Settings{
			Marker:      settings.String(a.marker),
			ProjectFile: settings.String(a.projectFile),
			MetaDir:     settings.String(a.metaDir),
			Projects:    a.projectSettings,
		}).
		ProvideAPI(&API{owner: a}).
		ProvideCommands(cmds...)
}
