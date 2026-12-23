// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

// Package projects discovers the projects on this machine: it walks the
// configured search paths, detects projects with a project.Finder, and caches
// the list.
package projects

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/lib/scm/gitutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/strings/bexp"
	"github.com/happy-sdk/happy/pkg/vars"
	"github.com/happy-sdk/happy/sdk/session"
)

var (
	// Error is wrapped by the errors of the package.
	Error = errors.New("projects")
	// ErrNoProjectsFound means the search found no project.
	ErrNoProjectsFound = fmt.Errorf("%w: no projects found", Error)
)

// DefaultKeyPrefix is the prefix of the runtime options that hold the
// discovery settings when Settings is mounted by the workspace addon.
const DefaultKeyPrefix = "workspace.projects"

// Settings configures project discovery. The workspace addon mounts it as its
// "projects" group, so the runtime options are "workspace.projects.*".
type Settings struct {
	SearchPaths       settings.StringSlice `key:"search_paths,save" mutation:"once" desc:"The search paths to look for projects"`
	SearchPathIgnore  settings.StringSlice `key:"search_path_ignore,save" mutation:"once" desc:"The search paths to ignore when looking for projects"`
	CacheListDisabled settings.Bool        `key:"cache_list_disabled,save" mutation:"once" desc:"Disable caching of project list"`
	CacheListLifetime settings.Duration    `key:"cache_list_lifetime,save" default:"1h" mutation:"once" desc:"The lifetime of the project list cache"`
}

// Blueprint implements settings.Settings.
func (s Settings) Blueprint() (*settings.Blueprint, error) {
	return settings.New(s)
}

// Config is what the API needs besides the session.
type Config struct {
	// Finder detects projects. The zero value finds the default project file
	// name and has no detector.
	Finder project.Finder
	// KeyPrefix is the prefix of the runtime options that hold the Settings.
	// Empty means DefaultKeyPrefix.
	KeyPrefix string
	// LegacyKeyPrefix is the prefix an older release kept the same settings
	// under. A value found there that is not the zero value of the setting
	// is used in place of the one under KeyPrefix, so preferences saved
	// before the settings moved keep working. Empty means there is none.
	LegacyKeyPrefix string
}

// API lists the projects.
type API struct {
	mu  sync.RWMutex
	cnf Config
}

// New returns an API that detects projects as cnf says.
func New(cnf Config) *API {
	if cnf.KeyPrefix == "" {
		cnf.KeyPrefix = DefaultKeyPrefix
	}
	return &API{cnf: cnf}
}

// SetDetector sets the extra rule that makes a directory a project. Call it
// before the application runs.
func (api *API) SetDetector(d project.Detector) { api.cnf.Finder.Detector = d }

// option returns the runtime option name under the prefix.
func option(prefix, name string) string { return prefix + "." + name }

// get returns the value of the setting name. A legacy value that is set wins
// over the current one, see Config.LegacyKeyPrefix.
func (api *API) get(sess *session.Context, name string, set func(vars.Variable) bool) vars.Variable {
	if p := api.cnf.LegacyKeyPrefix; p != "" {
		if v := sess.Get(option(p, name)); set(v) {
			return v
		}
	}
	return sess.Get(option(api.cnf.KeyPrefix, name))
}

func (api *API) cacheDisabled(sess *session.Context) bool {
	if p := api.cnf.LegacyKeyPrefix; p != "" && sess.Get(option(p, "cache_list_disabled")).Bool() {
		return true
	}
	return sess.Get(option(api.cnf.KeyPrefix, "cache_list_disabled")).Bool()
}

func (api *API) cacheLifetime(sess *session.Context) time.Duration {
	return api.get(sess, "cache_list_lifetime", func(v vars.Variable) bool {
		// the legacy default is the current default
		return v.Duration() != 0 && v.Duration() != defaultCacheLifetime
	}).Duration()
}

func (api *API) fields(sess *session.Context, name string) []string {
	return api.get(sess, name, func(v vars.Variable) bool { return len(v.Fields()) > 0 }).Fields()
}

const defaultCacheLifetime = time.Hour

type cacheList struct {
	CreatedAt time.Time         `json:"created_at"`
	Prjs      []project.DirInfo `json:"projects"`
}

// List returns the projects found in the search paths, from the cache when
// there is one. With withSubprojects it also looks below a project that was
// found. Without all, a plain git repository that has no project file is left
// out. With fresh the cache is ignored and rewritten.
func (api *API) List(sess *session.Context, withSubprojects, all, fresh bool) (iter.Seq[project.DirInfo], error) {
	cacheEnabled := !api.cacheDisabled(sess)

	// Try to load from cache first
	if cacheEnabled && !fresh {
		if projects, found := api.loadFromCache(sess, withSubprojects, all); found {
			return createIterator(projects), nil
		}
	}

	// Generate fresh project list
	projects, err := api.generateFreshProjectList(sess, withSubprojects, all)
	if err != nil {
		return nil, err
	}

	// Save to cache if enabled
	if cacheEnabled {
		if err := api.saveToCache(sess, projects, withSubprojects, all); err != nil {
			// Log error but don't fail the operation
			sess.Log().Warn("failed to save projects cache", slog.String("error", err.Error()))
		}
	}

	return createIterator(projects), nil
}

func (api *API) loadFromCache(sess *session.Context, withSubprojects, all bool) ([]project.DirInfo, bool) {
	cacheFileName := fmt.Sprintf("projects-list-%t-%t.json", withSubprojects, all)
	cacheFilePath := filepath.Join(sess.Get("app.fs.path.profile.cache").String(), cacheFileName)

	// Check if cache file exists
	if _, err := os.Stat(cacheFilePath); err != nil {
		return nil, false
	}

	// Read and unmarshal cache
	data, err := os.ReadFile(cacheFilePath)
	if err != nil {
		return nil, false
	}

	var cache cacheList
	if err := json.Unmarshal(data, &cache); err != nil {
		return nil, false
	}

	// Check if cache is still valid
	lifetime := api.cacheLifetime(sess)
	if time.Since(cache.CreatedAt) > lifetime {
		return nil, false
	}

	projects := api.ensureWorkingDirIncluded(sess, cache.Prjs)
	return projects, true
}

func (api *API) ensureWorkingDirIncluded(sess *session.Context, projects []project.DirInfo) []project.DirInfo {
	wd := sess.Get("app.fs.path.wd").String()

	// Check if working directory is already in the list
	for _, prj := range projects {
		if prj.Path == wd {
			return projects
		}
	}

	// Try to detect project in working directory
	info, found, err := api.cnf.Finder.Detect(wd)
	if err != nil {
		sess.Log().Warn("failed to detect project in working directory",
			slog.String("error", err.Error()),
			slog.String("path", wd))
		return projects
	}

	if found {
		return dedupeSorted(append(projects, info))
	}

	return projects
}

// dedupeSorted drops projects with a repeated path (first one wins) and
// returns the rest ordered by path.
func dedupeSorted(projects []project.DirInfo) []project.DirInfo {
	seen := make(map[string]struct{}, len(projects))
	out := make([]project.DirInfo, 0, len(projects))
	for _, prj := range projects {
		if _, ok := seen[prj.Path]; ok {
			continue
		}
		seen[prj.Path] = struct{}{}
		out = append(out, prj)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func (api *API) generateFreshProjectList(sess *session.Context, withSubprojects, all bool) ([]project.DirInfo, error) {
	// Project search paths or patterns
	search := api.fields(sess, "search_paths")
	// Project search paths or patterns to ignore
	ignore := api.fields(sess, "search_path_ignore")
	// Current working directory
	wd := sess.Get("app.fs.path.wd").String()

	// resolveSearchPaths already appends wd when the search paths do not cover it.
	searchPaths, _ := resolveSearchPaths(search, ignore, wd)

	api.mu.RLock()
	defer api.mu.RUnlock()

	projects := api.listProjects(sess, searchPaths, ignore, withSubprojects, all)
	projects = api.ensureWorkingDirIncluded(sess, projects)

	return projects, nil
}

func (api *API) saveToCache(sess *session.Context, projects []project.DirInfo, withSubprojects, all bool) error {
	cacheFileName := fmt.Sprintf("projects-list-%t-%t.json", withSubprojects, all)
	cacheFilePath := filepath.Join(sess.Get("app.fs.path.profile.cache").String(), cacheFileName)

	cache := cacheList{
		CreatedAt: time.Now(),
		Prjs:      make([]project.DirInfo, len(projects)),
	}
	copy(cache.Prjs, projects)

	data, err := json.Marshal(&cache)
	if err != nil {
		return err
	}

	return os.WriteFile(cacheFilePath, data, 0640)
}

func (api *API) listProjects(sess *session.Context, searchPaths, ignore []string, withSubprojects bool, all bool) []project.DirInfo {

	ignorem := gitutils.NewIgnoreMatcher(ignore, nil)

	var prjs []project.DirInfo

	for _, searchPath := range searchPaths {
		err := filepath.WalkDir(searchPath, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return filepath.SkipDir
			}

			if !d.IsDir() {
				return nil
			}

			pathParts := strings.Split(path, string(filepath.Separator))
			if ignorem.Match(pathParts, true) {
				return filepath.SkipDir
			}

			info, found, err := api.cnf.Finder.Detect(path)
			if err != nil {
				sess.Log().Warn("skipping directory that cannot be inspected",
					slog.String("path", path),
					slog.String("error", err.Error()))
				return nil
			}

			if !found {
				return nil
			}

			if !all && found && (!info.HasConfigFile && !info.DependsOnHappy) && info.HasGit {
				return filepath.SkipDir
			}

			prjs = append(prjs, info)

			if !withSubprojects {
				return filepath.SkipDir
			}
			return nil
		})
		if err != nil {
			sess.Log().Error(err.Error())
			continue
		}
	}

	return dedupeSorted(prjs)
}

func resolveSearchPaths(search, ignore []string, wd string) (result []string, addWD bool) {
	seen := make(map[string]struct{})
	ignorem := gitutils.NewIgnoreMatcher(ignore, nil)

	// Collect only directories and apply ignore patterns immediately
	for _, pattern := range search {
		for _, pat := range bexp.Parse(pattern) {
			matches, err := filepath.Glob(pat)
			if err != nil {
				continue
			}

			for _, m := range matches {
				// Single stat call per match, filter directories immediately
				if info, err := os.Stat(m); err == nil && info.IsDir() {
					pathParts := strings.Split(m, string(filepath.Separator))
					if !ignorem.Match(pathParts, true) {
						seen[m] = struct{}{}
					}
				}
			}
		}
	}

	for p := range seen {
		result = append(result, p)
	}

	// Ensure wd fallback
	addWD = true
	for _, rp := range result {
		sep := string(filepath.Separator)
		if wd == rp || strings.HasPrefix(wd, strings.TrimSuffix(rp, sep)+sep) {
			addWD = false
			break
		}
	}
	if addWD {
		result = append(result, wd)
	}

	sort.Strings(result)
	return
}

func createIterator[T any](slice []T) iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, item := range slice {
			if !yield(item) {
				break
			}
		}
	}
}
