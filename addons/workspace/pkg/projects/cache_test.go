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

	"github.com/happy-sdk/happy/addons/workspace/pkg/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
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
		options.NewOption("workspace.projects.cache_list_lifetime", lifetime.String()),
	)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	t.Cleanup(cleanup)
	return sess
}

func writeCache(t *testing.T, dir string, created time.Time, prjs []project.DirInfo) {
	t.Helper()
	data, err := json.Marshal(&cacheList{CreatedAt: created, Prjs: prjs})
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, "projects-list-false-false.json"), data, 0o600)) {
		t.FailNow()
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
			if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, "projects-list-false-false.json"), []byte("{not json"), 0o600)) {
				t.FailNow()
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

			got, found := newAPI().loadFromCache(sess, false, false)
			if !testutils.Equal(t, tt.wantFound, found, "found") {
				return
			}
			if tt.wantFound {
				testutils.Assert(t, len(got) == 1 && got[0].Path == "/some/project", "projects = %+v", got)
			}
		})
	}
}

func TestSaveToCacheRoundTrip(t *testing.T) {
	cacheDir, wd := t.TempDir(), t.TempDir()
	sess := cacheSession(t, cacheDir, wd, time.Hour)
	api := newAPI()

	if !testutils.NoError(t, api.saveToCache(sess, []project.DirInfo{{Path: "/p", HappyVersion: "v1.0.0", Version: "v1.0.0"}}, false, false)) {
		return
	}
	got, found := api.loadFromCache(sess, false, false)
	testutils.Assert(t, found && len(got) == 1 && got[0].Path == "/p", "round trip failed: found=%v got=%+v", found, got)
}

func TestSaveToCacheMissingDir(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does", "not", "exist")
	sess := cacheSession(t, missing, t.TempDir(), time.Hour)

	if !testutils.Error(t, newAPI().saveToCache(sess, nil, false, false), "expected an error when the cache directory is missing") {
		return
	}
	_, err := os.Stat(missing)
	testutils.Error(t, err, "saveToCache must not create the cache directory")
}

func TestSaveToCacheRoundTripEmptyVersions(t *testing.T) {
	cacheDir, wd := t.TempDir(), t.TempDir()
	sess := cacheSession(t, cacheDir, wd, time.Hour)
	api := newAPI()

	in := []project.DirInfo{
		{Path: "/novers", HasGit: true},
		{Path: "/full", HappyVersion: "v1.2.3", Version: "v0.1.0", DependsOnHappy: true},
	}
	if !testutils.NoError(t, api.saveToCache(sess, in, false, false)) {
		return
	}
	got, found := api.loadFromCache(sess, false, false)
	if !testutils.Assert(t, found && len(got) == 2, "round trip failed: found=%v got=%+v", found, got) {
		return
	}
	for i := range in {
		testutils.Equal(t, in[i], got[i], "project %d", i)
	}
}

// Settings saved before the discovery settings moved are read under the
// legacy prefix. A legacy value that is set wins; an unset one changes
// nothing.
func TestLegacyKeyPrefix(t *testing.T) {
	sess, _, cleanup, err := session.CreateTestSession(nil,
		options.NewOption("workspace.projects.cache_list_lifetime", "1h"),
		options.NewOption("workspace.projects.search_path_ignore", "new"),
		options.NewOption("old.projects.cache_list_lifetime", "5m"),
		options.NewOption("old.projects.cache_list_disabled", "true"),
	)
	if !testutils.NoError(t, err) {
		return
	}
	t.Cleanup(cleanup)

	legacy := New(Config{LegacyKeyPrefix: "old.projects"})
	testutils.Equal(t, 5*time.Minute, legacy.cacheLifetime(sess))
	testutils.Assert(t, legacy.cacheDisabled(sess), "legacy cache_list_disabled must apply")
	testutils.EqualAny(t, []string{"new"}, legacy.fields(sess, "search_path_ignore"))

	current := New(Config{})
	testutils.Equal(t, time.Hour, current.cacheLifetime(sess))
	testutils.Assert(t, !current.cacheDisabled(sess), "no legacy prefix, no legacy value")
}
