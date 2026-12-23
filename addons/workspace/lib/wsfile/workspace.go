// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

// Package wsfile resolves and describes a development workspace: a
// directory holding several repository checkouts side by side, plus the
// developer's own scratch space.
//
// A workspace is local state, not a repository. It is marked by a
// .happy-workspace.yaml file rather than by being a git checkout, which keeps
// it from being mistaken for a project and keeps checkouts from being nested
// inside another repository - nesting breaks tools that resolve a project root
// by ascending, and does so silently.
//
// Nothing here is specific to any organization. The marker names where
// repositories come from, so the same tooling serves any set of repositories
// developed together.
//
//	<root>/
//	├── .happy-workspace.yaml
//	├── src/          repository checkouts   (layout.repos)
//	└── workspace/    personal scratch space (layout.scratch, optional, no default on load)
package wsfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
)

var (
	Error       = errors.New("workspace")
	ErrConfig   = fmt.Errorf("%w: config", Error)
	ErrNotFound = fmt.Errorf("%w: not found", Error)
	ErrExists   = fmt.Errorf("%w: already exists", Error)
)

// EnvRoot names the workspace root when set. Tools launched by another process
// - an editor, or an MCP client - start in an unpredictable working directory,
// so an explicit root matters more than the upward search does.
const EnvRoot = "HAPPY_SDK_WORKSPACE"

// EnvRootLegacy is the name EnvRoot had before the HAPPY_SDK_ prefix, which keeps
// the variables of this SDK apart from other software called happy. It is read
// only when EnvRoot is not set.
const EnvRootLegacy = "HAPPY_WORKSPACE"

// Workspace is a resolved workspace root and its configuration.
type Workspace struct {
	// Root is the absolute path to the workspace root.
	Root string
	// Config is the marker's contents, with defaults applied.
	Config Config
	// Marker is the file name the workspace was loaded with. Empty means
	// DefaultMarker.
	Marker string

	// registry holds the extensions the workspace was loaded with; nil for
	// none.
	registry *Registry

	// doc is the file as it was loaded, kept so that Save changes only what
	// Config changed. Nil for a workspace that was not read from a file.
	doc *Document
}

// MarkerName is the marker file name of the workspace.
func (w *Workspace) MarkerName() string {
	if w.Marker == "" {
		return DefaultMarker
	}
	return w.Marker
}

// Checkout is a repository present on disk under the workspace's repos
// directory.
type Checkout struct {
	// Name is the directory name, which is how the checkout is addressed.
	Name string
	// Dir is the absolute path to the checkout.
	Dir string
	// Repo is the matching declaration from the marker, if the workspace
	// declares one.
	Repo *Repo
	// IsGit reports whether the directory is a git checkout.
	IsGit bool
}

// Declared reports whether the marker lists this checkout.
func (c Checkout) Declared() bool { return c.Repo != nil }

// Find ascends from start looking for a workspace marker named like the
// format. A directory that has only a marker of another name is not a
// workspace, and a directory named like the marker is skipped.
func (f Format) Find(start string) (*Workspace, error) {
	name, err := f.name()
	if err != nil {
		return nil, err
	}
	dir, err := filepath.Abs(start)
	if err != nil {
		return nil, err
	}
	for {
		if fi, err := os.Stat(filepath.Join(dir, name)); err == nil && fi.Mode().IsRegular() {
			return f.Load(dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, fmt.Errorf("%w: no %s from %s upward", ErrNotFound, name, start)
		}
		dir = parent
	}
}

// Resolve picks a workspace from an explicit root, then the environment
// (EnvRoot, else EnvRootLegacy), then by ascending from the working directory.
func (f Format) Resolve(explicit string) (*Workspace, error) {
	if explicit != "" {
		return f.Load(explicit)
	}
	for _, name := range []string{EnvRoot, EnvRootLegacy} {
		if env := strings.TrimSpace(os.Getenv(name)); env != "" {
			return f.Load(env)
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return f.Find(wd)
}

// Load reads the marker in root.
func (f Format) Load(root string) (*Workspace, error) {
	name, err := f.name()
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(abs, name)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: %s has no %s", ErrNotFound, abs, name)
		}
		return nil, fmt.Errorf("%w: reading %s: %s", Error, path, err.Error())
	}

	doc, err := ParseDocument(data)
	if err != nil {
		return nil, fmt.Errorf("%w: parsing %s: %s", ErrConfig, path, err.Error())
	}
	if err := f.checkRegistry(); err != nil {
		return nil, err
	}
	var cnf Config
	if err := decodeStrict(doc, &cnf, f.Registry); err != nil {
		return nil, fmt.Errorf("%w: parsing %s: %s", ErrConfig, path, err.Error())
	}
	cnf = cnf.withDefaults()
	if err := cnf.validate(name); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	ws := &Workspace{Root: abs, Config: cnf, Marker: name, registry: f.Registry, doc: doc}
	if f.Registry != nil {
		for _, e := range f.Registry.Extensions() {
			if _, err := Section(doc, e); err != nil {
				return nil, fmt.Errorf("%w: parsing %s: %s", ErrConfig, path, err.Error())
			}
		}
	}
	return ws, nil
}

// Create writes a marker and the directories it describes. It refuses to
// overwrite an existing marker, since that would silently discard whatever the
// workspace was configured to be.
func (f Format) Create(root string, cnf Config) (*Workspace, error) {
	name, err := f.name()
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(abs, name)); err == nil {
		return nil, fmt.Errorf("%w: %s already has %s", ErrExists, abs, name)
	}

	if err := f.checkRegistry(); err != nil {
		return nil, err
	}
	cnf = cnf.withDefaults()
	if err := cnf.validate(name); err != nil {
		return nil, err
	}

	ws := &Workspace{Root: abs, Config: cnf, Marker: name, registry: f.Registry}
	if err := os.MkdirAll(ws.ReposDir(), 0o755); err != nil {
		return nil, err
	}
	if scratch := ws.ScratchDir(); scratch != "" {
		if err := os.MkdirAll(scratch, 0o755); err != nil {
			return nil, err
		}
	}
	if err := ws.save(true); err != nil {
		return nil, err
	}
	return ws, nil
}

// agentsOut is Agents as written to disk. Entrypoints is a pointer so that a
// non-nil empty list is distinguishable from an omitted one.
type agentsOut struct {
	Instructions string    `yaml:"instructions,omitempty"`
	Entrypoints  *[]string `yaml:"entrypoints,omitempty"`
}

// Save writes the marker back to disk. The write is atomic: the data goes to a
// temporary file in the same directory which is then renamed over the marker,
// so a crash or a full disk leaves the previous marker intact. A config that
// Load would refuse is rejected with an error wrapping ErrConfig before
// anything is written.
func (w *Workspace) Save() error {
	return w.save(false)
}

// save marshals the marker and writes it atomically. With exclusive set it
// fails with ErrExists instead of replacing a marker that is already there.
func (w *Workspace) save(exclusive bool) error {
	// Agents is marshalled through a pointer so that an explicitly empty
	// Entrypoints list ("generate none") is written as "entrypoints: []"
	// instead of the whole section being dropped as a zero value, which Load
	// would read back as "use the default".
	c := w.Config.withDefaults()
	if err := c.validate(w.MarkerName()); err != nil {
		return err
	}
	out := struct {
		Version string     `yaml:"version"`
		Org     Org        `yaml:"org,omitempty"`
		Layout  Layout     `yaml:"layout,omitempty"`
		Agents  *agentsOut `yaml:"agents,omitempty"`
		Repos   []Repo     `yaml:"repos,omitempty"`
		HQ      *HQ        `yaml:"hq,omitempty"`
	}{c.Version, c.Org, c.Layout, nil, c.Repos, nil}
	if !reflect.DeepEqual(c.HQ, HQ{}) {
		out.HQ = &c.HQ
	}
	if c.Agents.Entrypoints != nil || c.Agents.Instructions != "" {
		out.Agents = &agentsOut{Instructions: c.Agents.Instructions}
		if c.Agents.Entrypoints != nil {
			out.Agents.Entrypoints = &c.Agents.Entrypoints
		}
	}
	// Update the loaded file rather than replacing it: keys the core does not
	// know, comments and the order of the keys stay. A document that cannot
	// take the update (it was never loaded) is built from scratch.
	doc := w.doc
	if doc == nil || exclusive {
		doc = NewDocument()
	}
	if err := doc.Merge(out, coreKeys); err != nil {
		return fmt.Errorf("%w: %s", ErrConfig, err.Error())
	}
	if exclusive && w.registry != nil {
		// A new file gets every extension section with its defaults.
		for _, e := range w.registry.Extensions() {
			if err := writeSection(doc, e, true); err != nil {
				return fmt.Errorf("%w: %s", ErrConfig, err.Error())
			}
		}
	}
	data, err := doc.Encode()
	if err != nil {
		return fmt.Errorf("%w: %s", ErrConfig, err.Error())
	}
	if err := writeMarker(w.MarkerPath(), data, exclusive); err != nil {
		return err
	}
	w.doc = doc
	return nil
}

// writeMarker writes data to a temporary file next to path, then publishes it:
// by rename when replacing, by hard link when exclusive (link fails if path
// exists, so concurrent creators cannot overwrite each other). The temporary
// file is removed on every path.
func writeMarker(path string, data []byte, exclusive bool) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmp)
		}
	}()
	if err = f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if !exclusive {
		return os.Rename(tmp, path)
	}
	if err = os.Link(tmp, path); err != nil {
		if errors.Is(err, fs.ErrExist) {
			err = fmt.Errorf("%w: %s already exists", ErrExists, path)
		}
		return err
	}
	// The marker is published; a leftover temp name is harmless to drop.
	_ = os.Remove(tmp)
	return nil
}

// MarkerPath is the absolute path to the workspace marker.
func (w *Workspace) MarkerPath() string { return filepath.Join(w.Root, w.MarkerName()) }

// ReposDir is where checkouts live.
func (w *Workspace) ReposDir() string {
	return filepath.Join(w.Root, filepath.FromSlash(w.Config.Layout.Repos))
}

// ScratchDir is the developer's own space, or empty when the workspace has
// none.
func (w *Workspace) ScratchDir() string {
	if w.Config.Layout.Scratch == "" {
		return ""
	}
	return filepath.Join(w.Root, filepath.FromSlash(w.Config.Layout.Scratch))
}

// Dir is where the named repository is or would be checked out. The name is
// the repository name; a marker entry may map it to a different directory.
func (w *Workspace) Dir(name string) string {
	if r, ok := w.Config.Repo(name); ok {
		return filepath.Join(w.ReposDir(), r.LocalDir())
	}
	return filepath.Join(w.ReposDir(), name)
}

// Checkouts lists what is present under the repos directory, in stable order.
//
// Directories are reported whether or not the marker declares them and whether
// or not they are git checkouts, because "present but not a checkout" and
// "declared but absent" are both things a caller needs to be able to say.
// Hidden directories are included: a repository may legitimately be named
// ".github", and the marker's dir override exists precisely so it need not be.
func (w *Workspace) Checkouts() ([]Checkout, error) {
	entries, err := os.ReadDir(w.ReposDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: reading %s: %s", Error, w.ReposDir(), err.Error())
	}

	byDir := make(map[string]*Repo, len(w.Config.Repos))
	for i := range w.Config.Repos {
		r := &w.Config.Repos[i]
		byDir[r.LocalDir()] = r
	}

	var out []Checkout
	for _, e := range entries {
		dir := filepath.Join(w.ReposDir(), e.Name())
		isDir := e.IsDir()
		if e.Type()&fs.ModeSymlink != 0 {
			// Follow the link: a checkout may be linked into the repos
			// directory. Dangling links and links to files are ignored.
			fi, err := os.Stat(dir)
			isDir = err == nil && fi.IsDir()
		}
		if !isDir {
			continue
		}
		out = append(out, Checkout{
			Name:  e.Name(),
			Dir:   dir,
			Repo:  byDir[e.Name()],
			IsGit: isGitCheckout(dir),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Missing lists declared repositories that are not checked out, which is what
// a clone or doctor command reports.
func (w *Workspace) Missing() ([]Repo, error) {
	checkouts, err := w.Checkouts()
	if err != nil {
		return nil, err
	}
	present := make(map[string]bool, len(checkouts))
	for _, c := range checkouts {
		present[c.Name] = true
	}

	var missing []Repo
	for _, r := range w.Config.Repos {
		if !present[r.LocalDir()] {
			missing = append(missing, r)
		}
	}
	return missing, nil
}

// isGitCheckout reports whether dir is a git working tree root. The .git entry
// is a directory in a normal clone and a file in a worktree or submodule.
func isGitCheckout(dir string) bool {
	fi, err := os.Stat(filepath.Join(dir, ".git"))
	if err != nil {
		return false
	}
	return fi.IsDir() || fi.Mode().IsRegular()
}

// Format carries the marker file name. The name decides how the file is
// parsed, so a binary chooses it once; one marker belongs to one workspace.
// The zero value uses DefaultMarker.
type Format struct {
	// Marker is the plain file name of the workspace marker. Empty means
	// DefaultMarker.
	Marker string
	// Registry holds the extensions whose sections the file may have. Nil
	// means none: the file has only the core keys. Build it with NewRegistry
	// using Reserved(CoreKeys()...) so that no extension takes a core key.
	Registry *Registry
}

// CoreKeys lists the top-level keys of the workspace file that are not
// extensions.
func CoreKeys() []string { return slices.Clone(coreKeys) }

// checkRegistry fails when an extension has a core key of the file.
func (f Format) checkRegistry() error {
	if f.Registry == nil {
		return nil
	}
	for _, e := range f.Registry.Extensions() {
		if slices.Contains(coreKeys, e.Key()) {
			return fmt.Errorf("%w: extension key %q is a key of the workspace file", ErrExtension, e.Key())
		}
	}
	return nil
}

// SectionOf returns the section of the workspace file that ext names, decoded
// into a copy of ext. A section the file does not have gives the defaults. Use
// it with the extensions the workspace was loaded with.
func SectionOf[T Extension](w *Workspace, ext T) (T, error) {
	doc := w.doc
	if doc == nil {
		doc = NewDocument()
	}
	return Section(doc, ext)
}

// SetSectionOf records the values of ext in the workspace, to be written by
// Save. Only the values that changed are touched; see SetSection.
func SetSectionOf[T Extension](w *Workspace, ext T) error {
	if w.doc == nil {
		w.doc = NewDocument()
	}
	if w.registry == nil || !w.registry.Has(ext.Key()) {
		return fmt.Errorf("%w: key %q is not a registered extension", ErrExtension, ext.Key())
	}
	return SetSection(w.doc, ext)
}

// name returns the validated marker name.
func (f Format) name() (string, error) {
	if f.Marker == "" {
		return DefaultMarker, nil
	}
	m := f.Marker
	if strings.TrimSpace(m) == "" || m == "." || m == ".." || strings.ContainsAny(m, `/\`) || filepath.Base(m) != m || filepath.IsAbs(m) {
		return "", fmt.Errorf("%w: marker %q is not a plain file name", ErrConfig, f.Marker)
	}
	return m, nil
}

// Find ascends from start looking for the default marker.
func Find(start string) (*Workspace, error) { return Format{}.Find(start) }

// Resolve resolves a workspace with the default marker.
func Resolve(explicit string) (*Workspace, error) { return Format{}.Resolve(explicit) }

// Load reads the default marker in root.
func Load(root string) (*Workspace, error) { return Format{}.Load(root) }

// Create writes the default marker and the directories it describes.
func Create(root string, cnf Config) (*Workspace, error) { return Format{}.Create(root, cnf) }
