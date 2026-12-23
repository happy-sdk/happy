// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package project

import (
	"fmt"
	"log/slog"
	"os"
	"sync"

	"github.com/happy-sdk/happy/lib/scm/gitutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
	"github.com/happy-sdk/happy/sdk/session"
	"go.yaml.in/yaml/v4"
)

const (
	// DefaultMetaDir is the name of the meta directory when Options names none.
	DefaultMetaDir = ".happy"
	// ConfigVersion is the newest project file schema version this build reads.
	ConfigVersion = version.Version("v1.0.0")
	// ConfigVersionMin is the oldest project file schema version this build
	// still reads. Files between it and ConfigVersion are accepted.
	ConfigVersionMin = version.Version("v1.0.0")
)

var (
	// ErrOpeningProject is wrapped by the errors of opening a project.
	ErrOpeningProject = fmt.Errorf("%w: opening project", Error)
)

// Options says how Open finds and reads a project. The zero value is the
// default project file name, no extra detector and the default meta
// directory.
type Options struct {
	// Finder detects the project and names its project file.
	Finder Finder
	// MetaDir is the name of the meta directory, which the defaults of the
	// agent files and of the release output directory live in. Empty means
	// DefaultMetaDir.
	MetaDir string
}

// Project is an opened project: its directory and its configuration.
type Project struct {
	mu  sync.RWMutex
	dir DirInfo
	cnf *settings.Profile
}

// New returns a Project of an already detected directory and an already
// loaded configuration.
func New(dir DirInfo, cnf *settings.Profile) *Project {
	return &Project{dir: dir, cnf: cnf}
}

// Open detects the project at dir and loads its configuration. Without
// Options it uses the defaults; with several, the last one counts.
func Open(sess *session.Context, dir string, opts ...Options) (*Project, error) {
	var opt Options
	if len(opts) > 0 {
		opt = opts[len(opts)-1]
	}
	dirInfo, found, err := opt.Finder.Detect(dir)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("no project found at %s", dir)
	}

	prj := &Project{dir: dirInfo}

	if err := prj.loadConfig(sess, opt.metaDir()); err != nil {
		return nil, err
	}
	return prj, nil
}

func (o Options) metaDir() string {
	if o.MetaDir == "" {
		return DefaultMetaDir
	}
	return o.MetaDir
}

// Config returns the configuration of the project.
func (prj *Project) Config() *settings.Profile {
	prj.mu.RLock()
	defer prj.mu.RUnlock()
	return prj.cnf
}

// SetConfig replaces the configuration of the project.
func (prj *Project) SetConfig(cnf *settings.Profile) {
	prj.mu.Lock()
	defer prj.mu.Unlock()
	prj.cnf = cnf
}

// Dir returns what detection found about the directory of the project.
func (prj *Project) Dir() DirInfo {
	prj.mu.RLock()
	defer prj.mu.RUnlock()
	return prj.dir
}

func (prj *Project) loadConfig(sess *session.Context, metaDir string) (err error) {
	cnf := &Config{metaDir: metaDir}

	if prj.dir.HasGit {
		cnf.Git, err = gitutils.LoadConfig(sess, prj.dir.Path)
		if err != nil {
			return err
		}
	}

	cnfBp, err := cnf.Blueprint()
	if err != nil {
		return err
	}

	cnfSchema, err := cnfBp.Schema("project", ConfigVersion)
	if err != nil {
		return err
	}

	var sources []settings.Source
	if prj.dir.HasConfigFile {
		data, err := os.ReadFile(prj.dir.ConfigFile)
		if err != nil {
			return err
		}
		var tree map[string]any
		if err := yaml.Unmarshal(data, &tree); err != nil {
			sess.Log().Error(
				err.Error(),
				slog.String("path", prj.dir.ConfigFile))
			return err
		}
		if err := checkConfigVersion(tree); err != nil {
			sess.Log().Error(
				err.Error(),
				slog.String("path", prj.dir.ConfigFile))
			return err
		}
		delete(tree, "version")
		pref, err := cnfSchema.Decode(tree)
		if err != nil {
			sess.Log().Error(
				err.Error(),
				slog.String("path", prj.dir.ConfigFile))
			return err
		}
		sources = append(sources, settings.Source{Name: "project", Preferences: pref})
	}

	cnfProfile, err := cnfSchema.LayeredProfile("latest", sources...)
	if err != nil {
		sess.Log().Error(
			err.Error(),
			slog.String("path", prj.dir.ConfigFile))
		return err
	}

	prj.cnf = cnfProfile
	return nil
}

// checkConfigVersion requires the file to name the schema version it was
// written for, and that version to be within [ConfigVersionMin, ConfigVersion].
func checkConfigVersion(tree map[string]any) error {
	raw, ok := tree["version"]
	if !ok {
		return fmt.Errorf("%w: key \"version\" is missing", settings.ErrPreferences)
	}
	str, ok := raw.(string)
	if !ok {
		return fmt.Errorf("%w: key \"version\": want string, got %T", settings.ErrPreferences, raw)
	}
	ver, err := version.Parse(str)
	if err != nil {
		return fmt.Errorf("%w: key \"version\": %w", settings.ErrPreferences, err)
	}
	if version.Compare(ver, ConfigVersionMin) < 0 || version.Compare(ver, ConfigVersion) > 0 {
		return fmt.Errorf("%w: key \"version\": schema supports versions %s to %s, file has version %s", settings.ErrPreferences, ConfigVersionMin, ConfigVersion, ver)
	}
	return nil
}
