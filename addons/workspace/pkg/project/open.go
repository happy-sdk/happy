// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package project

import (
	"fmt"
	"log/slog"
	"os"
	"reflect"
	"slices"
	"sync"

	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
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

// CoreKeys are the top-level keys of the project file that the workspace
// addon owns. An extension cannot take one.
var CoreKeys = []string{"version", "ignore", "agent", "git"}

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
	// Extensions are the sections of the project file besides the core ones
	// (version, ignore, agent, git). A key that is neither a core key nor
	// the key of an extension is refused with the "unknown key" error. Each
	// Open works on its own copy of an extension. Check the set with
	// wsfile.NewRegistry first: Open does not report a conflict with a core
	// key other than by refusing to open the project.
	Extensions []wsfile.Extension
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

	if err := prj.loadConfig(sess, opt.metaDir(), opt.Extensions); err != nil {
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

func (prj *Project) loadConfig(sess *session.Context, metaDir string, exts []wsfile.Extension) (err error) {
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

	for _, ext := range exts {
		// Extend refuses a key that is a group but not one that is a plain
		// setting such as "version", so the core keys are checked here.
		if slices.Contains(CoreKeys, ext.Key()) {
			return fmt.Errorf("%w: key %q is a key of the project file itself", wsfile.ErrExtension, ext.Key())
		}
		cp, err := copyExtension(ext)
		if err != nil {
			return err
		}
		if err := cnfBp.Extend(ext.Key(), cp); err != nil {
			return fmt.Errorf("%w: project file section %q: %w", wsfile.ErrExtension, ext.Key(), err)
		}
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

// copyExtension returns a shallow copy of ext, so that one Open does not
// change the defaults another one starts from.
func copyExtension(ext wsfile.Extension) (wsfile.Extension, error) {
	rv := reflect.ValueOf(ext)
	switch {
	case !rv.IsValid():
	case rv.Kind() == reflect.Struct:
		return ext, nil // already a copy
	case rv.Kind() == reflect.Pointer && !rv.IsNil() && rv.Elem().Kind() == reflect.Struct:
		cp := reflect.New(rv.Type().Elem())
		cp.Elem().Set(rv.Elem())
		return cp.Interface().(wsfile.Extension), nil
	}
	return nil, fmt.Errorf("%w: extension %T is not a struct or a non-nil pointer to one", wsfile.ErrExtension, ext)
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
