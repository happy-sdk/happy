// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package fsutils

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func readArchiveTree(t *testing.T, path string) (names []string, links map[string]string, ok bool) {
	t.Helper()
	f, err := os.Open(path)
	if !testutils.NoError(t, err) {
		return nil, nil, false
	}
	defer func() { _ = f.Close() }()
	gr, err := gzip.NewReader(f)
	if !testutils.NoError(t, err) {
		return nil, nil, false
	}
	links = map[string]string{}
	tr := tar.NewReader(gr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return names, links, true
		}
		if !testutils.NoError(t, err) {
			return nil, nil, false
		}
		names = append(names, h.Name)
		if h.Typeflag == tar.TypeSymlink {
			links[h.Name] = h.Linkname
		}
	}
}

func TestBackupDirTreeWithSymlinkAndSkip(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on windows")
	}
	root := t.TempDir()
	src := filepath.Join(root, "src")
	testutils.NoError(t, os.MkdirAll(filepath.Join(src, "sub", "deep"), 0o755))
	testutils.NoError(t, os.MkdirAll(filepath.Join(src, "keep"), 0o755))
	testutils.NoError(t, os.WriteFile(filepath.Join(src, "a.txt"), []byte("a"), 0o644))
	testutils.NoError(t, os.WriteFile(filepath.Join(src, "sub", "deep", "b.txt"), []byte("b"), 0o644))
	testutils.NoError(t, os.WriteFile(filepath.Join(src, "keep", "c.txt"), []byte("c"), 0o644))
	testutils.NoError(t, os.Symlink("a.txt", filepath.Join(src, "link")))

	out := filepath.Join(root, "out.tar.gz")
	skip := func(p string) bool { return p == filepath.Join(src, "keep") }
	testutils.NoError(t, BackupDir(context.Background(), src, out, true, skip))

	names, links, ok := readArchiveTree(t, out)
	if !ok {
		return
	}
	testutils.EqualAny(t, []string{"a.txt", "link", "sub", "sub/deep", "sub/deep/b.txt"}, names)
	testutils.Equal(t, "a.txt", links["link"])

	// Archived entries are gone, skipped ones and their parent stay.
	for _, gone := range []string{"a.txt", "link", "sub"} {
		_, err := os.Lstat(filepath.Join(src, gone))
		testutils.ErrorIs(t, err, os.ErrNotExist)
	}
	_, err := os.Stat(filepath.Join(src, "keep", "c.txt"))
	testutils.NoError(t, err)

	// No temporary archive is left behind.
	_, err = os.Stat(out + ".tmp")
	testutils.ErrorIs(t, err, os.ErrNotExist)
}

func TestBackupDirUnreadableFileFails(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs an unprivileged unix user")
	}
	root := t.TempDir()
	src := filepath.Join(root, "src")
	testutils.NoError(t, os.Mkdir(src, 0o755))
	secret := filepath.Join(src, "secret")
	testutils.NoError(t, os.WriteFile(secret, []byte("s"), 0o000))

	out := filepath.Join(root, "out.tar.gz")
	err := BackupDir(context.Background(), src, out, true, nil)
	testutils.ErrorIs(t, err, Error)

	// Failure must not publish an archive nor remove the source.
	_, err = os.Stat(out)
	testutils.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(secret)
	testutils.NoError(t, err)
}
