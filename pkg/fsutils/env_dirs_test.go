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

func TestManagedDirValues(t *testing.T) {
	const name = "HAPPY_TEST_MANAGED_DIR"
	tests := []struct {
		name string
		set  bool
		val  string
		want string
	}{
		{"unset", false, "", ""},
		{"empty", true, "", ""},
		{"relative", true, "var/lib/app", ""},
		{"dot relative", true, "./app", ""},
		{"absolute", true, "/var/lib/app", "/var/lib/app"},
		{"absolute is cleaned", true, "/var/lib//app/../app/", "/var/lib/app"},
		{"colon separated uses first", true, "/var/lib/app:/var/lib/other", "/var/lib/app"},
		{"first entry is cleaned", true, "/var/./lib/app/:/other", "/var/lib/app"},
		{"first relative is not skipped", true, "rel:/var/lib/app", ""},
		{"leading colon", true, ":/var/lib/app", ""},
	}
	if runtime.GOOS == "windows" {
		t.Skip("service manager directories are not used on windows")
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.set {
				t.Setenv(name, tt.val)
			} else {
				// Setenv registers the restore; Unsetenv makes it really unset.
				t.Setenv(name, "x")
				testutils.NoError(t, os.Unsetenv(name))
			}
			testutils.Equal(t, tt.want, ManagedDir(name))
		})
	}
}

func TestUserLogsDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("service manager directories are not used on windows")
	}
	t.Setenv("LOGS_DIRECTORY", "")
	testutils.Equal(t, "", UserLogsDir())

	t.Setenv("LOGS_DIRECTORY", "logs")
	testutils.Equal(t, "", UserLogsDir())

	t.Setenv("LOGS_DIRECTORY", "/var/log/app/")
	testutils.Equal(t, "/var/log/app", UserLogsDir())

	t.Setenv("LOGS_DIRECTORY", "/var/log/app:/var/log/other")
	testutils.Equal(t, "/var/log/app", UserLogsDir())
}

func TestUserTempDirContainsEuid(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		t.Skip("os.TempDir is already per user")
	}
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	got := UserTempDir("app")
	testutils.Equal(t, filepath.Join(tmp, "app-"+strconv.Itoa(os.Geteuid())), got)
	testutils.Assert(t, filepath.IsAbs(got), "expected absolute path, got %q", got)

	// Different applications never share a directory.
	testutils.Assert(t, got != UserTempDir("other"), "expected per application directories")
}

func TestUserDataAndStateDirLinux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux specific")
	}
	clear := func(t *testing.T) {
		for _, k := range []string{"STATE_DIRECTORY", "XDG_DATA_HOME", "XDG_STATE_HOME", "HOME"} {
			t.Setenv(k, "")
		}
	}

	t.Run("xdg set", func(t *testing.T) {
		clear(t)
		data, state := t.TempDir(), t.TempDir()
		t.Setenv("XDG_DATA_HOME", data)
		t.Setenv("XDG_STATE_HOME", state)
		testutils.Equal(t, filepath.Join(data, "app"), UserDataDir("app"))
		testutils.Equal(t, filepath.Join(state, "app"), UserStateDir("app"))
	})

	t.Run("xdg unset uses home", func(t *testing.T) {
		clear(t)
		home := t.TempDir()
		t.Setenv("HOME", home)
		testutils.Equal(t, filepath.Join(home, ".local", "share", "app"), UserDataDir("app"))
		testutils.Equal(t, filepath.Join(home, ".local", "state", "app"), UserStateDir("app"))
	})

	t.Run("state directory wins", func(t *testing.T) {
		clear(t)
		sd := t.TempDir()
		t.Setenv("STATE_DIRECTORY", sd+":"+t.TempDir())
		t.Setenv("XDG_DATA_HOME", t.TempDir())
		t.Setenv("XDG_STATE_HOME", t.TempDir())
		t.Setenv("HOME", t.TempDir())
		testutils.Equal(t, filepath.Join(sd, "data"), UserDataDir("app"))
		testutils.Equal(t, sd, UserStateDir("app"))
	})

	t.Run("relative state directory is ignored", func(t *testing.T) {
		clear(t)
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("STATE_DIRECTORY", "state")
		testutils.Equal(t, filepath.Join(home, ".local", "share", "app"), UserDataDir("app"))
		testutils.Equal(t, filepath.Join(home, ".local", "state", "app"), UserStateDir("app"))
	})

	t.Run("no home", func(t *testing.T) {
		clear(t)
		testutils.Equal(t, "", UserDataDir("app"))
		testutils.Equal(t, "", UserStateDir("app"))
	})
}

func TestSELinuxContextHelpers(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		t.Skip("selinux helpers are not available")
	}
	valid := func(c string) bool {
		// No context is "", an existing one looks like user:role:type:level.
		return c == "" || countByte(c, ':') >= 2
	}
	file := filepath.Join(t.TempDir(), "f.txt")
	testutils.NoError(t, os.WriteFile(file, []byte("x"), 0o600))

	ctx, err := SELinuxContext(file)
	if testutils.NoError(t, err) {
		testutils.Assert(t, valid(ctx), "unexpected context %q", ctx)
	}

	f, err := os.Open(file)
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = f.Close() }()
	fctx, err := FileSELinuxContext(f)
	if testutils.NoError(t, err) {
		testutils.Equal(t, ctx, fctx)
	}

	// A missing path is an error, never an empty context.
	missing := filepath.Join(t.TempDir(), "missing")
	ctx, err = SELinuxContext(missing)
	testutils.ErrorIs(t, err, os.ErrNotExist)
	testutils.Equal(t, "", ctx)

	// A closed file can not be inspected.
	_ = f.Close()
	fctx, err = FileSELinuxContext(f)
	testutils.Error(t, err)
	testutils.Equal(t, "", fctx)
}

func countByte(s string, b byte) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			n++
		}
	}
	return n
}
