// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gomodule

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"golang.org/x/mod/modfile"
)

func TestLoad(t *testing.T) {
	root := t.TempDir()
	rootMod := writeModule(t, root, ".", "example.com/x")
	nested := writeModule(t, root, "sub/nested", "example.com/x/sub/nested")

	t.Run("empty path", func(t *testing.T) {
		_, err := Load(nil, root, "")
		testutils.Error(t, err)
	})
	t.Run("dir and go.mod path agree", func(t *testing.T) {
		byDir, err := Load(nil, root, nested)
		if !testutils.NoError(t, err) {
			return
		}
		byFile, err := Load(nil, root, filepath.Join(nested, "go.mod"))
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, nested, byDir.Dir)
		testutils.Equal(t, byDir.Dir, byFile.Dir)
		testutils.Equal(t, filepath.Join(nested, "go.mod"), byDir.ModFilePath)
		testutils.Equal(t, byDir.ModFilePath, byFile.ModFilePath)
		testutils.Equal(t, "example.com/x/sub/nested", byDir.Import)
	})
	t.Run("tag prefix", func(t *testing.T) {
		p, err := Load(nil, root, nested)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, "sub/nested/", p.TagPrefix)
		p, err = Load(nil, root, rootMod)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, "", p.TagPrefix)
	})
	t.Run("missing go.mod", func(t *testing.T) {
		_, err := Load(nil, root, t.TempDir())
		testutils.Error(t, err)
	})
	t.Run("missing dir", func(t *testing.T) {
		_, err := Load(nil, root, filepath.Join(root, "nope"))
		testutils.Error(t, err)
	})
	t.Run("dir is a file", func(t *testing.T) {
		f := filepath.Join(root, "file.txt")
		if !testutils.NoError(t, os.WriteFile(f, []byte("x"), 0o644)) {
			return
		}
		_, err := Load(nil, root, f)
		testutils.Error(t, err)
	})
	t.Run("go.mod is a directory", func(t *testing.T) {
		d := t.TempDir()
		if !testutils.NoError(t, os.Mkdir(filepath.Join(d, "go.mod"), 0o755)) {
			return
		}
		_, err := Load(nil, d, d)
		if testutils.Error(t, err) {
			testutils.Assert(t, strings.Contains(err.Error(), "invalid module go.mod path"), "got %v", err)
		}
	})
	t.Run("invalid go.mod", func(t *testing.T) {
		d := t.TempDir()
		if !testutils.NoError(t, os.WriteFile(filepath.Join(d, "go.mod"), []byte("this is not a go.mod\n"), 0o644)) {
			return
		}
		_, err := Load(nil, d, d)
		testutils.Error(t, err)
	})
	t.Run("relative module dir", func(t *testing.T) {
		t.Chdir(root)
		p, err := Load(nil, root, filepath.Join("sub", "nested"))
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, nested, p.Dir)
		testutils.Equal(t, "sub/nested/", p.TagPrefix)
	})
	t.Run("relative go.mod path and root", func(t *testing.T) {
		t.Chdir(root)
		p, err := Load(nil, ".", filepath.Join("sub", "nested", "go.mod"))
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, nested, p.Dir)
		testutils.Equal(t, "sub/nested/", p.TagPrefix)
	})
}

func TestLoadAll(t *testing.T) {
	root := t.TempDir()
	writeModule(t, root, ".", "example.com/x")
	writeModule(t, root, "a", "example.com/x/a")
	writeModule(t, root, "a/deep/b", "example.com/x/a/deep/b")
	if !testutils.NoError(t, os.MkdirAll(filepath.Join(root, "empty"), 0o755)) {
		return
	}

	want := map[string]string{
		"example.com/x":          "",
		"example.com/x/a":        "a/",
		"example.com/x/a/deep/b": "a/deep/b/",
	}
	check := func(t *testing.T, pkgs []*Package) {
		t.Helper()
		got := map[string]string{}
		for _, p := range pkgs {
			got[p.Import] = p.TagPrefix
		}
		testutils.EqualAny(t, want, got)
		testutils.Equal(t, len(want), len(pkgs))
	}

	t.Run("absolute", func(t *testing.T) {
		pkgs, err := LoadAll(nil, root)
		if !testutils.NoError(t, err) {
			return
		}
		check(t, pkgs)
		// walk order is lexical: the root module comes first
		testutils.Equal(t, "example.com/x", pkgs[0].Import)
	})
	t.Run("relative wd", func(t *testing.T) {
		t.Chdir(root)
		pkgs, err := LoadAll(nil, ".")
		if !testutils.NoError(t, err) {
			return
		}
		check(t, pkgs)
	})
	t.Run("invalid nested go.mod", func(t *testing.T) {
		bad := t.TempDir()
		writeModule(t, bad, "ok", "example.com/ok")
		if !testutils.NoError(t, os.MkdirAll(filepath.Join(bad, "zbad"), 0o755)) ||
			!testutils.NoError(t, os.WriteFile(filepath.Join(bad, "zbad", "go.mod"), []byte("garbage\n"), 0o644)) {
			return
		}
		_, err := LoadAll(nil, bad)
		testutils.Error(t, err)
	})
	t.Run("missing wd", func(t *testing.T) {
		_, err := LoadAll(nil, filepath.Join(root, "nope"))
		testutils.Error(t, err)
	})
}

func TestCount(t *testing.T) {
	root := t.TempDir()
	n, err := Count(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 0, n)

	writeModule(t, root, ".", "example.com/x")
	writeModule(t, root, "a", "example.com/x/a")
	writeModule(t, root, "a/b/c", "example.com/x/a/b/c")
	if !testutils.NoError(t, os.MkdirAll(filepath.Join(root, "plain"), 0o755)) {
		return
	}
	n, err = Count(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 3, n)

	_, err = Count(filepath.Join(root, "nope"))
	testutils.Error(t, err)
}

func TestIsStandardLibrary(t *testing.T) {
	tests := map[string]bool{
		"fmt":                        true,
		"net/http":                   true,
		"encoding/json/v2":           true,
		"golang.org/x/mod/modfile":   false,
		"github.com/happy-sdk/happy": false,
		"example.com":                true, // single element: treated as stdlib
		"example.com/x":              false,
		"internal/abi":               true,
	}
	for in, want := range tests {
		t.Run(in, func(t *testing.T) {
			testutils.Equal(t, want, isStandardLibrary(in))
		})
	}
}

func TestIsModuleInModfile(t *testing.T) {
	mf, err := modfile.Parse("go.mod", []byte("module example.com/m\n\ngo 1.21\n\nrequire (\n\texample.com/a v1.0.0\n\texample.com/b v1.2.3 // indirect\n)\n"), nil)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, true, isModuleInModfile(mf, "example.com/a"))
	testutils.Equal(t, true, isModuleInModfile(mf, "example.com/b"))
	testutils.Equal(t, false, isModuleInModfile(mf, "example.com/c"))
	testutils.Equal(t, false, isModuleInModfile(mf, "example.com"))
}
