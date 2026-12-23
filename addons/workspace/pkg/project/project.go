// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

// Package project detects projects: directories that hold a project file or
// a git repository, or that a binary-supplied detector recognises.
//
// The name of the project file is not fixed here. A Finder carries it, so a
// binary decides it once and every lookup agrees. A directory that has only a
// file of another name is not a project.
package project

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/happy-sdk/happy/lib/scm/gitutils"
	"github.com/happy-sdk/happy/pkg/fsutils"
	"github.com/happy-sdk/happy/pkg/version"
)

// DefaultFileName is the file name of the project file when a Finder does
// not name one.
const DefaultFileName = ".happy.yaml"

// Error is wrapped by the errors of this package.
var Error = errors.New("project")

// Detector tells whether the directory dir is a project because of what it
// holds, besides a project file or a git repository. It reports the version
// of the dependency that makes it one (empty when the detector has no such
// thing) and whether dir is a project. A binary sets it to have its own rule,
// for example "a Go module that depends on a given library". A Finder
// without a Detector has no such rule.
type Detector func(dir string) (dependency version.Version, ok bool, err error)

// Finder finds projects. The zero value looks for DefaultFileName and has no
// Detector.
type Finder struct {
	// File is the file name of the project file. Empty means
	// DefaultFileName.
	File string
	// Detector is an extra rule that makes a directory a project. nil means
	// no extra rule.
	Detector Detector
}

// FileName returns the file name of the project file.
func (f Finder) FileName() string {
	if f.File == "" {
		return DefaultFileName
	}
	return f.File
}

// IsProjectDir reports whether dir is a project root. A directory is one if
// it contains the project file, if the Detector recognises it, or, when all
// is true, if it is a git repository.
func (f Finder) IsProjectDir(dir string, all bool) bool {
	if !fsutils.IsDir(dir) {
		return false
	}
	if _, exists := f.ContainsConfigFile(dir); exists {
		return true
	}
	if f.Detector != nil {
		if _, yes, err := f.Detector(dir); yes && err == nil {
			return true
		}
	}
	if !all {
		return false
	}
	return gitutils.IsRepository(dir)
}

// ContainsConfigFile reports whether dir contains the project file as a
// regular file. When it does, it returns the path to the file.
func (f Finder) ContainsConfigFile(dir string) (string, bool) {
	cnfFilePath := filepath.Join(dir, f.FileName())
	stat, err := os.Stat(cnfFilePath)
	if err != nil || !stat.Mode().IsRegular() {
		return "", false
	}
	return cnfFilePath, true
}

// DirInfo describes what Detect found in a directory.
type DirInfo struct {
	Path          string `json:"path"`
	HasConfigFile bool   `json:"has_config_file"`
	ConfigFile    string `json:"config_file"`
	// HappyVersion is the version the Detector reported.
	HappyVersion version.Version `json:"happy_version"`
	Version      version.Version `json:"version"`
	// DependsOnHappy is true when the Detector recognised the directory.
	DependsOnHappy bool `json:"depends_on_happy"`
	HasGit         bool `json:"has_git"`
}

// UnmarshalJSON decodes a DirInfo, treating empty version strings as unset
// (version.Version itself rejects them). Projects without a happy dependency
// or version are marshaled with empty versions.
func (d *DirInfo) UnmarshalJSON(b []byte) error {
	type plain DirInfo
	aux := struct {
		*plain
		HappyVersion string `json:"happy_version"`
		Version      string `json:"version"`
	}{plain: (*plain)(d)}
	if err := json.Unmarshal(b, &aux); err != nil {
		return err
	}
	d.HappyVersion, d.Version = "", ""
	for _, f := range []struct {
		in  string
		out *version.Version
	}{{aux.HappyVersion, &d.HappyVersion}, {aux.Version, &d.Version}} {
		if f.in == "" {
			continue
		}
		raw, err := json.Marshal(f.in)
		if err != nil {
			return err
		}
		if err := f.out.UnmarshalJSON(raw); err != nil {
			return err
		}
	}
	return nil
}

// Detect describes dir. found is true when dir has the project file, is
// recognised by the Detector, or is a git repository.
func (f Finder) Detect(dir string) (info DirInfo, found bool, err error) {
	info.Path, err = filepath.Abs(dir)
	if err != nil {
		return
	}

	info.ConfigFile, info.HasConfigFile = f.ContainsConfigFile(dir)
	if f.Detector != nil {
		info.HappyVersion, info.DependsOnHappy, err = f.Detector(dir)
		if err != nil {
			return
		}
	}

	info.Version = version.OfDir(dir)
	info.HasGit = gitutils.IsRepository(dir)

	found = info.HasConfigFile || info.DependsOnHappy || info.HasGit
	return
}

// FindProjectDir locates the root of a project by ascending from wd. It looks
// for either:
//  1. A directory containing the project file, or one the Detector
//     recognises.
//  2. A git repository marker (via gitutils.IsRepository).
//
// Returns:
//
//	dir:   absolute path to the discovered project root, or original wd if none found.
//	found: true if a project root is detected; false otherwise.
//	err:   any error encountered resolving wd to an absolute path.
//
// The search ascends parent directories until it reaches the filesystem root,
// preferring the outermost match so that a directory inside a monorepo resolves
// to the monorepo root rather than to itself.
//
// A git repository root stops that ascent. A repository checked out inside
// another repository, as in a workspace that holds each repository under a
// gitignored directory of an outer repository, is a separate project, not a
// subdirectory of the outer one. Without this boundary every project under
// such a root resolves to the outer repository, and its own project file is
// never read. Module directories within a monorepo are not repository roots,
// so monorepo detection is unaffected.
func (f Finder) FindProjectDir(wd string) (dir string, found bool, err error) {
	dir, err = filepath.Abs(wd)
	if err != nil {
		return wd, false, err
	}

	for {
		if f.IsProjectDir(dir, true) {
			if !gitutils.IsRepository(dir) {
				if pdir, found, err := f.FindProjectDir(filepath.Dir(dir)); err != nil {
					return pdir, found, err
				} else if found {
					return pdir, true, nil
				}
			}
			return dir, true, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir || dir == "/" || dir == "." {
			break
		}
		dir = parent
	}

	return wd, false, nil
}
