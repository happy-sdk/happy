// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package fsutils

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// ErrUnsafeDir is returned by [EnsurePrivateDir] when the directory exists but
// can not be trusted: it is a symlink, not a directory, owned by another user
// or writable by others. This happens when another account pre-creates a
// predictable path in a shared location such as /tmp.
var ErrUnsafeDir = errors.New("unsafe directory")

// managedDir returns the first absolute path listed in the environment
// variable name. Service managers (for example systemd, which sets
// RUNTIME_DIRECTORY, STATE_DIRECTORY, CACHE_DIRECTORY, LOGS_DIRECTORY and
// CONFIGURATION_DIRECTORY) export the directories they prepared for a service
// as a colon separated list. The variables are plain environment variables;
// nothing here depends on a service manager being present.
func managedDir(name string) string {
	val := os.Getenv(name)
	if val == "" {
		return ""
	}
	first, _, _ := strings.Cut(val, ":")
	if !filepath.IsAbs(first) {
		return ""
	}
	return filepath.Clean(first)
}

// ManagedDir returns the directory a service manager prepared for the process
// in the environment variable name (first entry when it lists several), or ""
// when unset or not absolute.
func ManagedDir(name string) string {
	return managedDir(name)
}

// homeJoin joins elem to the user home directory. It returns "" when the home
// directory is unknown so callers never end up with working directory
// relative paths.
func homeJoin(elem ...string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(append([]string{home}, elem...)...)
}

// windowsDataDir implements the windows data directory lookup. It returns ""
// when neither APPDATA nor USERPROFILE is set.
func windowsDataDir(appslug string, getenv func(string) string) string {
	if appData := getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, appslug)
	}
	if profile := getenv("USERPROFILE"); profile != "" {
		return filepath.Join(profile, "AppData", "Roaming", appslug)
	}
	return ""
}

// windowsStateDir implements the windows state directory lookup. It returns ""
// when neither LOCALAPPDATA nor USERPROFILE is set.
func windowsStateDir(appslug string, getenv func(string) string) string {
	if localAppData := getenv("LOCALAPPDATA"); localAppData != "" {
		return filepath.Join(localAppData, appslug, "State")
	}
	if profile := getenv("USERPROFILE"); profile != "" {
		return filepath.Join(profile, "AppData", "Local", appslug, "State")
	}
	return ""
}

// UserConfigDir returns the directory for the application configuration.
//
// CONFIGURATION_DIRECTORY (service manager provided) is used as is when set,
// otherwise the platform user config directory joined with appslug, which is
// where applications have always stored their profiles. "" is returned when no
// location can be determined.
func UserConfigDir(appslug string) string {
	if dir := managedDir("CONFIGURATION_DIRECTORY"); dir != "" {
		return dir
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, appslug)
}

// UserCacheDir returns the directory for the application cache.
//
// CACHE_DIRECTORY (service manager provided) is used as is when set,
// otherwise the platform user cache directory joined with appslug.
// "" is returned when no location can be determined.
func UserCacheDir(appslug string) string {
	if dir := managedDir("CACHE_DIRECTORY"); dir != "" {
		return dir
	}
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, appslug)
}

// UserLogsDir returns the log directory provided by a service manager
// (LOGS_DIRECTORY) or "" when there is none.
func UserLogsDir() string {
	return managedDir("LOGS_DIRECTORY")
}

// UserTempDir returns the base directory for temporary files of the
// application. On systems with a shared temporary directory the name carries
// the effective user id, so accounts running the same application never
// block each other on a directory owned by whoever ran it first.
func UserTempDir(appslug string) string {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return filepath.Join(os.TempDir(), appslug)
	}
	return filepath.Join(os.TempDir(), appslug+"-"+strconv.Itoa(os.Geteuid()))
}

// resolveDarwinRuntimeDir implements the darwin runtime directory lookup with
// its inputs injected so it can be tested on any platform. tempFallback is
// used when there is no home directory.
func resolveDarwinRuntimeDir(appslug string, uid int, getenv func(string) string, tempFallback string) string {
	// Directory prepared by a service manager.
	if val := getenv("RUNTIME_DIRECTORY"); val != "" {
		first, _, _ := strings.Cut(val, ":")
		if filepath.IsAbs(first) {
			return filepath.Clean(first)
		}
	}

	// Root user: use system-wide directory
	if uid == 0 {
		return filepath.Join("/var/run", appslug)
	}

	// User-specific location
	if home := getenv("HOME"); home != "" {
		return filepath.Join(home, "Library", "Application Support", appslug, "Runtime")
	}

	// No home: the per-user temporary directory.
	return tempFallback
}

// resolveRuntimeDir implements the unix runtime directory lookup with its
// inputs injected so it can be tested.
func resolveRuntimeDir(appslug string, uid int, getenv func(string) string, isDir func(string) bool, tmp string) string {
	// Directory prepared by a service manager.
	if val := getenv("RUNTIME_DIRECTORY"); val != "" {
		first, _, _ := strings.Cut(val, ":")
		if filepath.IsAbs(first) {
			return filepath.Clean(first)
		}
	}

	// Root user: use system-wide /run directory
	if uid == 0 {
		if runtime.GOOS == "openbsd" {
			return filepath.Join("/var/run", appslug)
		}
		return filepath.Join("/run", appslug)
	}

	// Non-root user: prefer XDG_RUNTIME_DIR
	if dir := getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, appslug)
	}

	// Standard user runtime directory
	userRuntimeDir := filepath.Join("/run/user", strconv.Itoa(uid), appslug)
	if isDir(filepath.Dir(userRuntimeDir)) {
		return userRuntimeDir
	}

	// No login session: a directory private to this user in the temp dir.
	return filepath.Join(tmp, appslug+"-"+strconv.Itoa(uid))
}

// EnsurePrivateDir creates path (and missing parents) with mode 0700 and
// verifies it can be trusted: it must be a real directory, not a symlink,
// owned by the effective user and not writable by group or others. Root only
// requires a real directory since it can not be tricked by an unprivileged
// user into using their files and may share service owned directories.
//
// Use it for directories in shared locations. A failure caused by another
// account's pre-created path matches [ErrUnsafeDir].
func EnsurePrivateDir(path string) error {
	return ensurePrivateDir(path, os.Geteuid())
}
