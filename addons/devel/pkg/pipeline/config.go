// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package pipeline

import (
	"os"
	"os/exec"
	"path/filepath"

	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/settings"
)

// The sections of the project file that belong to devel. Each is an
// extension of the project file: a binary that wants them passes
// ProjectExtensions in workspace.Config.ProjectExtensions. An application with
// only the workspace addon refuses these keys as unknown.
const (
	// KeyReleaser is the top-level key of the releaser section.
	KeyReleaser = "releaser"
	// KeyLinter is the top-level key of the linter section.
	KeyLinter = "linter"
	// KeyTests is the top-level key of the tests section.
	KeyTests = "tests"
	// KeyChangelog is the top-level key of the changelog section.
	KeyChangelog = "changelog"
	// KeyDeps is the top-level key of the deps section.
	KeyDeps = "deps"
)

// ProjectExtensions returns the project file sections of devel: releaser,
// linter, tests, changelog and deps. metaDir is the name of the meta
// directory the default release output directory lives in; empty means the
// default.
func ProjectExtensions(metaDir string) []wsfile.Extension {
	if metaDir == "" {
		metaDir = project.DefaultMetaDir
	}
	return []wsfile.Extension{
		&ReleaserConfig{metaDir: metaDir},
		&LinterConfig{},
		&TestsConfig{},
		&ChangelogConfig{},
		&DependenciesConfig{},
	}
}

// Key implements wsfile.Extension.
func (*LinterConfig) Key() string { return KeyLinter }

// Key implements wsfile.Extension.
func (*TestsConfig) Key() string { return KeyTests }

// Key implements wsfile.Extension.
func (*ChangelogConfig) Key() string { return KeyChangelog }

// Key implements wsfile.Extension.
func (*ReleaserConfig) Key() string { return KeyReleaser }

// Key implements wsfile.Extension.
func (*DependenciesConfig) Key() string { return KeyDeps }

type LinterConfig struct {
	Enabled      settings.Bool            `key:"enabled,save" default:"false" mutation:"mutable"`
	GolangCILint LinterGolangCILintConfig `key:"golangci-lint"`
}

func (c *LinterConfig) Blueprint() (*settings.Blueprint, error) {
	// Run the nested detection first: settings.New(c) below snapshots field
	// values, so c.Enabled must be settled before it is called.
	if _, err := c.GolangCILint.Blueprint(); err != nil {
		return nil, err
	}
	if c.GolangCILint.Enabled {
		c.Enabled = true
	}
	bp, err := settings.New(c)
	if err != nil {
		return nil, err
	}
	return bp, nil
}

type LinterGolangCILintConfig struct {
	Enabled settings.Bool   `key:"enabled,save" default:"false"`
	Path    settings.String `key:"path,save" default:""`
	// Disable lists linter/analyzer names to pass to golangci-lint's
	// --disable flag. Meant for temporary workarounds (e.g. an upstream
	// analyzer that's currently broken on a given toolchain), not permanent
	// project lint policy.
	Disable settings.StringSlice `key:"disable,save"`
}

func (c *LinterGolangCILintConfig) Blueprint() (*settings.Blueprint, error) {
	golangciLint, err := exec.LookPath("golangci-lint")
	if err == nil {
		if golangciLint != "" {
			c.Path = settings.String(golangciLint)
		}
		if c.Path != "" {
			c.Enabled = true
		}
	} else {
		gloangciLintBinGh, isSet := os.LookupEnv("GITHUB_WORKSPACE")
		if isSet {
			c.Path = settings.String(filepath.Join(gloangciLintBinGh, "bin", "golangci-lint"))
			c.Enabled = true
		}
	}

	return settings.New(c)
}

type TestsConfig struct {
	Enabled settings.Bool `key:"enabled,save" default:"false" mutation:"mutable"`
}

func (t *TestsConfig) Blueprint() (*settings.Blueprint, error) {
	_, err := exec.LookPath("go")
	if err == nil {
		t.Enabled = true
	}
	return settings.New(t)
}

// ChangelogConfig toggles whether the releaser generates a changelog at
// all. It's a project-level release-pipeline setting, not something the
// reusable lib/changelog package itself needs to know about.
type ChangelogConfig struct {
	Disabled settings.Bool `key:"disabled,save" default:"false"`
}

func (c *ChangelogConfig) Blueprint() (*settings.Blueprint, error) {
	return settings.New(c)
}

type ReleaserConfig struct {
	// metaDir is the name of the meta directory the default of Dist lives
	// in. It is not a key of the file.
	metaDir string

	Enabled settings.Bool `key:"enabled,save" default:"false"`
	// Dist is the releaser's working/build directory, relative to the
	// project root - historically a plain "dist" dir, now living under the
	// shared meta directory (".happy" by default) alongside happyctl's other own files.
	Dist   settings.String      `key:"dist,save"`
	Bump   ReleaserBumpConfig   `key:"bump"`
	Verify ReleaserVerifyConfig `key:"verify"`
}

func (c *ReleaserConfig) Blueprint() (*settings.Blueprint, error) {
	// The default names a path in the meta directory the binary named,
	// joined with "/" because the paths are written the same on every system.
	if c.Dist == "" {
		meta := c.metaDir
		if meta == "" {
			meta = project.DefaultMetaDir
		}
		c.Dist = settings.String(meta + "/build")
	}
	return settings.New(c)
}

// ReleaserBumpConfig controls how a breaking change or a Go version sync
// (see gomodule.Package.SyncGoVersion) advances a package's version -
// letting a project follow a compatibility policy other than plain semver,
// e.g. jumping straight to the next full-hundred minor instead of bumping
// major (see gomodule.BumpKind/BumpStrategy for the exact semantics).
type ReleaserBumpConfig struct {
	// Kind is "major" or "minor": which version component a breaking
	// change or Go version sync bumps.
	Kind settings.String `key:"kind,save" default:"major"`
	// Strategy is "single" (+1), "hundred" (next full x00), or "thousand"
	// (next full x000): how far Kind's component advances.
	Strategy settings.String `key:"strategy,save" default:"single"`
}

func (c *ReleaserBumpConfig) Blueprint() (*settings.Blueprint, error) {
	return settings.New(c)
}

// ReleaserVerifyConfig controls the release pipeline's final sanity check:
// after tagging and pushing, re-build and re-test each released module with
// go.work disabled, so its own go.mod is resolved against the tags that
// were just pushed instead of the on-disk workspace source every earlier
// step (lint, test, go mod tidy) resolves through. go.work makes every
// module in a monorepo satisfy its sibling imports from local source
// regardless of what its own go.mod actually requires, so nothing earlier
// in Release proves a downstream consumer - or this repo's own modules,
// used outside the workspace - can actually build against what was just
// tagged. Enabled by default: the point of the release command succeeding
// is that the maintainer can trust the published versions actually work
// together.
type ReleaserVerifyConfig struct {
	Enabled settings.Bool `key:"enabled,save" default:"false"`
}

// Blueprint sets Enabled to true unless a saved preference already overrode
// it - settings.Bool fields may only declare a "false" struct-tag default,
// so "on by default" has to be established here in code instead, the same
// way TestsConfig.Blueprint auto-detects a "go" binary.
func (c *ReleaserVerifyConfig) Blueprint() (*settings.Blueprint, error) {
	c.Enabled = true
	return settings.New(c)
}

type DependenciesConfig struct {
	Latest DependenciesGoConfig `key:"go"`
}

func (c *DependenciesConfig) Blueprint() (*settings.Blueprint, error) {
	return settings.New(c)
}

type DependenciesGoConfig struct {
	Latest settings.StringSlice `key:"latest,save"`
}

func (c *DependenciesGoConfig) Blueprint() (*settings.Blueprint, error) {
	return settings.New(c)
}
