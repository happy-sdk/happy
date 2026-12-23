// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package project

import (
	"github.com/happy-sdk/happy/lib/scm/gitutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
)

// Config is the core of the project file: version, ignore, agent and git. The
// other sections are extensions a binary or an addon adds (see
// Options.Extensions). Its defaults that name a path in the meta
// directory are produced from the meta directory Open is given.
type Config struct {
	// metaDir is the name of the meta directory the defaults live in. Empty
	// means DefaultMetaDir. It is not a key of the file.
	metaDir string

	Version version.Setting `key:"version,save" default:"v1.0.0"`

	// Ignore defines project-relative paths that should be skipped by
	// tooling such as lint and test. This mirrors the top-level
	// "ignore" list in .happy.yaml.
	Ignore settings.StringSlice `key:"ignore,save"`

	Agent AgentConfig     `key:"agent"`
	Git   gitutils.Config `key:"git"`
}

// Blueprint implements settings.Settings.
func (c *Config) Blueprint() (*settings.Blueprint, error) {
	meta := c.metaDir
	if meta == "" {
		meta = DefaultMetaDir
	}
	// The defaults that name a path in the meta directory come from Go, so
	// the directory is the one the binary named. Joined with "/" because
	// the paths are written the same way on every system.
	if c.Agent.Instructions == "" {
		c.Agent.Instructions = settings.String(meta + "/AGENTS.md")
	}
	if c.Agent.Skills == "" {
		c.Agent.Skills = settings.String(meta + "/skills")
	}
	if c.Agent.MCP == "" {
		c.Agent.MCP = settings.String(meta + "/mcp.yaml")
	}
	return settings.New(c)
}

// AgentConfig points at the files a repository uses to describe itself to
// coding agents. It deliberately carries nothing but a toggle and paths; the
// structured definitions live in the files these keys point at and are parsed
// by whatever consumes them, not here.
//
// See https://github.com/happy-sdk/.github/blob/main/spec/agent-manifest.md
type AgentConfig struct {
	Enabled settings.Bool `key:"enabled,save" default:"false"`
	// Instructions is a Markdown file of repository-specific agent
	// instructions, overriding any workspace-wide equivalent.
	Instructions settings.String `key:"instructions,save"`
	// Skills is a directory of <name>/SKILL.md procedures.
	Skills settings.String `key:"skills,save"`
	// MCP declares the tools the repository exposes.
	MCP settings.String `key:"mcp,save"`
}

// Blueprint sets Enabled to true unless a saved preference already overrode it -
// settings.Bool fields may only declare a "false" struct-tag default, so "on by
// default" has to be established here in code instead, the same way
// ReleaserVerifyConfig.Blueprint does.
//
// On by default because the presence of the files above is already the opt-in
// signal: a repository that ships none of them contributes nothing regardless.
// The toggle exists so a repository that does ship them can still withhold
// them.
func (c *AgentConfig) Blueprint() (*settings.Blueprint, error) {
	c.Enabled = true
	return settings.New(c)
}
