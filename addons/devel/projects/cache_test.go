// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package projects

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/happy-sdk/happy/addons/devel/project"
	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/sdk/session"
)

// cacheSession returns a session whose profile cache dir is cacheDir and whose
// working directory is wd (a directory that is not a project, so
// ensureWorkingDirIncluded adds nothing).
func cacheSession(t *testing.T, cacheDir, wd string, lifetime time.Duration) *session.Context {
	t.Helper()
	sess, _, cleanup, err := session.CreateTestSession(nil,
		options.NewOption("app.fs.path.profile.cache", cacheDir),
		options.NewOption("app.fs.path.wd", wd),
		options.NewOption("devel.projects.cache_list_lifetime", lifetime.String()),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	return sess
}

func writeCache(t *testing.T, dir string, created time.Time, prjs []project.DirInfo) {
	t.Helper()
	data, err := json.Marshal(&cacheList{CreatedAt: created, Prjs: prjs})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "projects-list-false-false.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadFromCache(t *testing.T) {
	prjs := []project.DirInfo{{Path: "/some/project", HappyVersion: "v1.0.0", Version: "v1.0.0"}}

	tests := []struct {
		name      string
		setup     func(t *testing.T, dir string)
		wantFound bool
	}{
		{"missing file", func(t *testing.T, dir string) {}, false},
		{"corrupt file", func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "projects-list-false-false.json"), []byte("{not json"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, false},
		{"expired", func(t *testing.T, dir string) { writeCache(t, dir, time.Now().Add(-2*time.Hour), prjs) }, false},
		{"valid", func(t *testing.T, dir string) { writeCache(t, dir, time.Now(), prjs) }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cacheDir, wd := t.TempDir(), t.TempDir()
			tt.setup(t, cacheDir)
			sess := cacheSession(t, cacheDir, wd, time.Hour)

			got, found := New().loadFromCache(sess, false, false)
			if found != tt.wantFound {
				t.Fatalf("found = %v, want %v", found, tt.wantFound)
			}
			if tt.wantFound && (len(got) != 1 || got[0].Path != "/some/project") {
				t.Fatalf("projects = %+v", got)
			}
		})
	}
}

func TestSaveToCacheRoundTrip(t *testing.T) {
	cacheDir, wd := t.TempDir(), t.TempDir()
	sess := cacheSession(t, cacheDir, wd, time.Hour)
	api := New()

	if err := api.saveToCache(sess, []project.DirInfo{{Path: "/p", HappyVersion: "v1.0.0", Version: "v1.0.0"}}, false, false); err != nil {
		t.Fatal(err)
	}
	got, found := api.loadFromCache(sess, false, false)
	if !found || len(got) != 1 || got[0].Path != "/p" {
		t.Fatalf("round trip failed: found=%v got=%+v", found, got)
	}
}

func TestSaveToCacheMissingDir(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does", "not", "exist")
	sess := cacheSession(t, missing, t.TempDir(), time.Hour)

	if err := New().saveToCache(sess, nil, false, false); err == nil {
		t.Fatal("expected an error when the cache directory is missing")
	}
	if _, err := os.Stat(missing); err == nil {
		t.Fatal("saveToCache must not create the cache directory")
	}
}

func TestSaveToCacheRoundTripEmptyVersions(t *testing.T) {
	cacheDir, wd := t.TempDir(), t.TempDir()
	sess := cacheSession(t, cacheDir, wd, time.Hour)
	api := New()

	in := []project.DirInfo{
		{Path: "/novers", HasGit: true},
		{Path: "/full", HappyVersion: "v1.2.3", Version: "v0.1.0", DependsOnHappy: true},
	}
	if err := api.saveToCache(sess, in, false, false); err != nil {
		t.Fatal(err)
	}
	got, found := api.loadFromCache(sess, false, false)
	if !found || len(got) != 2 {
		t.Fatalf("round trip failed: found=%v got=%+v", found, got)
	}
	for i := range in {
		if got[i] != in[i] {
			t.Errorf("project %d = %+v, want %+v", i, got[i], in[i])
		}
	}
}
