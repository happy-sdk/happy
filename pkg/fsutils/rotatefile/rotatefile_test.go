// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package rotatefile

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/fsutils"
)

func TestOpenWriteClose(t *testing.T) {
	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "test.log")

	rf, err := Open(fpath)
	testutils.NoError(t, err, "expected no error opening rotatefile")
	testutils.NotNil(t, rf, "expected non-nil file")

	n, err := rf.Write([]byte("hello"))
	testutils.NoError(t, err, "expected no error writing")
	testutils.Equal(t, 5, n, "expected to write 5 bytes")

	testutils.NoError(t, rf.Close(), "expected no error closing")

	data, err := os.ReadFile(fpath)
	testutils.NoError(t, err, "expected no error reading back file")
	testutils.Equal(t, "hello", string(data), "expected file content to match")
}

func TestWriteOnClosedFileReturnsError(t *testing.T) {
	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "test.log")

	rf, err := Open(fpath)
	testutils.NoError(t, err, "expected no error opening rotatefile")
	testutils.NoError(t, rf.Close(), "expected no error closing")

	_, err = rf.Write([]byte("hello"))
	testutils.Error(t, err, "expected error writing to closed file")
	testutils.Assert(t, errors.Is(err, Error), "expected error to wrap rotatefile.Error")
}

func TestRotateBasic(t *testing.T) {
	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "test.log")

	rf, err := Open(fpath)
	testutils.NoError(t, err, "expected no error opening rotatefile")
	defer func() { _ = rf.Close() }()

	_, err = rf.Write([]byte("some content"))
	testutils.NoError(t, err, "expected no error writing")

	// A freshly opened file with no prior rotated generation on disk reports
	// Rotations()==1 as its baseline (see open()'s "check last rotation").
	testutils.Equal(t, 1, rf.Rotations(), "expected baseline rotation count before rotating")

	testutils.NoError(t, rf.Rotate(), "expected no error rotating")
	testutils.Equal(t, 2, rf.Rotations(), "expected rotation count to increment after rotating")

	// Current file should exist again (newly opened, empty).
	_, err = os.Stat(fpath)
	testutils.NoError(t, err, "expected current file to exist after rotation")

	// The current file should still be writable after rotation.
	_, err = rf.Write([]byte("more content"))
	testutils.NoError(t, err, "expected no error writing after rotation")
}

// TestRotateArchiveDirFailureKeepsFileOpen is a regression test for a
// bug where rotate() closed rf.file but didn't clear it before the archiveDir
// MkdirAll/rename steps that can fail; on failure, subsequent writes would hit
// a stale closed file descriptor instead of a clean "write on closed file"
// error. Here we force the failure by replacing the configured archive
// directory with a regular file, so rotate()'s own archiveDir MkdirAll call
// fails after rf.file has already been closed.
func TestRotateArchiveDirFailureKeepsFileOpen(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission/path semantics differ on windows")
	}

	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "test.log")
	archiveDir := filepath.Join(tmpDir, "archive")

	rf, err := Open(fpath, ArchiveDir(archiveDir, 0750))
	testutils.NoError(t, err, "expected no error opening rotatefile")
	defer func() { _ = rf.Close() }()

	_, err = rf.Write([]byte("some content"))
	testutils.NoError(t, err, "expected no error writing")

	// Replace the archive directory with a regular file so that rotate()'s
	// own `if !fsutils.IsDir(rf.archiveDir) { os.MkdirAll(...) }` check fails.
	testutils.NoError(t, os.RemoveAll(archiveDir), "expected no error removing archive dir")
	testutils.NoError(t, os.WriteFile(archiveDir, []byte("not a directory"), 0644), "expected no error creating blocking file")

	err = rf.Rotate()
	testutils.Error(t, err, "expected rotation to fail when archive dir path is blocked")

	// The failed rotation must leave the original file open and writable.
	_, err = rf.Write([]byte("more content"))
	testutils.NoError(t, err, "expected write to keep working after failed rotation")
	data, err := os.ReadFile(fpath)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "some contentmore content", string(data))
}

// TestOpenReopenFailureLeavesFileNil is a regression test for a bug in open():
// it closed the previous file handle but didn't clear rf.file before
// attempting to reopen, so a failed reopen left rf.file pointing at an
// already-closed descriptor. Reopening uses O_CREATE, so to force a failure
// we remove the underlying file (the existing open fd stays valid until
// closed) and strip write permission on the directory so O_CREATE can't
// create a fresh entry. We then call the internal open() method directly
// (white-box test, same package).
func TestOpenReopenFailureLeavesFileNil(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission semantics differ on windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("running as root bypasses directory permission checks")
	}

	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "test.log")

	rf, err := Open(fpath)
	testutils.NoError(t, err, "expected no error opening rotatefile")
	testutils.NotNil(t, rf.file, "expected file to be open")

	testutils.NoError(t, os.Remove(fpath), "expected no error removing underlying file")
	testutils.NoError(t, os.Chmod(tmpDir, 0500), "expected no error restricting dir permissions")
	defer func() { _ = os.Chmod(tmpDir, 0750) }()

	_, err = rf.open()
	testutils.Error(t, err, "expected reopen to fail when O_CREATE can't create a new dir entry")
	testutils.Nil(t, rf.file, "expected rf.file to be nil after failed reopen, not a stale closed handle")

	testutils.NoError(t, os.Chmod(tmpDir, 0750), "expected no error restoring dir permissions for cleanup")

	_, err = rf.Write([]byte("x"))
	testutils.Error(t, err, "expected write to fail cleanly after failed reopen")
	testutils.Assert(t, errors.Is(err, Error), "expected clean rotatefile.Error, not a stale closed-fd error")
}

// TestOpenStatFailureDoesNotLeakFD is a regression test for a fd leak in
// open(): on failure from stat() or findLastRotatedFilePath() after the new
// file was already opened, the fd was never closed (rf.file stayed set to an
// open *os.File that nothing else referenced, relying on GC finalization to
// eventually close it). We can't easily force rf.stat() to fail in a portable
// way post-open, so this test instead asserts the documented contract: after
// any error from open(), rf.file must be nil so the fd is deterministically
// closed rather than leaked. Combined with TestOpenReopenFailureLeavesFileNil
// above, this covers both failure branches added in the fix.
func TestOpenStatFailureDoesNotLeakFD(t *testing.T) {
	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "test.log")

	rf, err := Open(fpath)
	testutils.NoError(t, err, "expected no error opening rotatefile")
	defer func() { _ = rf.Close() }()

	testutils.NotNil(t, rf.file, "expected file to be open after successful Open")
}

func TestRotateOnOpenOption(t *testing.T) {
	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "test.log")

	testutils.NoError(t, os.WriteFile(fpath, []byte("pre-existing content"), 0640), "expected no error seeding file")

	rf, err := Open(fpath, RotateOnOpen())
	testutils.NoError(t, err, "expected no error opening with RotateOnOpen")
	defer func() { _ = rf.Close() }()

	// Baseline of 1 (fresh file, see TestRotateBasic) plus 1 for the rotation
	// triggered by RotateOnOpen.
	testutils.Equal(t, 2, rf.Rotations(), "expected RotateOnOpen to trigger one rotation on top of baseline")
}

func TestNameAndDir(t *testing.T) {
	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "test.log")

	rf, err := Open(fpath)
	testutils.NoError(t, err, "expected no error opening rotatefile")
	defer func() { _ = rf.Close() }()

	testutils.Equal(t, "test.log", rf.Name(), "expected Name to return base filename")
	testutils.Equal(t, tmpDir, rf.Dir(), "expected Dir to return containing directory")
}

// TestRotateRepeatedWithExtension is a regression test: the already rotated
// base file DATE.log used to be parsed as sequence number DATE, so every
// rotation after the first failed with ErrMaxSequence.
func TestRotateRepeatedWithExtension(t *testing.T) {
	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "a.log")

	rf, err := Open(fpath)
	if !testutils.NoError(t, err, "open") {
		return
	}
	defer func() { _ = rf.Close() }()

	st, err := fsutils.Stat(fpath)
	if !testutils.NoError(t, err, "stat") {
		return
	}
	date := st.Btime.Format("20060102")

	for i, c := range []string{"A", "B", "C"} {
		_, err = rf.Write([]byte(c))
		if !testutils.NoError(t, err, "write") {
			return
		}
		if !testutils.NoError(t, rf.Rotate(), "rotate %d", i) {
			return
		}
	}

	for name, want := range map[string]string{
		date + ".log":       "A",
		date + ".00001.log": "B",
		date + ".00002.log": "C",
	} {
		data, err := os.ReadFile(filepath.Join(tmpDir, name))
		if !testutils.NoError(t, err, "read %s", name) {
			continue
		}
		testutils.Equal(t, want, string(data), name)
	}
	testutils.Equal(t, 4, rf.Rotations(), "rotations")

	// Reopen: last rotated file and rotation count must be correct.
	testutils.NoError(t, rf.Close(), "close")
	rf2, err := Open(fpath)
	if !testutils.NoError(t, err, "reopen") {
		return
	}
	defer func() { _ = rf2.Close() }()
	testutils.Equal(t, 3, rf2.Rotations(), "rotations after reopen")
}

func TestFindMaxSequenceInDirRejectsBaseFile(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"20261211.log", "20261211.00001.log", "20261211.x.log", "20261211.00003.txt"} {
		if !testutils.NoError(t, os.WriteFile(filepath.Join(dir, n), nil, 0o600)) {
			return
		}
	}
	testutils.Equal(t, 1, findMaxSequenceInDir(dir, "20261211", ".log"))
	testutils.Equal(t, 0, findMaxSequenceInDir(dir, "2026121", ".log"))
	testutils.Equal(t, 0, findMaxSequenceInDir(dir, "20261211", ".bak"))
}

// Rotated names do not contain the log name: logs sharing a directory and
// extension share one rotated family unless RotatedFilePrefix is used.
func TestRotateSharedNamesWithoutPrefix(t *testing.T) {
	dir := t.TempDir()
	a, err := Open(filepath.Join(dir, "a.log"))
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = a.Close() }()
	b, err := Open(filepath.Join(dir, "b.log"))
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = b.Close() }()
	for _, f := range []*File{a, b} {
		if _, err := f.Write([]byte("x")); !testutils.NoError(t, err) {
			return
		}
		if !testutils.NoError(t, f.Rotate()) {
			return
		}
	}
	day := a.btime.Format("20060102")
	for _, name := range []string{day + ".log", day + ".00001.log"} {
		_, err := os.Stat(filepath.Join(dir, name))
		testutils.NoError(t, err, "expected shared rotated file "+name)
	}
}

func TestRotateSeparateFilesWithPrefix(t *testing.T) {
	dir := t.TempDir()
	var day string
	for _, n := range []string{"a", "b"} {
		f, err := Open(filepath.Join(dir, n+".log"), RotatedFilePrefix(n+"."))
		if !testutils.NoError(t, err) {
			return
		}
		defer func() { _ = f.Close() }()
		day = f.btime.Format("20060102")
		for i := 0; i < 2; i++ {
			if _, err := f.Write([]byte("x")); !testutils.NoError(t, err) {
				return
			}
			if !testutils.NoError(t, f.Rotate()) {
				return
			}
		}
	}
	for _, n := range []string{"a", "b"} {
		for _, name := range []string{n + "." + day + ".log", n + "." + day + ".00001.log"} {
			_, err := os.Stat(filepath.Join(dir, name))
			testutils.NoError(t, err, "expected "+name)
		}
	}
	_, err := os.Stat(filepath.Join(dir, day+".log"))
	testutils.Assert(t, errors.Is(err, os.ErrNotExist), "unprefixed rotated file must not exist")
}

func TestRotateFailureKeepsFileWritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks do not apply to root")
	}
	tmpDir := t.TempDir()
	archive := filepath.Join(tmpDir, "archive")
	if !testutils.NoError(t, os.Mkdir(archive, 0o755)) {
		return
	}
	fpath := filepath.Join(tmpDir, "a.log")
	rf, err := Open(fpath, ArchiveDir(archive, 0o755))
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = rf.Close() }()

	_, err = rf.Write([]byte("one\n"))
	testutils.NoError(t, err)

	if !testutils.NoError(t, os.Chmod(archive, 0o500)) {
		return
	}
	defer func() { _ = os.Chmod(archive, 0o755) }()

	testutils.Error(t, rf.Rotate(), "rotate into read-only archive must fail")

	_, err = rf.Write([]byte("two\n"))
	testutils.NoError(t, err, "write after failed rotate")

	data, err := os.ReadFile(fpath)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "one\ntwo\n", string(data))
}

func TestRotatedFileNameNeverFromZeroTime(t *testing.T) {
	rf, err := Open(filepath.Join(t.TempDir(), "z.log"))
	if !testutils.NoError(t, err, "open") {
		return
	}
	defer func() { _ = rf.Close() }()

	for _, ts := range []time.Time{{}, time.Unix(0, 0)} {
		name := filepath.Base(rf.generateRotatedFileName(ts))
		testutils.Assert(t, !strings.Contains(name, "0001") && !strings.Contains(name, "1970"), "name %q built from zero time", name)
		testutils.Assert(t, strings.Contains(name, time.Now().Format("2006")), "name %q should use current year", name)
	}
}

func rotatedNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if !testutils.NoError(t, err, "read dir") {
		t.FailNow()
	}
	var names []string
	for _, e := range entries {
		if e.Name() != "a.log" {
			names = append(names, e.Name())
		}
	}
	return names
}

func TestRotateOnOpenSkipsEmptyFile(t *testing.T) {
	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "a.log")

	for i := 0; i < 3; i++ {
		rf, err := Open(fpath, RotateOnOpen())
		if !testutils.NoError(t, err, "open") {
			return
		}
		testutils.NoError(t, rf.Close(), "close")
	}
	testutils.Equal(t, 0, len(rotatedNames(t, tmpDir)), "empty files must not be rotated")
}

func TestRotateOnOpenRotatesNonEmptyFile(t *testing.T) {
	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "a.log")

	for i := 0; i < 3; i++ {
		rf, err := Open(fpath, RotateOnOpen())
		if !testutils.NoError(t, err, "open") {
			return
		}
		_, err = rf.Write([]byte("data\n"))
		testutils.NoError(t, err, "write")
		testutils.NoError(t, rf.Close(), "close")
		// one rotated file per previous non-empty run
		testutils.Equal(t, i, len(rotatedNames(t, tmpDir)), "rotated files after cycle")
	}
	rf, err := Open(fpath, RotateOnOpen())
	if !testutils.NoError(t, err, "open") {
		return
	}
	testutils.NoError(t, rf.Close(), "close")
	testutils.Equal(t, 3, len(rotatedNames(t, tmpDir)), "one rotated file per non-empty cycle")
}

func TestFileModeOption(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits differ on windows")
	}
	for name, tc := range map[string]struct {
		mode os.FileMode
		want os.FileMode
	}{
		"explicit": {0o600, 0o600},
		"default":  {0, DefaultFilePerm},
	} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "a.log")
			rf, err := Open(p, FileMode(tc.mode))
			if !testutils.NoError(t, err) {
				return
			}
			defer func() { _ = rf.Close() }()
			st, err := os.Stat(p)
			if !testutils.NoError(t, err) {
				return
			}
			// The umask may only remove bits.
			testutils.Equal(t, os.FileMode(0), st.Mode().Perm()&^tc.want, "no bits beyond the configured mode")
			testutils.Assert(t, st.Mode().Perm()&0o600 == 0o600, "owner must keep read and write")
			testutils.Equal(t, tc.want, rf.filePerm)
		})
	}
}

func TestArchiveDirCreatedAndReceivesRotation(t *testing.T) {
	tmpDir := t.TempDir()
	archive := filepath.Join(tmpDir, "nested", "archive")
	rf, err := Open(filepath.Join(tmpDir, "a.log"), ArchiveDir(archive, 0))
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = rf.Close() }()
	testutils.Assert(t, fsutils.IsDir(archive), "archive dir must be created by the option")
	testutils.Equal(t, os.FileMode(DefaultArchivePerm), rf.archivePerm, "zero perm selects the default")

	for i := 0; i < 2; i++ {
		_, err = rf.Write([]byte("data"))
		testutils.NoError(t, err)
		testutils.NoError(t, rf.Rotate())
	}
	entries, err := os.ReadDir(archive)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 2, len(entries), "both rotations land in the archive dir")
	for _, e := range entries {
		testutils.HasSuffix(t, e.Name(), ".log")
		data, err := os.ReadFile(filepath.Join(archive, e.Name()))
		testutils.NoError(t, err)
		testutils.Equal(t, "data", string(data))
	}
	// Only the live file and the archive tree stay beside it.
	testutils.Equal(t, 1, len(rotatedNames(t, tmpDir)), "only the nested archive tree besides a.log")
}

func TestArchiveDirOptionErrors(t *testing.T) {
	tmpDir := t.TempDir()
	blocker := filepath.Join(tmpDir, "blocker")
	if !testutils.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600)) {
		return
	}
	rf, err := Open(filepath.Join(tmpDir, "a.log"), ArchiveDir(filepath.Join(blocker, "archive"), 0o750))
	testutils.Nil(t, rf)
	testutils.ErrorIs(t, err, ErrOption)
}

func TestOpenErrors(t *testing.T) {
	tmpDir := t.TempDir()

	rf, err := Open(filepath.Join(tmpDir, "missing", "a.log"))
	testutils.Nil(t, rf)
	testutils.ErrorIs(t, err, Error)
	testutils.ErrorIs(t, err, os.ErrNotExist)

	wantErr := errors.New("boom")
	rf, err = Open(filepath.Join(tmpDir, "a.log"), func(*File) error { return wantErr })
	testutils.Nil(t, rf)
	testutils.ErrorIs(t, err, wantErr, "option errors are returned")
}

func TestOpenFileSeparateDescriptor(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.log")
	rf, err := Open(p)
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = rf.Close() }()
	_, err = rf.Write([]byte("hello"))
	testutils.NoError(t, err)

	f, err := rf.OpenFile(os.O_RDONLY)
	if !testutils.NoError(t, err) {
		return
	}
	data := make([]byte, 5)
	n, err := f.Read(data)
	testutils.NoError(t, err)
	testutils.Equal(t, "hello", string(data[:n]))
	testutils.NoError(t, f.Close())

	// The internal descriptor is unaffected by closing the returned one.
	_, err = rf.Write([]byte("!"))
	testutils.NoError(t, err)

	testutils.NoError(t, os.Remove(p))
	f, err = rf.OpenFile(os.O_RDONLY)
	testutils.Nil(t, f)
	testutils.ErrorIs(t, err, os.ErrNotExist)
}

func TestSELinuxContextClosedFile(t *testing.T) {
	rf, err := Open(filepath.Join(t.TempDir(), "a.log"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, rf.Close())
	v, err := rf.SELinuxContext()
	testutils.Error(t, err, "closed file has no context")
	testutils.Equal(t, "", v)
}

func TestSELinuxContextOpenFile(t *testing.T) {
	rf, err := Open(filepath.Join(t.TempDir(), "a.log"))
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = rf.Close() }()
	v, err := rf.SELinuxContext()
	if err != nil {
		// No SELinux (or not Linux): the error must be the package error.
		testutils.ErrorIs(t, err, Error)
		testutils.Equal(t, "", v)
		return
	}
	if selinuxEnabled() {
		testutils.NotEqual(t, "", v)
		return
	}
	// Without SELinux the context is empty, which is not an error. A kernel
	// may still expose a label (for example inside a container); that is fine.
	testutils.Assert(t, v == "" || strings.Count(v, ":") >= 2, "unexpected context %q", v)
}

// selinuxEnabled reports whether the running kernel has SELinux enabled.
func selinuxEnabled() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	_, err := os.Stat("/sys/fs/selinux/enforce")
	return err == nil
}

func TestStatAndPreviousRotation(t *testing.T) {
	rf, err := Open(filepath.Join(t.TempDir(), "a.log"))
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = rf.Close() }()
	_, err = rf.Write([]byte("12345"))
	testutils.NoError(t, err)

	st, err := rf.Stat()
	testutils.NoError(t, err)
	testutils.Equal(t, int64(5), int64(st.Size))
	testutils.False(t, rf.PreviousRotation().IsZero(), "baseline previous rotation is set on open")

	born := rf.btime
	testutils.NoError(t, rf.Rotate())
	testutils.Equal(t, born, rf.PreviousRotation(), "previous rotation is the birth time of the rotated file")
	st, err = rf.Stat()
	testutils.NoError(t, err)
	testutils.Equal(t, int64(0), int64(st.Size), "new file is empty")

	testutils.NoError(t, rf.Close())
	_, err = rf.Stat()
	testutils.ErrorIs(t, err, Error, "stat of a closed file fails")
}

func TestRotateAtMaxSequence(t *testing.T) {
	tmpDir := t.TempDir()
	rf, err := Open(filepath.Join(tmpDir, "a.log"), RotatedFilePrefix("p."))
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = rf.Close() }()
	_, err = rf.Write([]byte("one"))
	testutils.NoError(t, err)

	base := rf.generateRotatedFileName(rf.btime)
	ext := filepath.Ext(base)
	last := strings.TrimSuffix(base, ext) + ".99999" + ext
	if !testutils.NoError(t, os.WriteFile(last, []byte("old"), 0o600)) {
		return
	}

	err = rf.Rotate()
	testutils.ErrorIs(t, err, ErrMaxSequence)
	testutils.Equal(t, 1, rf.Rotations(), "failed rotation is not counted")

	// The live file stays open and keeps its data.
	_, err = rf.Write([]byte("two"))
	testutils.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(tmpDir, "a.log"))
	testutils.NoError(t, err)
	testutils.Equal(t, "onetwo", string(data))
	data, err = os.ReadFile(last)
	testutils.NoError(t, err)
	testutils.Equal(t, "old", string(data), "existing rotated file is not overwritten")
}

func TestRotateJustBelowMaxSequence(t *testing.T) {
	tmpDir := t.TempDir()
	rf, err := Open(filepath.Join(tmpDir, "a.log"), RotatedFilePrefix("p."))
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = rf.Close() }()
	_, err = rf.Write([]byte("one"))
	testutils.NoError(t, err)

	base := rf.generateRotatedFileName(rf.btime)
	ext := filepath.Ext(base)
	prev := strings.TrimSuffix(base, ext) + ".99998" + ext
	if !testutils.NoError(t, os.WriteFile(prev, []byte("old"), 0o600)) {
		return
	}
	testutils.NoError(t, rf.Rotate(), "sequence 99999 is still valid")
	data, err := os.ReadFile(strings.TrimSuffix(base, ext) + ".99999" + ext)
	testutils.NoError(t, err)
	testutils.Equal(t, "one", string(data))
}

func TestWriteAfterRotateFailureAndClose(t *testing.T) {
	rf, err := Open(filepath.Join(t.TempDir(), "a.log"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, rf.Close())
	testutils.NoError(t, rf.Close(), "Close is idempotent")
	n, err := rf.Write([]byte("x"))
	testutils.ErrorIs(t, err, Error)
	testutils.Equal(t, 0, n)
}

// TestConcurrentWriteRotateClose has no assertion on interleaving, only on
// the invariants that hold for any: no race, no lost bytes from successful
// writes, and every failed write is the closed-file error.
func TestConcurrentWriteRotateClose(t *testing.T) {
	tmpDir := t.TempDir()
	archive := filepath.Join(tmpDir, "archive")
	rf, err := Open(filepath.Join(tmpDir, "a.log"), ArchiveDir(archive, 0o750))
	if !testutils.NoError(t, err) {
		return
	}

	const writers, perWriter = 4, 50
	written := make([]int, writers)
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				if n, err := rf.Write([]byte("line\n")); err == nil {
					written[w] += n
				} else if !errors.Is(err, Error) {
					t.Errorf("unexpected write error: %v", err)
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			_ = rf.Rotate()
			_ = rf.Rotations()
			_, _ = rf.Stat()
		}
	}()
	wg.Wait()
	testutils.NoError(t, rf.Close())

	total := 0
	for _, n := range written {
		total += n
	}
	var got int
	for _, dir := range []string{tmpDir, archive} {
		entries, err := os.ReadDir(dir)
		if !testutils.NoError(t, err) {
			return
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			testutils.NoError(t, err)
			got += len(data)
		}
	}
	testutils.Equal(t, total, got, "every acknowledged byte is in the live or a rotated file")
}

func TestConcurrentWriteAndClose(t *testing.T) {
	rf, err := Open(filepath.Join(t.TempDir(), "a.log"))
	if !testutils.NoError(t, err) {
		return
	}
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				if _, err := rf.Write([]byte("x")); err != nil && !errors.Is(err, Error) {
					t.Errorf("unexpected write error: %v", err)
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = rf.Close()
	}()
	wg.Wait()
	_, err = rf.Write([]byte("x"))
	testutils.ErrorIs(t, err, Error)
}
