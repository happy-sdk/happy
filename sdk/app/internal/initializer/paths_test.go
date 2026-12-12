// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package initializer_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/app"
	"github.com/happy-sdk/happy/sdk/app/internal/initializer"
	"github.com/happy-sdk/happy/sdk/session"
)

const pathOpts = "app.fs.path.run,app.fs.path.tmp,app.fs.path.state,app.fs.path.data,app.fs.path.config,app.fs.path.cache,app.fs.path.pids,app.fs.path.logs,app.fs.path.home"

// runApp runs a default app with production path resolution and returns the
// resolved path options and the log output.
func runApp(t *testing.T) (paths map[string]string, logs string, ran bool) {
	t.Helper()
	restore := initializer.UseRealPaths()
	t.Cleanup(restore)

	buf := logging.NewBuffer()
	cnf := logging.DefaultConfig()
	cnf.Level = logging.LevelNotice
	log := logging.New(cnf, logging.NewTextAdapter(buf))
	a := app.New(&happy.Settings{})
	a.WithLogger(log)

	paths = map[string]string{}
	a.Do(func(sess *session.Context, args action.Args) error {
		ran = true
		for _, k := range strings.Split(pathOpts, ",") {
			paths[k] = sess.Get(k).String()
		}
		return nil
	})
	a.Run()
	return paths, buf.String(), ran
}

func clearEnv(t *testing.T, keys ...string) {
	t.Helper()
	for _, k := range keys {
		t.Setenv(k, "")
	}
}

var pathEnv = []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME",
	"XDG_RUNTIME_DIR", "RUNTIME_DIRECTORY", "STATE_DIRECTORY", "CACHE_DIRECTORY",
	"CONFIGURATION_DIRECTORY", "LOGS_DIRECTORY"}

func readOnlyDir(t *testing.T) string {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("permissions are not enforced for root")
	}
	dir := filepath.Join(t.TempDir(), "ro")
	if !testutils.NoError(t, os.Mkdir(dir, 0o500)) {
		t.FailNow()
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	return dir
}

// systemd service: ProtectSystem=strict, no login session, no home, read-only
// /tmp and only the managed directories writable.
func TestPathsSandboxedServiceUsesManagedDirs(t *testing.T) {
	clearEnv(t, pathEnv...)
	root := t.TempDir()
	run := filepath.Join(root, "run", "svc")
	state := filepath.Join(root, "state", "svc")
	cache := filepath.Join(root, "cache", "svc")
	for _, d := range []string{run, state, cache} {
		testutils.NoError(t, os.MkdirAll(d, 0o755))
	}
	t.Setenv("RUNTIME_DIRECTORY", run)
	t.Setenv("STATE_DIRECTORY", state)
	t.Setenv("CACHE_DIRECTORY", cache)
	t.Setenv("TMPDIR", readOnlyDir(t))

	paths, _, ran := runApp(t)
	if !testutils.Assert(t, ran, "app must start in the sandbox") {
		return
	}
	testutils.Equal(t, run, paths["app.fs.path.run"])
	testutils.Equal(t, cache, paths["app.fs.path.cache"])
	testutils.Equal(t, state, paths["app.fs.path.state"])
	testutils.Equal(t, filepath.Join(state, "data"), paths["app.fs.path.data"])
	testutils.Equal(t, filepath.Join(state, "config"), paths["app.fs.path.config"])
	testutils.Equal(t, filepath.Join(state, "pids"), paths["app.fs.path.pids"])
	// temp falls back to the runtime directory, /tmp is read-only
	testutils.Assert(t, strings.HasPrefix(paths["app.fs.path.tmp"], run), paths["app.fs.path.tmp"])
	// the profile was saved where the service can find it again
	_, err := os.Stat(filepath.Join(state, "config", "profiles"))
	testutils.NoError(t, err)
}

// Nothing writable at all, as for a status or hook command that only talks
// to a running process: must not fail on directories.
func TestPathsNothingWritable(t *testing.T) {
	clearEnv(t, pathEnv...)
	ro := readOnlyDir(t)
	t.Setenv("HOME", ro)
	t.Setenv("TMPDIR", ro)

	paths, _, ran := runApp(t)
	testutils.Assert(t, ran, "app must start without writable directories")
	for k, v := range paths {
		if k == "app.fs.path.home" {
			continue
		}
		testutils.Assert(t, filepath.IsAbs(v), "%s must be absolute, got %q", k, v)
	}
}

// No home at all (service account with HOME unset).
func TestPathsWithoutHome(t *testing.T) {
	clearEnv(t, pathEnv...)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	paths, _, ran := runApp(t)
	if !testutils.Assert(t, ran, "app must start without HOME") {
		return
	}
	for k, v := range paths {
		if k == "app.fs.path.home" {
			continue
		}
		testutils.Assert(t, filepath.IsAbs(v), "%s must be absolute, got %q", k, v)
	}
}

// Users must not block each other on a shared /tmp/<slug>.
func TestPathsPerUserTempFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix path layout")
	}
	clearEnv(t, pathEnv...)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	home := t.TempDir()
	t.Setenv("HOME", home)

	paths, _, ran := runApp(t)
	if !testutils.Assert(t, ran) {
		return
	}
	uid := os.Geteuid()
	if uid == 0 {
		t.Skip("root uses /run")
	}
	if runtime.GOOS == "darwin" {
		// The temp dir is already per user there, no uid suffix; the runtime
		// dir lives in the home directory.
		testutils.Assert(t, strings.HasPrefix(paths["app.fs.path.tmp"], tmp), paths["app.fs.path.tmp"])
		testutils.Equal(t, filepath.Join(home, "Library", "Application Support",
			filepath.Base(paths["app.fs.path.config"]), "Runtime"), paths["app.fs.path.run"])
		return
	}
	suffix := "-" + strconv.Itoa(uid)
	testutils.Assert(t, strings.Contains(paths["app.fs.path.tmp"], suffix), paths["app.fs.path.tmp"])
	if _, err := os.Stat("/run/user/" + strconv.Itoa(uid)); err != nil {
		testutils.Assert(t, strings.HasPrefix(paths["app.fs.path.run"], tmp), paths["app.fs.path.run"])
		testutils.Assert(t, strings.HasSuffix(paths["app.fs.path.run"], suffix), paths["app.fs.path.run"])
	}
}

// Existing installations keep finding their profiles in HOME/XDG config.
func TestPathsDesktopLayoutUnchanged(t *testing.T) {
	clearEnv(t, pathEnv...)
	home := t.TempDir()
	cfg := filepath.Join(home, ".config")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("TMPDIR", t.TempDir())

	paths, _, ran := runApp(t)
	if !testutils.Assert(t, ran) {
		return
	}
	slug := filepath.Base(paths["app.fs.path.config"])
	wantCfg := filepath.Join(cfg, slug)
	wantState := filepath.Join(home, ".local", "state", slug)
	wantData := filepath.Join(home, ".local", "share", slug)
	if runtime.GOOS == "darwin" {
		wantCfg = filepath.Join(home, "Library", "Application Support", slug)
		wantState = filepath.Join(wantCfg, "State")
		wantData = wantCfg
	}
	testutils.Equal(t, wantCfg, paths["app.fs.path.config"])
	testutils.Equal(t, wantState, paths["app.fs.path.state"])
	testutils.Equal(t, wantData, paths["app.fs.path.data"])
	_, err := os.Stat(filepath.Join(wantCfg, "profiles"))
	testutils.NoError(t, err)
}

// A planted symlink in the shared temp dir must not be followed.
func TestPathsRefusePlantedSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix path layout")
	}
	if os.Geteuid() == 0 {
		t.Skip("root uses /run")
	}
	clearEnv(t, pathEnv...)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	if runtime.GOOS == "darwin" {
		// Without HOME the runtime dir falls back to the temp dir.
		t.Setenv("HOME", "")
	} else {
		t.Setenv("HOME", t.TempDir())
		if _, err := os.Stat("/run/user/" + strconv.Itoa(os.Geteuid())); err == nil {
			t.Skip("login session runtime dir exists")
		}
	}

	// run once to learn the slug
	paths, _, _ := runApp(t)
	run := paths["app.fs.path.run"]
	if !testutils.NoError(t, os.RemoveAll(run)) {
		return
	}
	target := t.TempDir()
	if !testutils.NoError(t, os.Symlink(target, run)) {
		return
	}
	_, logs, ran := runApp(t)
	testutils.Assert(t, !ran, "must not run with a symlinked runtime dir")
	testutils.ContainsString(t, logs, "unsafe directory")
	entries, _ := os.ReadDir(target)
	testutils.Equal(t, 0, len(entries), "nothing may be written through the symlink")
}
