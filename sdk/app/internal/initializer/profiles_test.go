// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package initializer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
)

func profileSettings(allowCustom bool, additional ...string) *happy.Settings {
	return &happy.Settings{Profiles: happy.ProfileSettings{
		AllowCustom: settings.Bool(allowCustom),
		Additional:  additional,
	}}
}

func TestProfileAdditionalProfilesAreCreatedOnFirstRun(t *testing.T) {
	home := t.TempDir()
	s := profileSettings(false, "work")
	res := runIn(t, home, s, nil, nil)
	testutils.Assert(t, res.did, "first run must succeed: %s", res.logs)

	_, err := os.Stat(filepath.Join(res.vals["app.fs.path.config"], "profiles", "work", "profile.preferences"))
	testutils.NoError(t, err, "additional profile must be provided by default")

	res = runIn(t, home, s, []string{"--profile=work"}, nil)
	testutils.Assert(t, res.did, "run with the additional profile must succeed: %s", res.logs)
	testutils.Equal(t, "work", filepath.Base(res.vals["app.fs.path.profile.config"]))
}

func TestProfileNotListedIsRefusedWhenCustomNotAllowed(t *testing.T) {
	home := t.TempDir()
	s := profileSettings(false, "work")
	testutils.Assert(t, runIn(t, home, s, nil, nil).did, "first run must succeed")

	res := runIn(t, home, s, []string{"--profile=other"}, nil)
	testutils.Assert(t, !res.did, "unlisted profile must not run")
	testutils.ContainsString(t, res.logs, "is not allowed")
}

func TestProfileCustomAllowed(t *testing.T) {
	home := t.TempDir()
	s := profileSettings(true, "work")
	testutils.Assert(t, runIn(t, home, s, nil, nil).did, "first run must succeed")

	// custom profiles are allowed, but this one was never created
	res := runIn(t, home, s, []string{"--profile=other"}, nil)
	testutils.Assert(t, !res.did, "profile that does not exist must not run")
	testutils.ContainsString(t, res.logs, "does not exist")
	testutils.Assert(t, !strings.Contains(res.logs, "not allowed"), "custom profile must not be refused: %s", res.logs)
}

func TestProfileNameEmpty(t *testing.T) {
	res := runWith(t, profileSettings(false, "work"), []string{"--profile="}, nil)
	testutils.Assert(t, !res.did, "empty profile name must not run")
	testutils.ContainsString(t, res.logs, "profile name is empty")
}

func TestProfileDevelCreatedFromExisting(t *testing.T) {
	home := t.TempDir()
	plain := &happy.Settings{}
	testutils.Assert(t, runIn(t, home, plain, nil, nil).did, "first run must succeed")

	develSettings := &happy.Settings{Profiles: happy.ProfileSettings{EnableDevel: true}}
	res := runIn(t, home, develSettings, nil, nil)
	testutils.Assert(t, res.did, "run must succeed: %s", res.logs)
	testutils.Equal(t, "default-devel", filepath.Base(res.vals["app.fs.path.profile.config"]))
	_, err := os.Stat(filepath.Join(res.vals["app.fs.path.profile.config"], "profile.preferences"))
	testutils.NoError(t, err, "the devel profile must be created next to the existing one")
}

func TestProfilesDisabledDoesNotPersist(t *testing.T) {
	home := t.TempDir()
	res := runIn(t, home, &happy.Settings{Profiles: happy.ProfileSettings{Disabled: true}}, nil, nil)
	if !testutils.Assert(t, res.did, "run must succeed: %s", res.logs) {
		return
	}
	_, err := os.Stat(filepath.Join(res.vals["app.fs.path.config"], "profiles", "default", "profile.preferences"))
	testutils.Assert(t, os.IsNotExist(err), "no profile may be written when profiles are disabled, got %v", err)
}

func TestProfileCorruptPreferencesFailBoot(t *testing.T) {
	home := t.TempDir()
	first := runIn(t, home, &happy.Settings{}, nil, nil)
	testutils.Assert(t, first.did, "first run must succeed")

	pref := filepath.Join(first.vals["app.fs.path.config"], "profiles", "default", "profile.preferences")
	if !testutils.NoError(t, os.WriteFile(pref, []byte("not a gob stream"), 0o600)) {
		return
	}
	res := runIn(t, home, &happy.Settings{}, nil, nil)
	testutils.Assert(t, !res.did, "corrupt preferences must not run: %s", res.logs)
}

func TestProfileUnreadablePreferencesFailBoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permissions are not enforced for root")
	}
	home := t.TempDir()
	first := runIn(t, home, &happy.Settings{}, nil, nil)
	testutils.Assert(t, first.did, "first run must succeed")

	pref := filepath.Join(first.vals["app.fs.path.config"], "profiles", "default", "profile.preferences")
	if !testutils.NoError(t, os.Chmod(pref, 0)) {
		return
	}
	t.Cleanup(func() { _ = os.Chmod(pref, 0o600) })
	res := runIn(t, home, &happy.Settings{}, nil, nil)
	testutils.Assert(t, !res.did, "unreadable preferences must not run: %s", res.logs)
}

func TestProfileNameFollowsFlag(t *testing.T) {
	home := t.TempDir()
	s := profileSettings(false, "work")
	res := runIn(t, home, s, nil, nil)
	testutils.Assert(t, res.did, "first run must succeed: %s", res.logs)
	testutils.Equal(t, "default", res.vals["app.profile.name"])

	res = runIn(t, home, s, []string{"--profile=work"}, nil)
	testutils.Assert(t, res.did, "run with the additional profile must succeed: %s", res.logs)
	testutils.Equal(t, "work", res.vals["app.profile.name"])
}

func TestProfileDefaultProfileFileSelectsProfile(t *testing.T) {
	home := t.TempDir()
	s := profileSettings(false, "work")
	res := runIn(t, home, s, nil, nil)
	testutils.Assert(t, res.did, "first run must succeed: %s", res.logs)

	err := os.WriteFile(filepath.Join(res.vals["app.fs.path.config"], ".default.profile"), []byte("work\n"), 0600)
	if !testutils.NoError(t, err) {
		return
	}

	res = runIn(t, home, s, nil, nil)
	testutils.Assert(t, res.did, "run with .default.profile must succeed: %s", res.logs)
	testutils.Equal(t, "work", filepath.Base(res.vals["app.fs.path.profile.config"]))
}

func TestProfileNameCannotLeaveProfilesDir(t *testing.T) {
	home := t.TempDir()
	s := profileSettings(true, "work")
	first := runIn(t, home, s, nil, nil)
	testutils.Assert(t, first.did, "first run must succeed: %s", first.logs)

	// a directory next to profiles/ that looks like a profile
	outside := filepath.Join(first.vals["app.fs.path.config"], "outside")
	testutils.NoError(t, os.MkdirAll(outside, 0o700))
	testutils.NoError(t, os.WriteFile(filepath.Join(outside, "profile.preferences"), nil, 0o600))

	for _, name := range []string{"../outside", "work/../../outside", "/etc"} {
		res := runIn(t, home, s, []string{"--profile=" + name}, nil)
		testutils.Assert(t, !res.did, "profile %q must not run", name)
		testutils.ContainsString(t, res.logs, "invalid profile name")
	}
}
