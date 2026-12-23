// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package pipeline

import (
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/devel/goutils"
)

// DirInfo describes what Detect found in a directory.
type DirInfo = project.DirInfo

// DefaultFinder returns the finder devel uses: the default project file name,
// and the rule that a Go module depending on happy is a project.
func DefaultFinder() project.Finder {
	return project.Finder{File: ConfigFileName, Detector: goutils.DependsOnHappy}
}

// IsProjectDir reports whether dir is a project root. See
// project.Finder.IsProjectDir.
func IsProjectDir(dir string, all bool) bool { return DefaultFinder().IsProjectDir(dir, all) }

// ContainsHappyConfigFile reports whether dir contains the project file.
func ContainsHappyConfigFile(dir string) (string, bool) {
	return DefaultFinder().ContainsConfigFile(dir)
}

// Detect describes dir. See project.Finder.Detect.
func Detect(dir string) (DirInfo, bool, error) { return DefaultFinder().Detect(dir) }

// FindProjectDir locates the root of a project by ascending from wd. See
// project.Finder.FindProjectDir.
func FindProjectDir(wd string) (string, bool, error) { return DefaultFinder().FindProjectDir(wd) }
