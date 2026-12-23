// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/addons/workspace"
	"github.com/happy-sdk/happy/addons/workspace/lib/wsfile"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/session"
	"golang.org/x/text/language"
)

// l10nLayout selects how an application's own translation keys are laid
// out on disk under its l10n/ directory. It does not affect
// dependencies.json, whose path and nested shape are fixed regardless of
// layout - only the app's own key files move between "one file per
// language" and "one shared file for every language".
type l10nLayout string

const (
	// layoutPerLang is today's (and the default) behavior: one JSON file
	// per language, e.g. l10n/et.json, l10n/de.json.
	layoutPerLang l10nLayout = "per-lang"
	// layoutUnified stores every language's keys in a single shared file,
	// nested one level deeper under each language's own tag - useful for
	// projects that would rather diff/review one file than one per
	// language.
	layoutUnified l10nLayout = "unified"
)

const (
	// defaultPerLangFilenamePattern reproduces the exact filename this
	// package has always used for per-language files (see updateTranslation
	// prior to its config.go split) - changing it would silently move
	// where every existing project's translations are read from and
	// written to.
	defaultPerLangFilenamePattern = "{lang}.json"
	// defaultUnifiedFilename is the shared file used when layout: unified
	// and no explicit filename pattern is configured.
	defaultUnifiedFilename = "translations.json"
)

// l10nFileConfig is the resolved "l10n:" section of the project file: the
// layout and the filename pattern the translation commands work with. It is
// read from the project file through projectSection.
type l10nFileConfig struct {
	// Layout is the raw string form of l10nLayout as written in the project
	// file ("per-lang" or "unified"); empty means "unset, use the default".
	// loadL10nFileConfig rejects an unrecognized value with an error naming
	// the accepted values.
	Layout string
	// Filename is an optional filename pattern overriding the layout's own
	// default (see filenamePattern). For layoutPerLang it must contain a
	// "{lang}" placeholder; for layoutUnified it names the single shared
	// file verbatim.
	Filename string
}

// sectionKey is the top-level key of the project file this addon owns.
const sectionKey = "l10n"

// ProjectSection is the "l10n:" section of the project file. A binary passes
// it in workspace.Config.ProjectExtensions, or an addon registers it with
// Register, so the workspace addon accepts the section and the project file
// loader refuses a key under it that is not declared here.
//
// The zero value is ready to use; give it only to register the section.
type ProjectSection struct {
	// Layout selects how the application's own translation keys are laid
	// out: "per-lang" (the default) or "unified".
	Layout settings.String `key:"layout" mutation:"mutable" desc:"Layout of the application's translation files: per-lang or unified"`
	// Filename overrides the default file name of the layout. For per-lang
	// it must contain "{lang}".
	Filename settings.String `key:"filename" mutation:"mutable" desc:"File name pattern of the application's translation files"`
}

// Key implements wsfile.Extension: the section is "l10n".
func (ProjectSection) Key() string { return sectionKey }

// Blueprint implements settings.Settings.
func (s ProjectSection) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

// ProjectExtension returns the "l10n:" section of the project file, to pass in
// workspace.Config.ProjectExtensions. A binary that does not pass it refuses
// the key as unknown.
func ProjectExtension() wsfile.Extension { return ProjectSection{} }

// Register adds the section to the project file of w, the same way a binary
// does with workspace.Config.ProjectExtensions. Call it before the
// application runs.
func Register(w *workspace.Addon) error {
	return w.ExtendProject(ProjectSection{})
}

// defaultL10nFileConfig is the configuration used when the project file is
// missing entirely or has no "l10n:" key - today's existing per-lang
// behavior, unchanged.
func defaultL10nFileConfig() l10nFileConfig {
	return l10nFileConfig{Layout: string(layoutPerLang)}
}

// loadL10nFileConfig reads the "l10n:" section out of moduleRoot's project
// file with the default name. See loadL10nFileConfigFrom.
func loadL10nFileConfig(moduleRoot string) (l10nFileConfig, error) {
	return loadL10nFileConfigFrom(moduleRoot, workspace.DefaultProjectFile)
}

// loadL10nFileConfigFrom reads the "l10n:" section out of the file named
// projectFile in moduleRoot, if any. A missing file or a missing section
// yields defaultL10nFileConfig. A malformed document, a key under "l10n:"
// that ProjectSection does not declare, or an unrecognized layout is an
// error: silently falling back to the defaults would make a typo write
// translations to the default files instead of the configured ones.
func loadL10nFileConfigFrom(moduleRoot, projectFile string) (l10nFileConfig, error) {
	cnf := defaultL10nFileConfig()

	data, err := os.ReadFile(filepath.Join(moduleRoot, projectFile))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return cnf, nil
		}
		return cnf, fmt.Errorf("l10n: failed to read %s: %w", projectFile, err)
	}

	doc, err := wsfile.ParseDocument(data)
	if err != nil {
		return cnf, fmt.Errorf("l10n: failed to parse %s: %w", projectFile, err)
	}
	sec, err := wsfile.Section(doc, ProjectSection{})
	if err != nil {
		return cnf, fmt.Errorf("l10n: invalid %q section in %s: %w", sectionKey, projectFile, err)
	}

	layout := sec.Layout.String()
	switch l10nLayout(layout) {
	case "":
	case layoutPerLang, layoutUnified:
		cnf.Layout = layout
	default:
		return cnf, fmt.Errorf("l10n: invalid layout %q in %s: must be %q or %q",
			layout, projectFile, layoutPerLang, layoutUnified)
	}
	cnf.Filename = sec.Filename.String()

	return cnf, nil
}

// projectFileName returns the project file name the workspace addon of the
// application uses, or the default when the application has no workspace
// addon.
func projectFileName(sess *session.Context) string {
	if w, err := happy.API[*workspace.API](sess); err == nil && w != nil {
		if name := w.ProjectFile(); name != "" {
			return name
		}
	}
	return workspace.DefaultProjectFile
}

// isUnified reports whether c selects the unified (one shared file for
// every language) layout rather than the default per-lang one.
func (c l10nFileConfig) isUnified() bool {
	return l10nLayout(c.Layout) == layoutUnified
}

// filenamePattern resolves c.Filename to the pattern that should actually
// be used, applying the right default for the selected layout when
// nothing explicit was configured.
func (c l10nFileConfig) filenamePattern() string {
	if c.Filename != "" {
		return c.Filename
	}
	if c.isUnified() {
		return defaultUnifiedFilename
	}
	return defaultPerLangFilenamePattern
}

// appFilePath resolves the on-disk path of the app's own translation file
// for lang, under l10nDir (the project's l10n/ directory). For the unified
// layout every language resolves to the same shared path; the lang
// parameter still has to be accepted so callers don't need to branch on
// layout themselves.
//
// It returns an error if a per-lang pattern has no "{lang}" placeholder
// (every language would share, and overwrite, one file) or if the resolved
// path is absolute or would fall outside l10nDir.
func (c l10nFileConfig) appFilePath(l10nDir string, lang language.Tag) (string, error) {
	pattern := c.filenamePattern()
	name := pattern
	if !c.isUnified() {
		if !strings.Contains(pattern, "{lang}") {
			return "", fmt.Errorf("l10n: filename %q for layout %q must contain a {lang} placeholder", pattern, layoutPerLang)
		}
		name = strings.ReplaceAll(pattern, "{lang}", lang.String())
	}
	if !filepath.IsLocal(name) {
		return "", fmt.Errorf("l10n: filename %q resolves outside the l10n directory", pattern)
	}
	return filepath.Join(l10nDir, name), nil
}
