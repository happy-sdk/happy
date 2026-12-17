// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package fsutils

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

type archived struct {
	header tar.Header
	body   string
}

func readArchive(t *testing.T, archive string) map[string]archived {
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
	res := map[string]archived{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		b, err := io.ReadAll(tr)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		res[h.Name] = archived{header: *h, body: string(b)}
	}
	return res
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if !testutils.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755)) {
		t.FailNow()
	}
	if !testutils.NoError(t, os.WriteFile(path, []byte(content), mode)) {
		t.FailNow()
	}
	if !testutils.NoError(t, os.Chmod(path, mode)) {
		t.FailNow()
	}
}

func assertGone(t *testing.T, path string) {
	t.Helper()
	_, err := os.Lstat(path)
	testutils.Assert(t, os.IsNotExist(err), "%s must not exist", path)
}

func TestBackupDirRoundTrip(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	out := filepath.Join(root, "out.tar.gz")
	writeFile(t, filepath.Join(src, "a.txt"), "alpha", 0o644)
	writeFile(t, filepath.Join(src, "run.sh"), "#!/bin/sh", 0o755)
	writeFile(t, filepath.Join(src, "d1/d2/deep.txt"), "deep", 0o600)
	if !testutils.NoError(t, os.Symlink("a.txt", filepath.Join(src, "link"))) {
		return
	}

	if !testutils.NoError(t, BackupDir(context.Background(), src, out, false, nil)) {
		return
	}
	assertGone(t, out+".tmp")
	got := readArchive(t, out)

	files := map[string]struct {
		body string
		mode int64
	}{
		"a.txt":          {"alpha", 0o644},
		"run.sh":         {"#!/bin/sh", 0o755},
		"d1/d2/deep.txt": {"deep", 0o600},
	}
	for name, want := range files {
		e, ok := got[name]
		if !testutils.Assert(t, ok, "archive must contain %s", name) {
			continue
		}
		testutils.Equal(t, byte(tar.TypeReg), e.header.Typeflag)
		testutils.Equal(t, want.body, e.body)
		testutils.Equal(t, want.mode, e.header.Mode&0o777)
	}
	for _, d := range []string{"d1", "d1/d2"} {
		e, ok := got[d]
		if !testutils.Assert(t, ok, "archive must contain dir %s", d) {
			continue
		}
		testutils.Equal(t, byte(tar.TypeDir), e.header.Typeflag)
	}
	l, ok := got["link"]
	if testutils.Assert(t, ok, "archive must contain link") {
		testutils.Equal(t, byte(tar.TypeSymlink), l.header.Typeflag)
		testutils.Equal(t, "a.txt", l.header.Linkname)
	}
	testutils.Len(t, got, 6)
}

func TestBackupDirErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("existing destination", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join(root, "src")
		out := filepath.Join(root, "out.tar.gz")
		writeFile(t, filepath.Join(src, "a"), "a", 0o644)
		writeFile(t, out, "precious", 0o644)
		err := BackupDir(ctx, src, out, false, nil)
		testutils.ErrorIs(t, err, Error)
		b, rerr := os.ReadFile(out)
		testutils.NoError(t, rerr)
		testutils.Equal(t, "precious", string(b))
		assertGone(t, out+".tmp")
	})

	t.Run("missing source", func(t *testing.T) {
		root := t.TempDir()
		out := filepath.Join(root, "out.tar.gz")
		err := BackupDir(ctx, filepath.Join(root, "nope"), out, false, nil)
		testutils.ErrorIs(t, err, Error)
		assertGone(t, out)
		assertGone(t, out+".tmp")
	})

	t.Run("source is a file", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join(root, "file")
		out := filepath.Join(root, "out.tar.gz")
		writeFile(t, src, "x", 0o644)
		err := BackupDir(ctx, src, out, false, nil)
		testutils.ErrorIs(t, err, Error)
		assertGone(t, out)
		assertGone(t, out+".tmp")
	})

	t.Run("archive inside source", func(t *testing.T) {
		src := t.TempDir()
		out := filepath.Join(src, "sub", "out.tar.gz")
		writeFile(t, filepath.Join(src, "a"), "a", 0o644)
		err := BackupDir(ctx, src, out, true, nil)
		testutils.ErrorIs(t, err, Error)
		assertGone(t, out)
		assertGone(t, out+".tmp")
		_, serr := os.Stat(filepath.Join(src, "a"))
		testutils.NoError(t, serr, "source must be untouched")
	})
}

func TestBackupDirCancelledContext(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	out := filepath.Join(root, "out.tar.gz")
	writeFile(t, filepath.Join(src, "a"), "a", 0o644)
	writeFile(t, filepath.Join(src, "b"), "b", 0o644)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := BackupDir(ctx, src, out, true, nil)
	testutils.ErrorIs(t, err, Error)
	assertGone(t, out)
	assertGone(t, out+".tmp")
	for _, f := range []string{"a", "b"} {
		_, serr := os.Stat(filepath.Join(src, f))
		testutils.NoError(t, serr, "source %s must be untouched", f)
	}
}

func TestBackupDirRemoveSrc(t *testing.T) {
	setup := func(t *testing.T) (src, out string) {
		root := t.TempDir()
		src = filepath.Join(root, "src")
		out = filepath.Join(root, "out.tar.gz")
		writeFile(t, filepath.Join(src, "a"), "a", 0o644)
		writeFile(t, filepath.Join(src, "d/e/f"), "f", 0o644)
		if !testutils.NoError(t, os.Symlink("a", filepath.Join(src, "d/link"))) {
			t.FailNow()
		}
		return src, out
	}

	t.Run("true removes source", func(t *testing.T) {
		src, out := setup(t)
		if !testutils.NoError(t, BackupDir(context.Background(), src, out, true, nil)) {
			return
		}
		assertGone(t, src)
		assertGone(t, out+".tmp")
		got := readArchive(t, out)
		testutils.Equal(t, "f", got["d/e/f"].body)
		testutils.Equal(t, "a", got["a"].body)
	})

	t.Run("false keeps source", func(t *testing.T) {
		src, out := setup(t)
		if !testutils.NoError(t, BackupDir(context.Background(), src, out, false, nil)) {
			return
		}
		for _, p := range []string{"a", "d/e/f", "d/link"} {
			_, err := os.Lstat(filepath.Join(src, p))
			testutils.NoError(t, err, "%s must remain", p)
		}
		assertGone(t, out+".tmp")
	})
}

func TestRemoveSourceFilesCancelled(t *testing.T) {
	src := t.TempDir()
	p := filepath.Join(src, "a")
	writeFile(t, p, "a", 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := removeSourceFiles(ctx, []string{p}, src, false, make(chan struct{}, 1))
	testutils.ErrorIs(t, err, Error)
	_, serr := os.Stat(p)
	testutils.NoError(t, serr)
}

func TestErrnoClassifiers(t *testing.T) {
	pe := func(e error) error { return &os.PathError{Op: "remove", Path: "x", Err: e} }
	testutils.Assert(t, isDirectoryNotEmpty(pe(errnoNotEmpty)))
	testutils.Assert(t, isDirectoryNotEmpty(pe(errnoExist)))
	testutils.Assert(t, !isDirectoryNotEmpty(pe(errnoBusy)))
	testutils.Assert(t, !isDirectoryNotEmpty(io.EOF))
	testutils.Assert(t, isTransientError(pe(errnoBusy)))
	testutils.Assert(t, isTransientError(pe(errnoAgain)))
	testutils.Assert(t, !isTransientError(pe(errnoNotEmpty)))
	testutils.Assert(t, !isTransientError(io.EOF))
}

func TestUserDirsHonourXDG(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("XDG variables are only honoured on linux")
	}
	data, state := t.TempDir(), t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_STATE_HOME", state)
	testutils.Equal(t, filepath.Join(data, "app"), UserDataDir("app"))
	testutils.Equal(t, filepath.Join(state, "app"), UserStateDir("app"))

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	testutils.Equal(t, filepath.Join(home, ".local", "share", "app"), UserDataDir("app"))
	testutils.Equal(t, filepath.Join(home, ".local", "state", "app"), UserStateDir("app"))
}

const (
	errnoNotEmpty = syscall.ENOTEMPTY
	errnoExist    = syscall.EEXIST
	errnoBusy     = syscall.EBUSY
	errnoAgain    = syscall.EAGAIN
)

func TestBackupDirInsideSourceMixedPaths(t *testing.T) {
	ctx := context.Background()

	setup := func(t *testing.T) string {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "src", "a"), "a", 0o644)
		t.Chdir(root)
		return root
	}

	t.Run("relative src absolute out", func(t *testing.T) {
		root := setup(t)
		out := filepath.Join(root, "src", "out.tgz")
		err := BackupDir(ctx, "src", out, false, nil)
		testutils.ErrorIs(t, err, Error)
		testutils.ContainsString(t, err.Error(), "cannot be inside source directory")
		assertGone(t, out)
		assertGone(t, out+".tmp")
	})

	t.Run("absolute src relative out", func(t *testing.T) {
		root := setup(t)
		err := BackupDir(ctx, filepath.Join(root, "src"), filepath.Join("src", "out.tgz"), true, nil)
		testutils.ErrorIs(t, err, Error)
		testutils.ContainsString(t, err.Error(), "cannot be inside source directory")
		assertGone(t, filepath.Join(root, "src", "out.tgz.tmp"))
		_, serr := os.Stat(filepath.Join(root, "src", "a"))
		testutils.NoError(t, serr, "source must be untouched")
	})

	t.Run("sibling name is allowed", func(t *testing.T) {
		root := setup(t)
		err := BackupDir(ctx, "src", filepath.Join(root, "src2.tgz"), false, nil)
		if !testutils.NoError(t, err) {
			return
		}
		_, serr := os.Stat(filepath.Join(root, "src2.tgz"))
		testutils.NoError(t, serr)
	})
}

// TestBackupDirSkipReceivesAbsolutePaths pins that skip sees absolute paths even
// when srcDir is relative, and that a skipped file is neither archived nor removed.
func TestBackupDirSkipReceivesAbsolutePaths(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "src", "a"), "a", 0o644)
	writeFile(t, filepath.Join(root, "src", "keep"), "k", 0o644)
	t.Chdir(root)
	wd, err := os.Getwd()
	if !testutils.NoError(t, err) {
		return
	}
	var seen []string
	skip := func(p string) bool {
		seen = append(seen, p)
		return filepath.Base(p) == "keep"
	}
	out := filepath.Join(root, "out.tgz")
	if !testutils.NoError(t, BackupDir(context.Background(), "src", out, true, skip)) {
		return
	}
	testutils.Assert(t, len(seen) > 0, "skip must be called")
	for _, p := range seen {
		testutils.Assert(t, filepath.IsAbs(p), "skip received non-absolute path %q", p)
		testutils.Assert(t, strings.HasPrefix(p, filepath.Join(wd, "src")), "unexpected path %q", p)
	}
	_, err = os.Stat(filepath.Join(root, "src", "keep"))
	testutils.NoError(t, err, "skipped file must remain")
	assertGone(t, filepath.Join(root, "src", "a"))
}

func TestBackupDirRemoveSrcKeepsSkippedSilently(t *testing.T) {
	src := t.TempDir()
	out := filepath.Join(t.TempDir(), "out.tar")
	writeFile(t, filepath.Join(src, "a", "keep"), "k", 0o644)
	writeFile(t, filepath.Join(src, "a", "gone"), "g", 0o644)
	skip := func(p string) bool { return filepath.Base(p) == "keep" }
	start := time.Now()
	if !testutils.NoError(t, BackupDir(context.Background(), src, out, true, skip)) {
		return
	}
	testutils.Assert(t, time.Since(start) < 50*time.Millisecond, "must not retry")
	_, err := os.Lstat(filepath.Join(src, "a", "keep"))
	testutils.NoError(t, err, "skipped file must remain")
	assertGone(t, filepath.Join(src, "a", "gone"))
}

func TestBackupDirRemoveSrcDeepTree(t *testing.T) {
	src := t.TempDir()
	out := filepath.Join(t.TempDir(), "out.tar")
	for i := range 30 {
		for j := range 30 {
			writeFile(t, filepath.Join(src, fmt.Sprint(i), "s", fmt.Sprint(j), "f"), "x", 0o644)
		}
	}
	if !testutils.NoError(t, BackupDir(context.Background(), src, out, true, nil)) {
		return
	}
	assertGone(t, src)
}

func archiveNames(t *testing.T, archive string) []string {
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
	var names []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return names
		}
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		names = append(names, h.Name)
	}
}

func TestBackupDirEntriesSortedParentsFirst(t *testing.T) {
	src := t.TempDir()
	for _, p := range []string{"sub/a", "sub/b/c", "sub-x", "z", "m/n"} {
		writeFile(t, filepath.Join(src, filepath.FromSlash(p)), p, 0o644)
	}
	out := filepath.Join(t.TempDir(), "out.tar.gz")
	if !testutils.NoError(t, BackupDir(context.Background(), src, out, false, nil)) {
		return
	}
	want := []string{"m", "m/n", "sub", "sub-x", "sub/a", "sub/b", "sub/b/c", "z"}
	testutils.EqualAny(t, want, archiveNames(t, out))
}

func TestBackupDirSkipsSockets(t *testing.T) {
	for _, removeSrc := range []bool{false, true} {
		src, err := os.MkdirTemp("", "bs") // short path: unix socket paths are length limited
		if !testutils.NoError(t, err) {
			return
		}
		t.Cleanup(func() { _ = os.RemoveAll(src) })
		writeFile(t, filepath.Join(src, "a"), "a", 0o644)
		sock := filepath.Join(src, "sock")
		l, err := net.Listen("unix", sock)
		if !testutils.NoError(t, err) {
			return
		}
		t.Cleanup(func() { _ = l.Close() })

		out := filepath.Join(t.TempDir(), "out.tar.gz")
		if !testutils.NoError(t, BackupDir(context.Background(), src, out, removeSrc, nil)) {
			return
		}
		testutils.EqualAny(t, []string{"a"}, archiveNames(t, out))
		info, err := os.Lstat(sock)
		if !testutils.NoError(t, err, "socket must stay on disk") {
			return
		}
		testutils.Assert(t, info.Mode()&os.ModeSocket != 0)
		if removeSrc {
			assertGone(t, filepath.Join(src, "a"))
		}
	}
}

func TestBackupDirSymlinkedSource(t *testing.T) {
	for _, removeSrc := range []bool{false, true} {
		root := t.TempDir()
		real := filepath.Join(root, "real")
		link := filepath.Join(root, "link")
		out := filepath.Join(root, "out.tar.gz")
		writeFile(t, filepath.Join(real, "a"), "alpha", 0o644)
		if !testutils.NoError(t, os.Symlink(real, link)) {
			return
		}
		if !testutils.NoError(t, BackupDir(context.Background(), link, out, removeSrc, nil)) {
			return
		}
		got := readArchive(t, out)
		e, ok := got["a"]
		if testutils.Assert(t, ok, "archive must contain a (removeSrc=%v)", removeSrc) {
			testutils.Equal(t, "alpha", e.body)
		}
		testutils.Len(t, got, 1)

		// The symlink must survive and still point at the directory.
		fi, err := os.Lstat(link)
		if testutils.NoError(t, err) {
			testutils.Assert(t, fi.Mode()&os.ModeSymlink != 0, "link must remain a symlink")
		}
		if removeSrc {
			assertGone(t, filepath.Join(real, "a"))
			testutils.Assert(t, IsDir(link), "link must still resolve to a directory")
		}
	}
}
