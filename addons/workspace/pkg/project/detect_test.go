// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/goutils"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/version"
)

// finder is the finder of the tests: the default file name and the rule that
// a Go module depending on happy is a project.
var finder = Finder{Detector: goutils.DependsOnHappy}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); !testutils.NoError(t, err) {
		t.FailNow()
	}
	if err := os.WriteFile(path, []byte(content), 0o600); !testutils.NoError(t, err) {
		t.FailNow()
	}
}

func TestDetect(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(t *testing.T, dir string)
		found      bool
		hasConfig  bool
		dependsOn  bool
		hasGit     bool
		wantErr    bool
		happyMatch string
	}{
		{name: "empty", setup: func(t *testing.T, dir string) {}},
		{name: "config only", setup: func(t *testing.T, dir string) { writeConfig(t, dir) }, found: true, hasConfig: true},
		{
			name: "go.mod only, happy module",
			setup: func(t *testing.T, dir string) {
				writeFile(t, filepath.Join(dir, "go.mod"), "module github.com/happy-sdk/happy\n\ngo 1.24\n")
			},
			found: true, dependsOn: true,
		},
		{
			name: "go.mod only, unrelated module",
			setup: func(t *testing.T, dir string) {
				writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/x\n\ngo 1.24\n")
			},
		},
		{
			name: "go.mod requiring happy",
			setup: func(t *testing.T, dir string) {
				writeFile(t, filepath.Join(dir, "go.mod"),
					"module example.com/x\n\ngo 1.24\n\nrequire github.com/happy-sdk/happy v1.2.3\n")
			},
			found: true, dependsOn: true, happyMatch: "v1.2.3",
		},
		{
			name: "invalid go.mod",
			setup: func(t *testing.T, dir string) {
				writeFile(t, filepath.Join(dir, "go.mod"), "this is not a go.mod\n")
			},
			wantErr: true,
		},
		{name: "git only", setup: gitInit, found: true, hasGit: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.setup(t, dir)

			info, found, err := finder.Detect(dir)
			if tt.wantErr {
				testutils.Assert(t, err != nil, "expected an error")
				return
			}
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, tt.found, found)
			testutils.Equal(t, tt.hasConfig, info.HasConfigFile)
			testutils.Equal(t, tt.dependsOn, info.DependsOnHappy)
			testutils.Equal(t, tt.hasGit, info.HasGit)
			testutils.Equal(t, dir, info.Path)
			if tt.hasConfig {
				testutils.Equal(t, filepath.Join(dir, DefaultFileName), info.ConfigFile)
			} else {
				testutils.Equal(t, "", info.ConfigFile)
			}
			if tt.happyMatch != "" {
				testutils.Equal(t, tt.happyMatch, info.HappyVersion.String())
			}
		})
	}
}

func TestDetectRelativePathIsAbsolute(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir)
	t.Chdir(dir)

	info, found, err := finder.Detect(".")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, found, "expected the project to be found")
	testutils.Assert(t, filepath.IsAbs(info.Path), "path must be absolute: %s", info.Path)
}

func TestDirInfoJSON(t *testing.T) {
	tests := []struct {
		name string
		in   DirInfo
	}{
		{name: "empty versions", in: DirInfo{Path: "/p", HasGit: true}},
		{name: "set versions", in: DirInfo{
			Path: "/p", HasConfigFile: true, ConfigFile: "/p/.happy.yaml",
			HappyVersion: version.Version("v1.2.3"), Version: version.Version("v0.4.5"),
			DependsOnHappy: true,
		}},
		{name: "only one version", in: DirInfo{Path: "/p", Version: version.Version("v1.0.0")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := json.Marshal(tt.in)
			if !testutils.NoError(t, err) {
				return
			}
			var out DirInfo
			if !testutils.NoError(t, json.Unmarshal(b, &out), "json: %s", b) {
				return
			}
			testutils.EqualAny(t, tt.in, out)
		})
	}
}

func TestDirInfoUnmarshalResetsVersions(t *testing.T) {
	d := DirInfo{Version: version.Version("v1.0.0"), HappyVersion: version.Version("v1.0.0")}
	if !testutils.NoError(t, json.Unmarshal([]byte(`{"path":"/p"}`), &d)) {
		return
	}
	testutils.Equal(t, "", d.Version.String())
	testutils.Equal(t, "", d.HappyVersion.String())
}

func TestDirInfoUnmarshalErrors(t *testing.T) {
	for name, in := range map[string]string{
		"invalid version":       `{"version":"not-a-version"}`,
		"invalid happy version": `{"happy_version":"nope"}`,
		"malformed json":        `{"path":`,
		"wrong type":            `{"has_git":"yes"}`,
	} {
		t.Run(name, func(t *testing.T) {
			var d DirInfo
			testutils.Assert(t, json.Unmarshal([]byte(in), &d) != nil, "expected an error for %s", in)
		})
	}
}

func TestDetectOtherFileNameIsNotAProject(t *testing.T) {
	dir := t.TempDir()
	// The directory has the default project file only; the finder looks for
	// another name.
	writeConfig(t, dir)
	f := Finder{File: ".acme.yaml"}

	_, found, err := f.Detect(dir)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, !found, "a directory with only a file of another name is not a project")
	testutils.Assert(t, !f.IsProjectDir(dir, false), "IsProjectDir must not accept the other file name")
	_, ok := f.ContainsConfigFile(dir)
	testutils.Assert(t, !ok, "the other file name must not be found")

	writeFile(t, filepath.Join(dir, ".acme.yaml"), "version: \"1\"\n")
	info, found, err := f.Detect(dir)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, found && info.HasConfigFile, "the named file makes a project")
	testutils.Equal(t, filepath.Join(dir, ".acme.yaml"), info.ConfigFile)
	testutils.Equal(t, ".acme.yaml", f.FileName())
	testutils.Equal(t, DefaultFileName, Finder{}.FileName())
}

func TestDetectWithoutDetectorIgnoresGoModules(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"),
		"module example.com/x\n\ngo 1.24\n\nrequire github.com/happy-sdk/happy v1.2.3\n")

	info, found, err := Finder{}.Detect(dir)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, !found && !info.DependsOnHappy, "a finder without a detector has no module rule")
	testutils.Assert(t, !Finder{}.IsProjectDir(dir, false), "not a project without a detector")
}

func TestDetectorErrorIsReturned(t *testing.T) {
	f := Finder{Detector: func(string) (version.Version, bool, error) {
		return "", false, os.ErrInvalid
	}}
	_, _, err := f.Detect(t.TempDir())
	testutils.ErrorIs(t, err, os.ErrInvalid)
	testutils.Assert(t, !f.IsProjectDir(t.TempDir(), false), "a failing detector does not make a project")
}
