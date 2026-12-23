// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package goutils

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/version"
)

func writeGoMod(t *testing.T, dir, content string) {
	t.Helper()
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0o644)) {
		t.FailNow()
	}
}

func TestContainsGoModfile(t *testing.T) {
	t.Run("present", func(t *testing.T) {
		dir := t.TempDir()
		writeGoMod(t, dir, "module example.com/test\n\ngo 1.25\n")

		got, ok := ContainsGoModfile(dir)
		testutils.Assert(t, ok, "expected go.mod to be found")
		testutils.Equal(t, filepath.Join(dir, "go.mod"), got)
	})

	t.Run("absent", func(t *testing.T) {
		_, ok := ContainsGoModfile(t.TempDir())
		testutils.Assert(t, !ok, "expected no go.mod to be found")
	})
}

func TestDependsOnHappy(t *testing.T) {
	const happy = "github.com/happy-sdk/happy"

	requires := []struct {
		name    string
		gomod   string
		wantVer string
	}{
		{"requires happy", "module example.com/test\n\ngo 1.25\n\nrequire " + happy + " v1.2.3\n", "v1.2.3"},
		{"require block", "module example.com/test\n\ngo 1.25\n\nrequire (\n\texample.com/other v1.0.0\n\t" + happy + " v1.4.5\n)\n", "v1.4.5"},
		{"prerelease", "module example.com/test\n\ngo 1.25\n\nrequire " + happy + " v1.0.0-rc.1\n", "v1.0.0-rc.1"},
		{"pseudo version", "module example.com/test\n\ngo 1.25\n\nrequire " + happy + " v0.0.0-20240101000000-abcdefabcdef\n", "v0.0.0-20240101000000-abcdefabcdef"},
		{"incompatible", "module example.com/test\n\ngo 1.25\n\nrequire " + happy + " v1.2.3+incompatible\n", "v1.2.3+incompatible"},
		{"with replace directive", "module example.com/test\n\ngo 1.25\n\nrequire " + happy + " v1.2.3\n\nreplace " + happy + " => ../happy\n", "v1.2.3"},
	}
	for _, tt := range requires {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeGoMod(t, dir, tt.gomod)
			ver, yes, err := DependsOnHappy(dir)
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Assert(t, yes, "expected yes=true")
			testutils.Equal(t, tt.wantVer, ver.String())
		})
	}

	t.Run("no go.mod", func(t *testing.T) {
		_, yes, err := DependsOnHappy(t.TempDir())
		testutils.NoError(t, err)
		testutils.Assert(t, !yes)
	})

	t.Run("is happy itself", func(t *testing.T) {
		dir := t.TempDir()
		writeGoMod(t, dir, "module "+happy+"\n\ngo 1.25\n")
		ver, yes, err := DependsOnHappy(dir)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Assert(t, yes)
		// The devel fallback version embeds a millisecond timestamp, which
		// differs between calls; compare everything before the build metadata.
		want, _, _ := strings.Cut(version.OfDir(dir).String(), "+")
		got, _, _ := strings.Cut(ver.String(), "+")
		testutils.Equal(t, want, got)
	})

	t.Run("does not require happy", func(t *testing.T) {
		dir := t.TempDir()
		writeGoMod(t, dir, "module example.com/test\n\ngo 1.25\n\nrequire example.com/other v1.0.0\n")
		_, yes, err := DependsOnHappy(dir)
		testutils.NoError(t, err)
		testutils.Assert(t, !yes)
	})

	t.Run("module path prefix is not happy", func(t *testing.T) {
		dir := t.TempDir()
		writeGoMod(t, dir, "module example.com/test\n\ngo 1.25\n\nrequire "+happy+"/pkg/x v1.2.3\n")
		_, yes, err := DependsOnHappy(dir)
		testutils.NoError(t, err)
		testutils.Assert(t, !yes)

		writeGoMod(t, dir, "module "+happy+"/pkg/x\n\ngo 1.25\n")
		_, yes, err = DependsOnHappy(dir)
		testutils.NoError(t, err)
		testutils.Assert(t, !yes)
	})

	t.Run("invalid require version", func(t *testing.T) {
		dir := t.TempDir()
		writeGoMod(t, dir, "module example.com/test\n\ngo 1.25\n\nrequire "+happy+" v1.2.x\n")
		_, yes, err := DependsOnHappy(dir)
		testutils.Error(t, err)
		testutils.Assert(t, !yes)
	})

	t.Run("short require version is normalized", func(t *testing.T) {
		// modfile accepts "v1" as a shorthand; version.Parse expands it.
		dir := t.TempDir()
		writeGoMod(t, dir, "module example.com/test\n\ngo 1.25\n\nrequire "+happy+" v1\n")
		ver, yes, err := DependsOnHappy(dir)
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Assert(t, yes)
		testutils.Equal(t, "v1.0.0", ver.String())
	})

	t.Run("malformed go.mod", func(t *testing.T) {
		dir := t.TempDir()
		writeGoMod(t, dir, "this is not a valid go.mod file {{{")
		_, yes, err := DependsOnHappy(dir)
		testutils.Error(t, err)
		testutils.Assert(t, !yes)
	})

	t.Run("go.mod is a directory", func(t *testing.T) {
		dir := t.TempDir()
		if !testutils.NoError(t, os.Mkdir(filepath.Join(dir, "go.mod"), 0o755)) {
			return
		}
		got, ok := ContainsGoModfile(dir)
		testutils.Equal(t, "", got)
		testutils.Assert(t, !ok)

		_, yes, err := DependsOnHappy(dir)
		testutils.NoError(t, err)
		testutils.Assert(t, !yes)
	})

	t.Run("unreadable go.mod", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("file permissions are not enforced for root")
		}
		dir := t.TempDir()
		writeGoMod(t, dir, "module example.com/test\n")
		if !testutils.NoError(t, os.Chmod(filepath.Join(dir, "go.mod"), 0)) {
			return
		}
		_, yes, err := DependsOnHappy(dir)
		testutils.Error(t, err)
		testutils.Assert(t, !yes)
	})
}

// TestIsGoRun confirms IsGoRun returns true when invoked from a `go test`
// binary, which (like `go run`) is compiled into a temp build directory.
func TestIsGoRun(t *testing.T) {
	testutils.Assert(t, IsGoRun(), "expected IsGoRun() to report true under `go test`")
}

func TestIsGoRunPath(t *testing.T) {
	// The paths do not exist, so they are built under a resolved temp
	// directory: the result must not depend on whether the system temp
	// directory is a symlink (/tmp on macOS).
	root, err := filepath.EvalSymlinks(t.TempDir())
	if !testutils.NoError(t, err) {
		return
	}
	at := func(p string) string {
		if p == "" {
			return ""
		}
		return root + filepath.FromSlash(p)
	}
	tests := []struct {
		name string
		exe  string
		tmp  string
		want bool
	}{
		{"go run binary", at("/go-build123/b001/exe/app"), root, true},
		{"go run binary trailing slash tmp", at("/go-build123/b001/exe/app"), root + string(filepath.Separator), true},
		{"tmp in home path", at("/home/u/tmp/go-build123/b001/exe/app"), at("/tmp"), false},
		{"tmp prefix sibling", root + "foo" + string(filepath.Separator) + "app", root, false},
		{"opt tmp", at("/opt/tmp/go-build123/b001/exe/app"), at("/tmp"), false},
		{"installed", at("/usr/local/bin/go-build123/b001/exe/app"), at("/tmp"), false},
		{"built under tmp without go-build", at("/artifacts/app"), root, false},
		{"go-build outside tmp", at("/home/u/go-build123/b001/exe/app"), at("/tmp"), false},
		{"go-build substring only", at("/my-go-build-tools/app"), root, false},
		{"tmp itself", root, root, false},
		{"go-build without digits", at("/go-build/b001/app"), root, false},
		{"go-build non-digit suffix", at("/go-build12a/b001/app"), root, false},
		{"empty exe", "", root, false},
		{"exe outside tmp via parent", at("/etc/app"), at("/tmp"), false},
		{"empty tmp", at("/go-build1/b001/exe/app"), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutils.Equal(t, tt.want, isGoRunPath(tt.exe, tt.tmp))
		})
	}
}

func TestIsGoRunPathSymlinks(t *testing.T) {
	realTmp, err := filepath.EvalSymlinks(t.TempDir())
	if !testutils.NoError(t, err) {
		return
	}
	exeDir := filepath.Join(realTmp, "go-build1", "b001", "exe")
	if !testutils.NoError(t, os.MkdirAll(exeDir, 0o755)) {
		return
	}
	exe := filepath.Join(exeDir, "app")
	if !testutils.NoError(t, os.WriteFile(exe, nil, 0o755)) {
		return
	}
	links := t.TempDir()

	t.Run("temp dir is symlink to dir holding go-build", func(t *testing.T) {
		link := filepath.Join(links, "l")
		if !testutils.NoError(t, os.Symlink(realTmp, link)) {
			return
		}
		testutils.Assert(t, isGoRunPath(exe, link), "expected go run binary to be recognised")
	})

	t.Run("exe reached through symlink", func(t *testing.T) {
		link := filepath.Join(links, "e")
		if !testutils.NoError(t, os.Symlink(realTmp, link)) {
			return
		}
		testutils.Assert(t, isGoRunPath(filepath.Join(link, "go-build1", "b001", "exe", "app"), realTmp),
			"expected go run binary to be recognised")
	})

	t.Run("temp dir is symlink to elsewhere", func(t *testing.T) {
		elsewhere := t.TempDir()
		link := filepath.Join(links, "x")
		if !testutils.NoError(t, os.Symlink(elsewhere, link)) {
			return
		}
		testutils.Assert(t, !isGoRunPath(exe, link), "exe outside the temp dir must not match")
	})
}

func TestIsGoRunIn(t *testing.T) {
	gotmp, err := filepath.EvalSymlinks(t.TempDir())
	if !testutils.NoError(t, err) {
		return
	}
	other, err := filepath.EvalSymlinks(t.TempDir())
	if !testutils.NoError(t, err) {
		return
	}
	exe := filepath.Join(gotmp, "go-build42", "b001", "exe", "app")

	testutils.Assert(t, isGoRunIn(exe, gotmp, other), "expected GOTMPDIR build to be recognised")
	testutils.Assert(t, isGoRunIn(exe, "", gotmp), "empty directory must be ignored")
	testutils.Assert(t, !isGoRunIn(exe, other), "exe outside the given directories must not match")
	testutils.Assert(t, !isGoRunIn(exe, ""), "empty directory alone must not match")
	testutils.Assert(t, !isGoRunIn(exe), "no directories must not match")
}
