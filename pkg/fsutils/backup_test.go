// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package fsutils

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func archiveEntries(t *testing.T, archive string) map[string]bool {
	t.Helper()
	f, err := os.Open(archive)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	defer func() { _ = f.Close() }()
	gr, err := gzip.NewReader(f)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	tr := tar.NewReader(gr)
	entries := map[string]bool{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		entries[h.Name] = true
	}
	return entries
}

func TestBackupDirSkipDirectory(t *testing.T) {
	for _, removeSrc := range []bool{true} {
		root := t.TempDir()
		src := filepath.Join(root, "src")
		out := filepath.Join(root, "out.tar.gz")
		for _, d := range []string{"secret/deep", "other"} {
			if !testutils.NoError(t, os.MkdirAll(filepath.Join(src, d), 0o755)) {
				return
			}
		}
		for _, f := range []string{"a", "skipme.txt", "secret/k", "secret/deep/k2", "other/b"} {
			if !testutils.NoError(t, os.WriteFile(filepath.Join(src, f), []byte("x"), 0o644)) {
				return
			}
		}
		skip := func(p string) bool {
			b := filepath.Base(p)
			return b == "secret" || b == "skipme.txt"
		}
		err := BackupDir(context.Background(), src, out, removeSrc, skip)
		if !testutils.NoError(t, err) {
			return
		}
		entries := archiveEntries(t, out)
		for _, n := range []string{"a", "other", "other/b"} {
			testutils.Assert(t, entries[n], "archive must contain %s (removeSrc=%v)", n, removeSrc)
		}
		for _, n := range []string{"secret", "secret/k", "secret/deep", "secret/deep/k2", "skipme.txt"} {
			testutils.Assert(t, !entries[n], "archive must not contain %s (removeSrc=%v)", n, removeSrc)
		}
		for _, p := range []string{"secret/k", "secret/deep/k2", "skipme.txt"} {
			_, err := os.Stat(filepath.Join(src, p))
			testutils.NoError(t, err, "%s must still exist (removeSrc=%v)", p, removeSrc)
		}
		if removeSrc {
			for _, p := range []string{"a", "other"} {
				_, err := os.Stat(filepath.Join(src, p))
				testutils.Assert(t, os.IsNotExist(err), "%s must be removed", p)
			}
		}
	}
}

func TestBackupDirKeepsSourceAndWritesArchive(t *testing.T) {
	src := t.TempDir()
	out := filepath.Join(t.TempDir(), "out.tar.gz")
	if !testutils.NoError(t, os.WriteFile(filepath.Join(src, "a"), []byte("a"), 0o644)) {
		return
	}
	if !testutils.NoError(t, BackupDir(context.Background(), src, out, false, nil)) {
		return
	}
	_, err := os.Stat(out)
	testutils.NoError(t, err, "archive must exist")
	_, err = os.Stat(out + ".tmp")
	testutils.Assert(t, os.IsNotExist(err), "temp archive must not be left behind")
	_, err = os.Stat(filepath.Join(src, "a"))
	testutils.NoError(t, err, "source must be left intact")
	testutils.Assert(t, archiveEntries(t, out)["a"], "archive must contain a")
}
