// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

// Package goutils provides small helpers for inspecting a Go module's
// go.mod and detecting how the program is being run, used by Happy's own
// app/CLI bootstrap and maintainer tooling.
package goutils

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/happy-sdk/happy/pkg/version"
	"golang.org/x/mod/modfile"
)

// ContainsGoModfile reports whether dir contains a regular go.mod file (not a
// directory), returning its path if so.
func ContainsGoModfile(dir string) (string, bool) {
	gomod := filepath.Join(dir, "go.mod")
	if info, err := os.Stat(gomod); err == nil && info.Mode().IsRegular() {
		return gomod, true
	}
	return "", false
}

// DependsOnHappy reports whether the Go module rooted at dir is the
// github.com/happy-sdk/happy module itself, or requires it. If dir has no
// go.mod, yes is false and err is nil. ver is the happy version: the
// directory's own version (via version.OfDir) if dir is the happy module
// itself, or the required version otherwise; ver is unset (yes is false)
// if dir doesn't depend on happy at all.
func DependsOnHappy(dir string) (ver version.Version, yes bool, err error) {
	gomod, ok := ContainsGoModfile(dir)
	if !ok {
		return
	}

	var (
		data    []byte
		modFile *modfile.File
	)

	data, err = os.ReadFile(gomod)
	if err != nil {
		return
	}

	modFile, err = modfile.Parse(gomod, data, nil)
	if err != nil {
		return
	}

	if modFile.Module != nil {
		if modFile.Module.Mod.Path == "github.com/happy-sdk/happy" {
			yes = true
			ver = version.OfDir(dir)
			return
		}
	}

	// Check all require statements for github.com/happy-sdk/happy
	for _, req := range modFile.Require {
		if req.Mod.Path == "github.com/happy-sdk/happy" {
			ver, err = version.Parse(req.Mod.Version)
			if err != nil {
				return
			}
			yes = true
			return
		}
	}

	return
}

// IsGoRun detects if the program is running via 'go run', that is when the
// executable lives in a go-build work directory inside the directory named by
// the GOTMPDIR environment variable, or inside the OS temp dir.
func IsGoRun() bool {
	executable, err := os.Executable()
	if err != nil {
		return false
	}
	return isGoRunIn(executable, os.Getenv("GOTMPDIR"), os.TempDir())
}

// isGoRunIn reports whether exe is a go run binary inside any of the given
// directories. Empty directories are ignored; a relative one is made absolute.
func isGoRunIn(exe string, dirs ...string) bool {
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		if isGoRunPath(exe, dir) {
			return true
		}
	}
	return false
}

// isGoRunPath reports whether exe is located inside tmp and one of its
// path elements is a go-build work directory (go-build<digits>). Symlinks in
// both paths are resolved first.
func isGoRunPath(exe, tmp string) bool {
	if exe == "" || tmp == "" {
		return false
	}
	rel, err := filepath.Rel(resolvePath(tmp), resolvePath(exe))
	if err != nil || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	for _, elem := range strings.Split(rel, string(filepath.Separator)) {
		if isGoBuildDir(elem) {
			return true
		}
	}
	return false
}

// resolvePath returns p with symlinks resolved, or the cleaned p when it
// cannot be resolved.
func resolvePath(p string) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(p)
}

func isGoBuildDir(name string) bool {
	digits, ok := strings.CutPrefix(name, "go-build")
	if !ok || digits == "" {
		return false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
