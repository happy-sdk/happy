// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package project

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/happy-sdk/happy/addons/devel/pkg/gomodule"
	wsproject "github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/lib/scm/gitutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
	"github.com/happy-sdk/happy/sdk/session"
	"go.yaml.in/yaml/v4"
)

const (
	// ConfigFileName is the default name of the project file.
	ConfigFileName = wsproject.DefaultFileName
	// ConfigVersion is the newest project file schema version this build reads.
	ConfigVersion = version.Version("v1.0.0")
	// ConfigVersionMin is the oldest project file schema version this build
	// still reads. Files between it and ConfigVersion are accepted.
	ConfigVersionMin = version.Version("v1.0.0")
)

var (
	Error             = errors.New("project")
	ErrOpeningProject = fmt.Errorf("%w: opening project", Error)
)

type Project struct {
	mu        sync.RWMutex
	dir       DirInfo
	cnf       *settings.Profile
	gomodules []*gomodule.Package
	dist      string
}

func Open(sess *session.Context, dir string) (*Project, error) {
	dirInfo, found, err := Detect(dir)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("no project found at %s", dir)
	}

	prj := &Project{dir: dirInfo}

	if err := prj.loadConfig(sess); err != nil {
		return nil, err
	}

	prj.dist = filepath.Join(prj.dir.Path, prj.cnf.Get("releaser.dist").String())

	return prj, nil
}

func (prj *Project) Config() *settings.Profile {
	prj.mu.RLock()
	defer prj.mu.RUnlock()
	return prj.cnf
}

func (prj *Project) Dir() DirInfo {
	prj.mu.RLock()
	defer prj.mu.RUnlock()
	return prj.dir
}

func (prj *Project) Dist() string {
	prj.mu.RLock()
	defer prj.mu.RUnlock()
	return prj.dist
}

func (prj *Project) GoModules(sess *session.Context) ([]*gomodule.Package, error) {
	prj.mu.Lock()
	defer prj.mu.Unlock()

	if prj.gomodules != nil {
		return prj.gomodules, nil
	}

	modules, err := gomodule.LoadAll(sess, prj.dir.Path)
	if err != nil {
		return nil, err
	}

	prj.gomodules = modules
	return modules, nil
}

func (prj *Project) loadConfig(sess *session.Context) (err error) {
	cnf := &Config{}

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
