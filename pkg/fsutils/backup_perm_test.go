// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package fsutils

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func skipUnlessUnprivileged(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs an unprivileged unix user")
	}
}

func TestBackupDirUnreadableSubdirFails(t *testing.T) {
	skipUnlessUnprivileged(t)
	root := t.TempDir()
	src := filepath.Join(root, "src")
	locked := filepath.Join(src, "locked")
	testutils.NoError(t, os.MkdirAll(locked, 0o755))
	testutils.NoError(t, os.WriteFile(filepath.Join(locked, "f"), []byte("f"), 0o644))
	testutils.NoError(t, os.Chmod(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	out := filepath.Join(root, "out.tar.gz")
	err := BackupDir(context.Background(), src, out, true, nil)
	testutils.ErrorIs(t, err, Error)

	_, err = os.Stat(out)
	testutils.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(out + ".tmp")
	testutils.ErrorIs(t, err, os.ErrNotExist)
}

func TestBackupDirRemoveFailureReported(t *testing.T) {
	skipUnlessUnprivileged(t)
	root := t.TempDir()
	src := filepath.Join(root, "src")
	ro := filepath.Join(src, "ro")
	testutils.NoError(t, os.MkdirAll(ro, 0o755))
	testutils.NoError(t, os.WriteFile(filepath.Join(ro, "f"), []byte("f"), 0o644))
	// Files can be read but not unlinked from a read-only directory.
	testutils.NoError(t, os.Chmod(ro, 0o555))
	t.Cleanup(func() { _ = os.Chmod(ro, 0o755) })

	out := filepath.Join(root, "out.tar.gz")
	err := BackupDir(context.Background(), src, out, true, nil)
	testutils.ErrorIs(t, err, Error)

	// The file that could not be removed is still there.
	_, err = os.Stat(filepath.Join(ro, "f"))
	testutils.NoError(t, err)
}

func TestDirBtimeSpanErrors(t *testing.T) {
	skipUnlessUnprivileged(t)
	_, _, _, err := DirBtimeSpan(filepath.Join(t.TempDir(), "missing"), true)
	testutils.ErrorIs(t, err, os.ErrNotExist)

	dir := t.TempDir()
	locked := filepath.Join(dir, "locked")
	testutils.NoError(t, os.Mkdir(locked, 0o755))
	testutils.NoError(t, os.WriteFile(filepath.Join(locked, "f"), nil, 0o644))
	testutils.NoError(t, os.Chmod(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	_, _, _, err = DirBtimeSpan(dir, true)
	testutils.ErrorIs(t, err, os.ErrPermission)
}

func TestDirSizeAndCountPermissionErrors(t *testing.T) {
	skipUnlessUnprivileged(t)
	dir := t.TempDir()
	locked := filepath.Join(dir, "locked")
	testutils.NoError(t, os.Mkdir(locked, 0o755))
	testutils.NoError(t, os.Chmod(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	_, err := DirSize(dir)
	testutils.ErrorIs(t, err, os.ErrPermission)
	_, _, err = CountFilesAndDirs(dir)
	testutils.ErrorIs(t, err, os.ErrPermission)
}

func TestArchiveEntryVanishedAndInaccessible(t *testing.T) {
	skipUnlessUnprivileged(t)
	src := t.TempDir()

	// An entry deleted meanwhile is skipped, not an error.
	ok, err := archiveEntry(nil, src, filepath.Join(src, "gone"))
	testutils.NoError(t, err)
	testutils.Assert(t, !ok, "vanished entry must not be reported as archived")

	// An entry that can not be inspected is an error.
	locked := filepath.Join(src, "locked")
	testutils.NoError(t, os.Mkdir(locked, 0o755))
	testutils.NoError(t, os.WriteFile(filepath.Join(locked, "f"), nil, 0o644))
	testutils.NoError(t, os.Chmod(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	ok, err = archiveEntry(nil, src, filepath.Join(locked, "f"))
	testutils.ErrorIs(t, err, Error)
	testutils.Assert(t, !ok, "inaccessible entry must not be reported as archived")
}

func TestRemoveSourceFilesInaccessible(t *testing.T) {
	skipUnlessUnprivileged(t)
	src := t.TempDir()
	locked := filepath.Join(src, "locked")
	testutils.NoError(t, os.Mkdir(locked, 0o755))
	testutils.NoError(t, os.WriteFile(filepath.Join(locked, "f"), nil, 0o644))
	testutils.NoError(t, os.Chmod(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	err := removeSourceFiles(context.Background(), []string{filepath.Join(locked, "f")}, src, false, make(chan struct{}, 1))
	testutils.ErrorIs(t, err, Error)

	// Already removed entries are not an error.
	err = removeSourceFiles(context.Background(), []string{filepath.Join(src, "gone")}, filepath.Join(src, "gone-dir"), false, make(chan struct{}, 1))
	testutils.NoError(t, err)
}
