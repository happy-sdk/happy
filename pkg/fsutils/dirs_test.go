// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package fsutils

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestManagedDir(t *testing.T) {
	t.Setenv("HAPPY_TEST_MANAGED", "")
	testutils.Equal(t, "", managedDir("HAPPY_TEST_MANAGED"))

	t.Setenv("HAPPY_TEST_MANAGED", "/var/lib/app")
	testutils.Equal(t, "/var/lib/app", managedDir("HAPPY_TEST_MANAGED"))

	// A list of directories: the first one is used.
	t.Setenv("HAPPY_TEST_MANAGED", "/var/lib/app:/var/lib/other")
	testutils.Equal(t, "/var/lib/app", managedDir("HAPPY_TEST_MANAGED"))

	// Relative paths are never trusted.
	t.Setenv("HAPPY_TEST_MANAGED", "relative/dir")
	testutils.Equal(t, "", managedDir("HAPPY_TEST_MANAGED"))
}

func TestUserStateAndDataDirManaged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("service manager directories are not used on windows")
	}
	state := t.TempDir()
	t.Setenv("STATE_DIRECTORY", state)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("HOME", "") // service account without a home
	testutils.Equal(t, state, UserStateDir("app"))
	testutils.Equal(t, filepath.Join(state, "data"), UserDataDir("app"))
}

func TestUserConfigAndCacheDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("service manager directories are not used on windows")
	}
	cfg := t.TempDir()
	cache := t.TempDir()
	t.Setenv("CONFIGURATION_DIRECTORY", cfg)
	t.Setenv("CACHE_DIRECTORY", cache)
	testutils.Equal(t, cfg, UserConfigDir("app"))
	testutils.Equal(t, cache, UserCacheDir("app"))

	// Without service manager variables the platform locations are
	// unchanged, so existing installations keep finding their profiles.
	t.Setenv("CONFIGURATION_DIRECTORY", "")
	t.Setenv("CACHE_DIRECTORY", "")
	xdgCfg := t.TempDir()
	xdgCache := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgCfg)
	t.Setenv("XDG_CACHE_HOME", xdgCache)
	t.Setenv("HOME", t.TempDir())
	if runtime.GOOS == "linux" {
		testutils.Equal(t, filepath.Join(xdgCfg, "app"), UserConfigDir("app"))
		testutils.Equal(t, filepath.Join(xdgCache, "app"), UserCacheDir("app"))
	}
}

func TestUserDirsWithoutHome(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux specific")
	}
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME",
		"STATE_DIRECTORY", "CONFIGURATION_DIRECTORY", "CACHE_DIRECTORY"} {
		t.Setenv(k, "")
	}
	// Unresolvable locations are reported as empty, never as a path
	// relative to the working directory.
	testutils.Equal(t, "", UserConfigDir("app"))
	testutils.Equal(t, "", UserCacheDir("app"))
	testutils.Equal(t, "", UserDataDir("app"))
	testutils.Equal(t, "", UserStateDir("app"))
}

func TestResolveRuntimeDir(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	never := func(string) bool { return false }
	always := func(string) bool { return true }
	tmp := filepath.Join(string(filepath.Separator), "tmp")

	// systemd RuntimeDirectory= wins for everyone.
	testutils.Equal(t, "/run/app",
		resolveRuntimeDir("app", 998, env(map[string]string{"RUNTIME_DIRECTORY": "/run/app"}), never, tmp))
	testutils.Equal(t, "/run/app",
		resolveRuntimeDir("app", 0, env(map[string]string{"RUNTIME_DIRECTORY": "/run/app"}), never, tmp))

	testutils.Equal(t, "/run/user/1000/app",
		resolveRuntimeDir("app", 1000, env(map[string]string{"XDG_RUNTIME_DIR": "/run/user/1000"}), never, tmp))

	// No login session (InaccessiblePaths=/run/user, no XDG_RUNTIME_DIR):
	// the fallback must be private to the user, not a shared /tmp/<slug>.
	testutils.Equal(t, filepath.Join(tmp, "app-998"),
		resolveRuntimeDir("app", 998, env(nil), never, tmp))
	testutils.Equal(t, filepath.Join(tmp, "app-999"),
		resolveRuntimeDir("app", 999, env(nil), never, tmp))

	testutils.Equal(t, "/run/user/1000/app",
		resolveRuntimeDir("app", 1000, env(nil), always, tmp))
}

func TestUserTempDirIsPerUser(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		t.Skip("os.TempDir is already per user")
	}
	t.Setenv("TMPDIR", "/tmp")
	testutils.Equal(t, "/tmp/app-"+strconv.Itoa(os.Geteuid()), UserTempDir("app"))
}

func TestEnsurePrivateDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions")
	}
	base := t.TempDir()

	// created with 0700
	dir := filepath.Join(base, "mine")
	if !testutils.NoError(t, EnsurePrivateDir(dir)) {
		return
	}
	st, err := os.Stat(dir)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, os.FileMode(0700), st.Mode().Perm())

	// idempotent
	testutils.NoError(t, EnsurePrivateDir(dir))

	// a symlink planted in a shared location is refused
	link := filepath.Join(base, "link")
	if !testutils.NoError(t, os.Symlink(t.TempDir(), link)) {
		return
	}
	testutils.ErrorIs(t, EnsurePrivateDir(link), ErrUnsafeDir)

	// a regular file is refused
	file := filepath.Join(base, "file")
	if !testutils.NoError(t, os.WriteFile(file, nil, 0600)) {
		return
	}
	testutils.ErrorIs(t, EnsurePrivateDir(file), ErrUnsafeDir)

	// a directory writable by others is refused
	open := filepath.Join(base, "open")
	if !testutils.NoError(t, os.Mkdir(open, 0o755)) {
		return
	}
	if !testutils.NoError(t, os.Chmod(open, 0o777)) {
		return
	}
	testutils.ErrorIs(t, EnsurePrivateDir(open), ErrUnsafeDir)
}

func TestEnsurePrivateDirForeignOwner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix ownership")
	}
	dir := filepath.Join(t.TempDir(), "theirs")
	if !testutils.NoError(t, os.Mkdir(dir, 0o700)) {
		return
	}
	// Pretend to be another (non-root) user: the directory is owned by
	// somebody else, as if pre-created by another account.
	testutils.ErrorIs(t, ensurePrivateDir(dir, os.Geteuid()+4242), ErrUnsafeDir)

	// root must not trust a directory owned by another uid either: an
	// unprivileged user can pre-create the predictable /tmp/<slug>-0.
	testutils.ErrorIs(t, ensurePrivateDir(dir, 0), ErrUnsafeDir)
	if os.Geteuid() != 0 {
		testutils.NoError(t, ensurePrivateDir(dir, os.Geteuid()))
	}
}

func TestResolveDarwinRuntimeDir(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	const tmp = "/var/folders/xx/T/app"

	// service manager directory wins, also over root
	testutils.Equal(t, "/srv/run/app", resolveDarwinRuntimeDir("app", 501, env(map[string]string{
		"RUNTIME_DIRECTORY": "/srv/run/app:/other", "HOME": "/Users/u"}), tmp))
	testutils.Equal(t, "/srv/run/app", resolveDarwinRuntimeDir("app", 0, env(map[string]string{
		"RUNTIME_DIRECTORY": "/srv/run/app"}), tmp))
	// relative values are never trusted
	testutils.Equal(t, "/var/run/app", resolveDarwinRuntimeDir("app", 0, env(map[string]string{
		"RUNTIME_DIRECTORY": "rel"}), tmp))
	// root
	testutils.Equal(t, "/var/run/app", resolveDarwinRuntimeDir("app", 0, env(map[string]string{
		"HOME": "/var/root"}), tmp))
	// user with home
	testutils.Equal(t, "/Users/u/Library/Application Support/app/Runtime",
		resolveDarwinRuntimeDir("app", 501, env(map[string]string{"HOME": "/Users/u"}), tmp))
	// no home: per-user temp dir, never a shared /tmp/<slug>
	testutils.Equal(t, tmp, resolveDarwinRuntimeDir("app", 501, env(nil), tmp))
}

func TestWindowsDirs(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	j := filepath.Join

	testutils.Equal(t, j("C:/Roam", "app"), windowsDataDir("app", env(map[string]string{"APPDATA": "C:/Roam", "USERPROFILE": "C:/u"})))
	testutils.Equal(t, j("C:/u", "AppData", "Roaming", "app"), windowsDataDir("app", env(map[string]string{"USERPROFILE": "C:/u"})))
	testutils.Equal(t, "", windowsDataDir("app", env(nil)))

	testutils.Equal(t, j("C:/Loc", "app", "State"), windowsStateDir("app", env(map[string]string{"LOCALAPPDATA": "C:/Loc"})))
	testutils.Equal(t, j("C:/u", "AppData", "Local", "app", "State"), windowsStateDir("app", env(map[string]string{"USERPROFILE": "C:/u"})))
	testutils.Equal(t, "", windowsStateDir("app", env(nil)))
}
