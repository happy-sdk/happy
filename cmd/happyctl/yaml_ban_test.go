// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"golang.org/x/mod/modfile"
)

// bannedYAML is the YAML library no happy project uses any more; every module
// uses go.yaml.in/yaml/v4.
const bannedYAML = "github.com/goccy/go-yaml"

func isBannedYAML(path string) bool {
	return path == bannedYAML || strings.HasPrefix(path, bannedYAML+"/")
}

// findRepoRoot walks up from dir to the directory that holds go.work.
func findRepoRoot(dir string) (string, bool) {
	for {
		if st, err := os.Stat(filepath.Join(dir, "go.work")); err == nil && !st.IsDir() {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// moduleDirs returns the module directories listed in go.work and every other
// directory below root that has a go.mod, sorted.
func moduleDirs(t *testing.T, root string) ([]string, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "go.work"))
	if !testutils.NoError(t, err) {
		return nil, false
	}
	wf, err := modfile.ParseWork(filepath.Join(root, "go.work"), data, nil)
	if !testutils.NoError(t, err) {
		return nil, false
	}
	set := map[string]struct{}{}
	for _, u := range wf.Use {
		set[filepath.Clean(filepath.Join(root, filepath.FromSlash(u.Path)))] = struct{}{}
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "testdata" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "go.mod" {
			set[filepath.Dir(path)] = struct{}{}
		}
		return nil
	})
	if !testutils.NoError(t, err) {
		return nil, false
	}
	dirs := make([]string, 0, len(set))
	for d := range set {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	return dirs, true
}

// checkModule returns the violations of the ban in one module directory.
func checkModule(t *testing.T, root, dir string) []string {
	t.Helper()
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		rel = dir
	}
	var bad []string

	modPath := filepath.Join(dir, "go.mod")
	data, err := os.ReadFile(modPath)
	if !testutils.NoError(t, err) {
		return bad
	}
	mf, err := modfile.ParseLax(modPath, data, nil)
	if !testutils.NoError(t, err) {
		return bad
	}
	for _, r := range mf.Require {
		if isBannedYAML(r.Mod.Path) {
			bad = append(bad, "module "+rel+": go.mod requires "+r.Mod.Path)
		}
	}

	fset := token.NewFileSet()
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == dir {
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") || name == "testdata" {
				return filepath.SkipDir
			}
			// A nested module is checked on its own.
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Errorf("parse %s: %v", path, err)
			return nil
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err == nil && isBannedYAML(p) {
				frel, _ := filepath.Rel(root, path)
				bad = append(bad, "module "+rel+": "+frel+" imports "+p)
			}
		}
		return nil
	})
	testutils.NoError(t, err)
	return bad
}

func TestNoGoccyYAML(t *testing.T) {
	wd, err := os.Getwd()
	if !testutils.NoError(t, err) {
		return
	}
	root, ok := findRepoRoot(wd)
	if !ok {
		t.Skip("go.work not found above " + wd + ": not running inside the happy repository")
	}
	dirs, ok := moduleDirs(t, root)
	if !ok {
		return
	}
	if len(dirs) == 0 {
		t.Fatal("no modules found")
	}
	for _, dir := range dirs {
		for _, msg := range checkModule(t, root, dir) {
			t.Error(msg + "; use go.yaml.in/yaml/v4")
		}
	}
}
