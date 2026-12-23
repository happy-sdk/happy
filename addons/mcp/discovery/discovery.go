// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

// Package discovery reads the agent manifests that repositories in a workspace
// ship under their .happy directory.
//
// Locating the workspace and enumerating its checkouts is addons/workspace/lib/wsfile's job;
// this package only interprets what each checkout declares. Nothing here knows
// about any specific repository, so a repository that adds a skill or a tool is
// picked up without a change to this code.
package discovery

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"go.yaml.in/yaml/v4"
)

var (
	Error           = errors.New("discovery")
	ErrInvalidValue = fmt.Errorf("%w: invalid value", Error)
)

// Default locations a repository uses when its project manifest says nothing.
const (
	DefaultInstructions = ".happy/AGENTS.md"
	DefaultSkills       = ".happy/skills"
	DefaultManifest     = ".happy/mcp.yaml"
)

// projectManifest is the repository's .happy.yaml, read leniently.
//
// happyctl validates that file against a strict schema where an unknown key is
// a hard error. Here only the agent section is wanted, so it is parsed on its
// own: a repository is not punished for carrying configuration this package
// has no opinion about, and a manifest this package cannot fully understand
// still yields its agent paths.
type projectManifest struct {
	Agent struct {
		Enabled      *bool  `yaml:"enabled"`
		Instructions string `yaml:"instructions"`
		Skills       string `yaml:"skills"`
		MCP          string `yaml:"mcp"`
	} `yaml:"agent"`
}

// Issue is a problem found while reading a repository's manifest. A repository
// with issues contributes nothing, but never stops another from loading - one
// bad file must not empty the whole server.
type Issue struct {
	Repo    string
	Path    string
	Message string
}

func (i Issue) String() string {
	if i.Path != "" {
		return fmt.Sprintf("%s: %s: %s", i.Repo, i.Path, i.Message)
	}
	return fmt.Sprintf("%s: %s", i.Repo, i.Message)
}

// Repo is one checkout and whatever agent context it declares.
type Repo struct {
	// Name is the checkout directory name.
	Name string
	// Dir is the absolute path to the checkout.
	Dir string
	// Namespace prefixes this repository's tools and skills.
	Namespace string
	// Description comes from the manifest.
	Description string
	// Instructions is the absolute path to the repository's agent
	// instructions, empty when it ships none.
	Instructions string
	// InstructionsText is the content of Instructions, read once at load
	// time, capped at MaxInstructions bytes. Serving this snapshot rather
	// than reopening the path keeps a file swapped for a symlink after
	// startup from being followed.
	InstructionsText string
	// Onboarded reports whether the repository declares any agent context.
	Onboarded bool
	// Enabled is false when the repository opts out through its project
	// manifest.
	Enabled bool

	Skills []Skill
	Tools  []Tool
	Server *ServerSpec
	Issues []Issue
}

// Load reads every checkout in the workspace, in stable order.
//
// Checkouts that are not git working trees are skipped: the workspace reports
// any directory under its repos directory, but a scratch folder someone
// dropped there is not a repository and should not be treated as one.
func Load(ws *wsfile.Workspace) ([]*Repo, error) {
	checkouts, err := ws.Checkouts()
	if err != nil {
		return nil, err
	}

	var repos []*Repo
	for _, c := range checkouts {
		if !c.IsGit {
			continue
		}
		repos = append(repos, LoadRepo(c.Dir))
	}
	sort.Slice(repos, func(i, j int) bool { return repos[i].Name < repos[j].Name })
	ResolveCollisions(repos)
	return repos, nil
}

// Names the server reserves for itself. They are duplicated from the serve and
// skills packages, which discovery cannot import; serve's tests assert they
// match what is actually registered.
const (
	BaselineNamespace = "workspace"
	BuiltinNamespace  = "builtin"
)

// BaselineTools are the tool names registered under BaselineNamespace.
var BaselineTools = []string{"repos", "skills", "skill", "instructions", "doctor"}

// ResolveCollisions records an Issue on every repository whose namespace or
// tools would shadow another's or the server's own. Repositories are expected
// in stable order: the earlier one wins, the later one is reported and (having
// an issue) contributes nothing. Baseline tools and the builtin skill
// namespace always win. Nothing is ever silently overwritten.
func ResolveCollisions(repos []*Repo) {
	owner := map[string]string{}
	for _, r := range repos {
		if len(r.Issues) > 0 {
			// Already rejected; it must not claim a namespace from a valid repo.
			continue
		}
		if r.Namespace == BuiltinNamespace {
			r.Issues = append(r.Issues, Issue{
				Repo:    r.Name,
				Message: fmt.Sprintf("namespace %q is reserved for built-in skills", r.Namespace),
			})
			continue
		}
		if first, ok := owner[r.Namespace]; ok {
			r.Issues = append(r.Issues, Issue{
				Repo:    r.Name,
				Message: fmt.Sprintf("namespace %q is already used by repository %s; set a distinct namespace in the manifest", r.Namespace, first),
			})
			continue
		}
		owner[r.Namespace] = r.Name

		if r.Namespace != BaselineNamespace {
			continue
		}
		for _, t := range r.Tools {
			for _, b := range BaselineTools {
				if t.Name == b {
					r.Issues = append(r.Issues, Issue{
						Repo:    r.Name,
						Message: fmt.Sprintf("tool %q would replace the built-in tool %s__%s", t.Name, BaselineNamespace, b),
					})
				}
			}
		}
	}
}

// LoadRepo reads one checkout. It never returns nil and never reports a hard
// error: anything wrong is recorded as an Issue so the rest of the workspace
// keeps working.
func LoadRepo(dir string) *Repo {
	name := filepath.Base(dir)
	r := &Repo{
		Name:      name,
		Dir:       dir,
		Namespace: SanitizeNamespace(name),
		Enabled:   true,
	}

	paths, issues := agentPaths(r)
	r.Issues = append(r.Issues, issues...)
	if !r.Enabled {
		return r
	}

	// An empty path was rejected by agentPaths and is not read at all.
	if paths.Instructions != "" {
		instructions := filepath.Join(dir, filepath.FromSlash(paths.Instructions))
		if err := confine(dir, paths.Instructions); err != nil {
			// Only a path that exists is worth reporting; a missing default
			// file is simply absent.
			if _, serr := os.Lstat(instructions); serr == nil {
				r.Issues = append(r.Issues, Issue{Repo: r.Name, Path: filepath.ToSlash(paths.Instructions), Message: err.Error()})
			}
		} else if isFile(instructions) {
			text, rerr := readCapped(instructions, MaxInstructions)
			if rerr != nil {
				r.Issues = append(r.Issues, Issue{Repo: r.Name, Path: filepath.ToSlash(paths.Instructions), Message: rerr.Error()})
			} else {
				r.Instructions = instructions
				r.InstructionsText = text
				r.Onboarded = true
			}
		}
	}

	if paths.Skills != "" {
		skills, skillIssues := loadSkills(r, filepath.Join(dir, filepath.FromSlash(paths.Skills)))
		r.Skills = skills
		r.Issues = append(r.Issues, skillIssues...)
		if len(skills) > 0 {
			r.Onboarded = true
		}
	}

	manifestPath := ""
	if paths.MCP != "" {
		manifestPath = filepath.Join(dir, filepath.FromSlash(paths.MCP))
	}
	if manifestPath != "" {
		if err := confine(dir, paths.MCP); err != nil {
			if _, serr := os.Lstat(manifestPath); serr == nil {
				r.Issues = append(r.Issues, Issue{Repo: r.Name, Path: filepath.ToSlash(paths.MCP), Message: err.Error()})
			}
			manifestPath = ""
		}
	}
	if manifestPath != "" && isFile(manifestPath) {
		r.Onboarded = true
		m, manifestIssues := loadManifest(r, manifestPath)
		r.Issues = append(r.Issues, manifestIssues...)
		if m != nil {
			if m.Namespace != "" {
				r.Namespace = m.Namespace
			}
			r.Description = m.Description
			r.Tools = m.Tools
			r.Server = m.Server
		}
	}
	return r
}

type agentPathSet struct {
	Instructions string
	Skills       string
	MCP          string
}

// agentPaths reads where a repository keeps its agent context, defaulting to
// the conventional locations. A repository following them needs no
// configuration at all.
func agentPaths(r *Repo) (agentPathSet, []Issue) {
	paths := agentPathSet{
		Instructions: DefaultInstructions,
		Skills:       DefaultSkills,
		MCP:          DefaultManifest,
	}

	issue := func(msg string) []Issue {
		return []Issue{{Repo: r.Name, Path: ".happy.yaml", Message: msg}}
	}
	path := filepath.Join(r.Dir, ".happy.yaml")
	_, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return paths, nil
	}
	if err != nil {
		return paths, issue(err.Error())
	}
	if err := confine(r.Dir, ".happy.yaml"); err != nil {
		return paths, issue(err.Error())
	}
	// Stat follows a link that confine has accepted; only a regular file is
	// opened, as a FIFO or device would block or never end.
	fi, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return paths, nil
		}
		return paths, issue(err.Error())
	}
	if !fi.Mode().IsRegular() {
		return paths, issue("not a regular file")
	}
	text, err := readCapped(path, MaxProjectFile+1)
	if err != nil {
		return paths, issue(err.Error())
	}
	if len(text) > MaxProjectFile {
		return paths, issue(fmt.Sprintf("too large (more than %d bytes)", MaxProjectFile))
	}
	data := []byte(text)

	var pm projectManifest
	if err := yaml.Unmarshal(data, &pm); err != nil {
		return paths, []Issue{{
			Repo:    r.Name,
			Path:    ".happy.yaml",
			Message: fmt.Sprintf("parsing agent section: %s", err.Error()),
		}}
	}

	if pm.Agent.Enabled != nil && !*pm.Agent.Enabled {
		r.Enabled = false
		return paths, nil
	}
	var issues []Issue
	relocate := func(key, value string, dst *string) {
		if value == "" {
			return
		}
		if err := confine(r.Dir, value); err != nil {
			*dst = ""
			issues = append(issues, Issue{
				Repo:    r.Name,
				Path:    ".happy.yaml",
				Message: fmt.Sprintf("%s %q: %s", key, value, err.Error()),
			})
			return
		}
		*dst = value
	}
	relocate("agent.instructions", pm.Agent.Instructions, &paths.Instructions)
	relocate("agent.skills", pm.Agent.Skills, &paths.Skills)
	relocate("agent.mcp", pm.Agent.MCP, &paths.MCP)
	return paths, issues
}

// MaxProjectFile is the most bytes of a repository's .happy.yaml that are read.
const MaxProjectFile = 1 << 20

// MaxInstructions is the most bytes of an instructions file kept in memory.
const MaxInstructions = 1<<20 + 1

func readCapped(path string, limit int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit))
	return string(data), err
}

// confine reports an error unless rel, taken relative to root, stays inside
// root both lexically and after resolving symlinks. A repository's config is
// untrusted input and must not make the server read outside its checkout.
func confine(root, rel string) error {
	rel = filepath.FromSlash(rel)
	if filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return errors.New("must be relative to the repository")
	}
	full := filepath.Join(root, rel)
	if !within(root, full) {
		return errors.New("escapes the repository")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("resolving repository: %w", err)
	}
	realFull, err := filepath.EvalSymlinks(full)
	if errors.Is(err, os.ErrNotExist) {
		// Nothing readable there, except possibly a dangling link whose
		// target is outside: check the link target itself.
		if target, lerr := os.Readlink(full); lerr == nil {
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(full), target)
			}
			target = filepath.Clean(target)
			if !within(realRoot, target) && !within(root, target) {
				return errors.New("symlink escapes the repository")
			}
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("resolving path: %w", err)
	}
	if !within(realRoot, realFull) {
		return errors.New("symlink escapes the repository")
	}
	return nil
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// SanitizeNamespace makes a checkout directory name safe as a tool prefix.
//
// The default namespace comes from a directory name, which is not constrained
// the way an explicitly declared one is: happy-sdk.github.io would otherwise
// produce tool names like "happy-sdk.github.io__build", and clients commonly
// restrict tool names to [A-Za-z0-9_-].
func SanitizeNamespace(name string) string {
	var b strings.Builder
	var pendingDash bool
	for _, r := range strings.ToLower(name) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			if pendingDash && b.Len() > 0 {
				b.WriteByte('-')
			}
			pendingDash = false
			b.WriteRune(r)
		default:
			pendingDash = true
		}
	}
	if b.Len() == 0 {
		return "repo"
	}
	return b.String()
}

// Usable reports whether the repository contributes anything.
func (r *Repo) Usable() bool {
	return r.Enabled && len(r.Issues) == 0 &&
		(len(r.Tools) > 0 || len(r.Skills) > 0 || r.Instructions != "" || r.Server != nil)
}

// QualifiedTool is the name a tool is exposed under. The prefix disambiguates
// an otherwise obvious name like "test" in a workspace holding several
// repositories.
func (r *Repo) QualifiedTool(tool string) string { return r.Namespace + "__" + tool }

// QualifiedSkill is the name a skill is exposed under.
func (r *Repo) QualifiedSkill(skill string) string { return r.Namespace + "/" + skill }

func isFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}
