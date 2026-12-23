// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package workspace

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/addons/workspace/pkg/projects"
	"github.com/happy-sdk/happy/pkg/settings"
)

// Default names of the files and the directory of a workspace.
const (
	// DefaultMarker is the default name of the workspace marker file.
	DefaultMarker = ".happy-workspace.yaml"
	// DefaultProjectFile is the default name of the project file.
	DefaultProjectFile = ".happy.yaml"
	// DefaultMetaDir is the default name of the meta directory. It holds the
	// agent files and the default release output directory.
	DefaultMetaDir = project.DefaultMetaDir
)

// ErrConfig is wrapped by every error about the Config given to New.
var ErrConfig = errors.New("workspace config")

// Settings names the files and the directory of a workspace.
//
// The names decide how a file is parsed, so they are set in code by the
// binary and nowhere else: they are not saved, and a preference or the
// config command does not change them. An empty name means the default.
//
// The fields carry no mutation tag, so the settings are immutable: a setting
// marked "once" without save would still take a value from a saved
// preference.
type Settings struct {
	// Marker is the file name of the workspace marker.
	Marker settings.String `key:"marker" default:".happy-workspace.yaml" desc:"File name of the workspace marker"`
	// ProjectFile is the file name of the project file.
	ProjectFile settings.String `key:"project_file" default:".happy.yaml" desc:"File name of the project file"`
	// MetaDir is the name of the meta directory.
	MetaDir settings.String `key:"meta_dir" default:".happy" desc:"Name of the meta directory"`
	// Projects configures project discovery: the search paths, the paths to
	// ignore and the cache of the project list. Unlike the names these are
	// preferences: they are saved, and a binary only gives the defaults.
	Projects projects.Settings `key:"projects"`
}

// Blueprint implements settings.Settings.
func (s Settings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

// names returns the names with the defaults filled in, checked as plain
// file and directory names.
func (s Settings) names() (marker, projectFile, metaDir string, err error) {
	marker, err = plainName("marker", string(s.Marker), DefaultMarker)
	if err != nil {
		return
	}
	projectFile, err = plainName("project file", string(s.ProjectFile), DefaultProjectFile)
	if err != nil {
		return
	}
	metaDir, err = plainName("meta directory", string(s.MetaDir), DefaultMetaDir)
	if err != nil {
		return
	}
	if marker == projectFile {
		return "", "", "", fmt.Errorf("%w: marker and project file are both %q", ErrConfig, marker)
	}
	if metaDir == marker || metaDir == projectFile {
		return "", "", "", fmt.Errorf("%w: meta directory %q has the name of a file", ErrConfig, metaDir)
	}
	return
}

// plainName returns def for an empty v, and v when it is a plain name: not
// blank, not "." or "..", with no path separator and not absolute.
func plainName(what, v, def string) (string, error) {
	if v == "" {
		return def, nil
	}
	if strings.TrimSpace(v) == "" || v == "." || v == ".." ||
		strings.ContainsAny(v, `/\`) || filepath.Base(v) != v || filepath.IsAbs(v) {
		return "", fmt.Errorf("%w: %s %q is not a plain file name", ErrConfig, what, v)
	}
	return v, nil
}
