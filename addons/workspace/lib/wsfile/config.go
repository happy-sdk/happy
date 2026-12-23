// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package wsfile

import (
	"fmt"
	"math"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// DefaultMarker is the default workspace marker name, deliberately distinct
// from the default project file name. A workspace root must never be mistaken
// for a project: project detection keys on ".happy.yaml", and a marker sharing
// that name would make every workspace root look like a project.
const DefaultMarker = ".happy-workspace.yaml"

// Version is the only marker schema version understood.
const Version = "1"

// RepoPlaceholder is substituted with a repository name in Org.Remote.
const RepoPlaceholder = "{repo}"

// Default layout values.
//
// DefaultRepos is applied on load when the marker omits layout.repos.
// DefaultScratch is NOT applied on load: an empty layout.scratch means "no
// scratch directory". It is only supplied by Default() and by workspace
// initialization (the scratch flag of init).
const (
	// DefaultRepos is the default directory of the checkouts.
	DefaultRepos = "src"
	// DefaultScratch is the default name of the scratch directory.
	DefaultScratch = "workspace"
)

// Config is the contents of the workspace marker.
//
// Everything except Version is optional: a marker containing only a version
// gets the default layout.repos ("src") and no scratch directory. Only
// layout.repos is defaulted on load; Default() and initialization supply the
// scratch directory (DefaultScratch). It is parsed as plain YAML rather than through
// pkg/settings because Repos is a list of objects, which the settings schema
// cannot express - preferences are flattened to map[string]string before
// validation, so only scalars and string slices survive.
type Config struct {
	Version string `yaml:"version"`
	Org     Org    `yaml:"org,omitempty"`
	Layout  Layout `yaml:"layout,omitempty"`
	Agents  Agents `yaml:"agents,omitempty"`
	// Repos are the repositories this workspace expects. It is optional and
	// advisory: checkouts present on disk are discovered whether or not they
	// are listed, and listing one that is absent is what lets clone and doctor
	// say something useful about it.
	Repos []Repo `yaml:"repos,omitempty"`
	// HQ configures happy-hq, the virtual maintainers of this workspace. It is
	// a section of this file, rather than a file of its own, because it is about
	// this workspace and nothing else: who the owner is, which repositories the
	// agents work on, and how much they may use.
	HQ HQ `yaml:"hq,omitempty"`
}

// HQ is the happy-hq section of the workspace file.
type HQ struct {
	// Owner is who every agent commit is made as: author, committer and sign-off.
	Owner Owner `yaml:"owner,omitempty"`
	// Repos are the repositories the agents work on, highest priority first. A
	// name is one of Config.Repos.
	Repos []string `yaml:"repos,omitempty"`
	// Data is the directory, below layout.repos, of happy-hq's data repository:
	// the charter, the goals, the task board. It defaults to happy-hq-data.
	Data string `yaml:"data,omitempty"`
	// Limits keep the agents from using more than the owner wants.
	Limits HQLimits `yaml:"limits,omitempty"`
	// Model is the model of agent sessions; empty uses the account's default.
	Model string `yaml:"model,omitempty"`
}

// Owner is the person the agents work on behalf of.
type Owner struct {
	Name  string `yaml:"name,omitempty"`
	Email string `yaml:"email,omitempty"`
}

// HQLimits bound what the agents use. A zero value means the default.
type HQLimits struct {
	// Weekly is the share of the weekly allowance, above 0 and at most 1, after
	// which a run wraps up. Default 0.8.
	Weekly float64 `yaml:"weekly,omitempty"`
	// AwaitingReview stops taking tasks when this many wait for review.
	// Default 20.
	AwaitingReview int `yaml:"awaiting_review,omitempty"`
	// Session is the wall clock limit of one agent session, a duration such as
	// 45m. Default 45m.
	Session string `yaml:"session,omitempty"`
	// Parallel is how many tasks of this workspace are worked on at once. It
	// can never be more than the machine's limit of agent sessions, which is
	// checked where the two meet. Default 1.
	Parallel int `yaml:"parallel,omitempty"`
}

// DefaultHQData is where the data repository is unless HQ.Data says otherwise.
const DefaultHQData = "happy-hq-data"

// DataDir is the data repository's directory name below layout.repos.
func (h HQ) DataDir() string {
	if h.Data == "" {
		return DefaultHQData
	}
	return h.Data
}

// Validate reports the first setting of the section that cannot work.
func (h HQ) Validate() error {
	seen := map[string]bool{}
	for i, r := range h.Repos {
		if r == "" || seen[r] {
			return fmt.Errorf("%w: hq.repos[%d] %q is empty or repeated", ErrConfig, i, r)
		}
		seen[r] = true
	}
	if h.Data != "" {
		if err := validRelDir("hq.data", h.Data); err != nil {
			return err
		}
		if strings.ContainsRune(h.Data, '/') || strings.ContainsRune(h.Data, filepath.Separator) {
			return fmt.Errorf("%w: hq.data %q must be a single path element", ErrConfig, h.Data)
		}
	}
	if math.IsNaN(h.Limits.Weekly) || h.Limits.Weekly < 0 || h.Limits.Weekly > 1 {
		return fmt.Errorf("%w: hq.limits.weekly %v must be above 0 and at most 1", ErrConfig, h.Limits.Weekly)
	}
	if h.Limits.AwaitingReview < 0 {
		return fmt.Errorf("%w: hq.limits.awaiting_review %d must not be negative", ErrConfig, h.Limits.AwaitingReview)
	}
	if h.Limits.Parallel < 0 {
		return fmt.Errorf("%w: hq.limits.parallel %d must not be negative", ErrConfig, h.Limits.Parallel)
	}
	if h.Limits.Session != "" {
		d, err := time.ParseDuration(h.Limits.Session)
		if err != nil || d < time.Minute {
			return fmt.Errorf("%w: hq.limits.session %q must be a duration of at least a minute, such as 45m", ErrConfig, h.Limits.Session)
		}
	}
	return nil
}

// Org identifies where repositories come from by default. It is optional, and
// a workspace may span several hosts by giving repositories their own remotes.
type Org struct {
	Name string `yaml:"name,omitempty"`
	// Remote is a template containing {repo}, e.g.
	// git@github.com:happy-sdk/{repo}.git
	Remote string `yaml:"remote,omitempty"`
}

// Agents is how coding agents find their way around the workspace.
//
// The split matters: Instructions is the source of truth and normally lives
// inside a cloned repository, where it is reviewed and versioned. Entrypoints
// are small generated files at the workspace root, for tools that discover
// instructions by filename rather than by reading this marker.
//
// A generated entrypoint describes only the workspace's structure - never the
// organization's conventions. Structure is stable; content is not, and a
// generated copy of someone else's guidance is a copy that drifts.
type Agents struct {
	// Instructions is the workspace's agent instructions, relative to the
	// workspace root, e.g. "src/org/AGENTS.md". Tools that understand this
	// marker read it directly.
	Instructions string `yaml:"instructions,omitempty"`
	// Entrypoints are files generated at the workspace root pointing at
	// Instructions. Defaults to DefaultEntrypoints when omitted; an explicitly
	// empty list generates none.
	//
	// It is a list, and configurable, so that a developer whose tool looks for
	// a different filename can add one locally without the workspace format
	// endorsing any particular vendor. The default is the cross-vendor
	// convention.
	Entrypoints []string `yaml:"entrypoints,omitempty"`
}

// DefaultEntrypoints is generated at the workspace root when the marker does
// not say otherwise.
var DefaultEntrypoints = []string{"AGENTS.md"}

// entrypoints resolves the configured list, distinguishing an omitted list
// (use the default) from an explicitly empty one (generate nothing).
func (a Agents) entrypoints() []string {
	if a.Entrypoints == nil {
		return DefaultEntrypoints
	}
	return a.Entrypoints
}

// Layout is where things live inside the workspace, relative to its root.
type Layout struct {
	// Repos holds checkouts. Defaults to "src".
	Repos string `yaml:"repos,omitempty"`
	// Scratch holds the developer's own notes and files. Not
	// defaulted on load: empty means the workspace has none and none is
	// created. Default() and initialization set it to DefaultScratch.
	Scratch string `yaml:"scratch,omitempty"`
}

// Repo is one expected repository.
type Repo struct {
	// Name is the repository name, used to fill Org.Remote.
	Name string `yaml:"name"`
	// Dir overrides the local directory name. Without it the directory is
	// Name, which is usually right but not always: a repository literally
	// called ".github" would otherwise become a hidden directory.
	Dir string `yaml:"dir,omitempty"`
	// Remote overrides Org.Remote for this repository, letting one workspace
	// span organizations or hosts.
	Remote string `yaml:"remote,omitempty"`
}

// LocalDir is the directory name this repository is checked out as.
func (r Repo) LocalDir() string {
	if r.Dir != "" {
		return r.Dir
	}
	return r.Name
}

// Default returns the recommended configuration, which is what an
// initialization wizard writes unless told otherwise.
func Default() Config {
	return Config{
		Version: Version,
		Layout: Layout{
			Repos:   DefaultRepos,
			Scratch: DefaultScratch,
		},
	}
}

// withDefaults fills in omitted layout values. Scratch is left alone: empty
// means "no scratch directory", which is a choice rather than an omission, and
// cannot be distinguished from unset in YAML.
func (c Config) withDefaults() Config {
	if c.Layout.Repos == "" {
		c.Layout.Repos = DefaultRepos
	}
	return c
}

// Validate reports whether the configuration is usable.
func (c Config) Validate() error { return c.validate(DefaultMarker) }

// validate is Validate for a workspace marked by the given file name.
func (c Config) validate(marker string) error {
	if c.Version != Version {
		return fmt.Errorf("%w: unsupported version %q, want %q", ErrConfig, c.Version, Version)
	}
	if err := validRelDir("layout.repos", c.Layout.Repos); err != nil {
		return err
	}
	if c.Layout.Scratch != "" {
		if err := validRelDir("layout.scratch", c.Layout.Scratch); err != nil {
			return err
		}
		repos := path.Clean(filepath.ToSlash(c.Layout.Repos))
		scratch := path.Clean(filepath.ToSlash(c.Layout.Scratch))
		switch {
		case scratch == repos:
			return fmt.Errorf("%w: layout.scratch and layout.repos are both %q", ErrConfig, c.Layout.Scratch)
		case strings.HasPrefix(scratch, repos+"/"):
			return fmt.Errorf("%w: layout.scratch %q must not be inside layout.repos %q", ErrConfig, c.Layout.Scratch, c.Layout.Repos)
		case strings.HasPrefix(repos, scratch+"/"):
			return fmt.Errorf("%w: layout.repos %q must not be inside layout.scratch %q", ErrConfig, c.Layout.Repos, c.Layout.Scratch)
		}
	}
	if c.Org.Remote != "" && !strings.Contains(c.Org.Remote, RepoPlaceholder) {
		return fmt.Errorf("%w: org.remote %q must contain %s", ErrConfig, c.Org.Remote, RepoPlaceholder)
	}
	if c.Agents.Instructions != "" {
		if err := validRelPath("agents.instructions", c.Agents.Instructions); err != nil {
			return err
		}
	}
	for i, e := range c.Agents.Entrypoints {
		field := fmt.Sprintf("agents.entrypoints[%d]", i)
		if err := validRelPath(field, e); err != nil {
			return err
		}
		if filepath.Clean(filepath.FromSlash(e)) == "." || strings.HasSuffix(e, "/") || strings.HasSuffix(e, string(filepath.Separator)) {
			return fmt.Errorf("%w: %s %q must name a file, not a directory", ErrConfig, field, e)
		}
		clean := path.Clean(filepath.ToSlash(e))
		repos := path.Clean(filepath.ToSlash(c.Layout.Repos))
		if clean == repos || strings.HasPrefix(clean, repos+"/") {
			return fmt.Errorf("%w: %s %q must not be inside layout.repos %q", ErrConfig, field, e, c.Layout.Repos)
		}
		if clean == marker || strings.HasPrefix(clean, marker+"/") {
			return fmt.Errorf("%w: %s %q must not be the workspace marker %s or below it", ErrConfig, field, e, marker)
		}
	}

	if err := c.HQ.Validate(); err != nil {
		return err
	}

	seenName := make(map[string]bool, len(c.Repos))
	seenDir := make(map[string]bool, len(c.Repos))
	for i, r := range c.Repos {
		if r.Name == "" {
			return fmt.Errorf("%w: repos[%d] has no name", ErrConfig, i)
		}
		if err := ValidRepoName(fmt.Sprintf("repos[%d].name", i), r.Name); err != nil {
			return err
		}
		if seenName[r.Name] {
			return fmt.Errorf("%w: duplicate repository %q", ErrConfig, r.Name)
		}
		seenName[r.Name] = true

		dir := r.LocalDir()
		if err := ValidRepoName(fmt.Sprintf("repos[%d].dir", i), dir); err != nil {
			return err
		}
		if seenDir[dir] {
			return fmt.Errorf("%w: two repositories both check out as %q", ErrConfig, dir)
		}
		seenDir[dir] = true

		if r.Remote == "" && c.Org.Remote == "" {
			return fmt.Errorf("%w: repository %q has no remote and org.remote is unset", ErrConfig, r.Name)
		}
	}

	for i, r := range c.HQ.Repos {
		if !seenName[r] {
			return fmt.Errorf("%w: hq.repos[%d] %q is not declared in repos", ErrConfig, i, r)
		}
	}
	return nil
}

// RemoteFor resolves the clone URL for a repository: its own remote if it has
// one, otherwise the organization template with {repo} substituted.
func (c Config) RemoteFor(name string) (string, error) {
	if err := ValidRepoName("repository name", name); err != nil {
		return "", err
	}
	for _, r := range c.Repos {
		if r.Name != name {
			continue
		}
		if r.Remote != "" {
			return r.Remote, nil
		}
		break
	}
	if c.Org.Remote == "" {
		return "", fmt.Errorf("%w: no remote for %q and org.remote is unset", ErrConfig, name)
	}
	return strings.ReplaceAll(c.Org.Remote, RepoPlaceholder, name), nil
}

// Repo returns the declared repository with the given name.
func (c Config) Repo(name string) (Repo, bool) {
	for _, r := range c.Repos {
		if r.Name == name {
			return r, true
		}
	}
	return Repo{}, false
}

// ValidRepoName rejects a repository name or directory that is empty,
// absolute, contains a path separator or "..", or starts with "-" (which git
// and other tools would parse as an option). What passes is a single, plain
// path element that stays inside the repos directory.
func ValidRepoName(field, name string) error {
	switch {
	case name == "":
		return fmt.Errorf("%w: %s must not be empty", ErrConfig, field)
	case filepath.IsAbs(name) || strings.HasPrefix(name, "/") || strings.HasPrefix(name, `\`):
		return fmt.Errorf("%w: %s %q must not be absolute", ErrConfig, field, name)
	case strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, filepath.Separator):
		return fmt.Errorf("%w: %s %q must be a single path element", ErrConfig, field, name)
	case strings.Contains(name, ".."):
		return fmt.Errorf("%w: %s %q must not contain \"..\"", ErrConfig, field, name)
	case strings.HasPrefix(name, "-"):
		return fmt.Errorf("%w: %s %q must not start with \"-\"", ErrConfig, field, name)
	case name == ".":
		return fmt.Errorf("%w: %s %q must stay inside the repos directory", ErrConfig, field, name)
	}
	return nil
}

// validRelDir rejects anything that would place a workspace directory outside
// the workspace root.
func validRelDir(field, dir string) error {
	if err := validRelPath(field, dir); err != nil {
		return err
	}
	if filepath.Clean(dir) == "." {
		return fmt.Errorf("%w: %s %q must stay inside the workspace root", ErrConfig, field, dir)
	}
	return nil
}

// validRelPath rejects anything that would resolve outside the workspace root.
func validRelPath(field, path string) error {
	if path == "" {
		return fmt.Errorf("%w: %s must not be empty", ErrConfig, field)
	}
	if filepath.IsAbs(path) {
		return fmt.Errorf("%w: %s %q must be relative to the workspace root", ErrConfig, field, path)
	}
	clean := filepath.Clean(filepath.FromSlash(path))
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%w: %s %q must stay inside the workspace root", ErrConfig, field, path)
	}
	return nil
}
