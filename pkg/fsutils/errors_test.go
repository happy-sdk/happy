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

func TestBackupDirRejectsBadInput(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	src := filepath.Join(root, "src")
	testutils.NoError(t, os.Mkdir(src, 0o755))
	testutils.NoError(t, os.WriteFile(filepath.Join(src, "a.txt"), []byte("a"), 0o644))
	file := filepath.Join(root, "file.txt")
	testutils.NoError(t, os.WriteFile(file, []byte("f"), 0o644))
	existing := filepath.Join(root, "existing.tar.gz")
	testutils.NoError(t, os.WriteFile(existing, []byte("old"), 0o644))

	tests := []struct {
		name string
		src  string
		out  string
	}{
		{"destination exists", src, existing},
		{"source missing", filepath.Join(root, "nope"), filepath.Join(root, "o1.tar.gz")},
		{"source is a file", file, filepath.Join(root, "o2.tar.gz")},
		{"archive inside source", src, filepath.Join(src, "o3.tar.gz")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := BackupDir(ctx, tt.src, tt.out, true, nil)
			testutils.ErrorIs(t, err, Error)
		})
	}

	// Nothing was removed or overwritten by the failed calls.
	_, err := os.Stat(filepath.Join(src, "a.txt"))
	testutils.NoError(t, err)
	data, err := os.ReadFile(existing)
	testutils.NoError(t, err)
	testutils.Equal(t, "old", string(data))
	for _, n := range []string{"o1.tar.gz", "o2.tar.gz", "o3.tar.gz"} {
		_, err := os.Stat(filepath.Join(root, n))
		testutils.ErrorIs(t, err, os.ErrNotExist)
	}
}

func TestMissingPathErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")

	_, err := DirSize(missing)
	testutils.ErrorIs(t, err, os.ErrNotExist)

	_, _, err = CountFilesAndDirs(missing)
	testutils.ErrorIs(t, err, Error)

	_, err = Stat(missing)
	testutils.Error(t, err)

	ok, err := IsStdoutStderrFile(missing)
	testutils.ErrorIs(t, err, Error)
	testutils.Assert(t, !ok, "missing path is not stdout")
}

func TestIsStdoutStderrFileOrdinaryFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	testutils.NoError(t, os.WriteFile(file, nil, 0o644))
	ok, err := IsStdoutStderrFile(file)
	if testutils.NoError(t, err) {
		testutils.Assert(t, !ok, "a fresh file is neither stdout nor stderr")
	}
}

func TestFileStatClosedFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix specific")
	}
	f, err := os.Open(t.TempDir())
	if !testutils.NoError(t, err) {
		return
	}
	info, err := FileStat(f)
	if testutils.NoError(t, err) {
		testutils.Equal(t, filepath.Base(f.Name()), info.Name)
	}
	_ = f.Close()
	_, err = FileStat(f)
	testutils.Error(t, err)
}

func TestEnsurePrivateDirFailures(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix specific")
	}
	root := t.TempDir()
	file := filepath.Join(root, "file")
	testutils.NoError(t, os.WriteFile(file, nil, 0o600))

	// A file is not a directory.
	testutils.ErrorIs(t, EnsurePrivateDir(file), ErrUnsafeDir)

	// A parent that is a file makes creation fail.
	testutils.Error(t, EnsurePrivateDir(filepath.Join(file, "child")))

	// A symlink is never followed.
	target := filepath.Join(root, "target")
	testutils.NoError(t, os.Mkdir(target, 0o700))
	link := filepath.Join(root, "link")
	testutils.NoError(t, os.Symlink(target, link))
	testutils.ErrorIs(t, EnsurePrivateDir(link), ErrUnsafeDir)
}
