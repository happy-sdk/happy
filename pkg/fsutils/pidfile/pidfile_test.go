// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package pidfile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestNew(t *testing.T) {
	tmpDir := t.TempDir()
	pidfilePath := filepath.Join(tmpDir, "test.pid")

	// Test creating a new pidfile with default PID (current process)
	pf, err := New(pidfilePath, 0, 0644)
	testutils.NoError(t, err, "expected no error creating pidfile")
	testutils.NotNil(t, pf, "expected non-nil pidfile")
	defer func() { _ = pf.Close() }()

	// Verify file exists
	_, err = os.Stat(pidfilePath)
	testutils.NoError(t, err, "expected pidfile to exist")

	// Test creating with explicit PID
	pidfilePath2 := filepath.Join(tmpDir, "test2.pid")
	pf2, err := New(pidfilePath2, 12345, 0644)
	testutils.NoError(t, err, "expected no error creating pidfile with explicit PID")
	testutils.NotNil(t, pf2, "expected non-nil pidfile")
	defer func() { _ = pf2.Close() }()

	// Verify PID was written correctly
	pid, err := pf2.PID()
	testutils.NoError(t, err, "expected no error reading PID")
	testutils.Equal(t, 12345, pid, "expected PID to match")

	// Test creating pidfile that already exists (should fail)
	_, err = New(pidfilePath, 0, 0644)
	testutils.Error(t, err, "expected error when pidfile already exists")
}

func TestOpen(t *testing.T) {
	tmpDir := t.TempDir()
	pidfilePath := filepath.Join(tmpDir, "test.pid")

	// Create a pidfile first
	pf, err := New(pidfilePath, 12345, 0644)
	testutils.NoError(t, err, "expected no error creating pidfile")
	_ = pf.Close()

	// Test opening existing pidfile
	pf2, err := Open(pidfilePath)
	testutils.NoError(t, err, "expected no error opening pidfile")
	testutils.NotNil(t, pf2, "expected non-nil pidfile")
	defer func() { _ = pf2.Close() }()

	// Verify we can read the PID
	pid, err := pf2.PID()
	testutils.NoError(t, err, "expected no error reading PID")
	testutils.Equal(t, 12345, pid, "expected PID to match")

	// Test opening non-existent pidfile
	_, err = Open(filepath.Join(tmpDir, "nonexistent.pid"))
	testutils.Error(t, err, "expected error opening non-existent pidfile")
}

func TestPID(t *testing.T) {
	tmpDir := t.TempDir()
	pidfilePath := filepath.Join(tmpDir, "test.pid")

	// Create pidfile with known PID
	pf, err := New(pidfilePath, 99999, 0644)
	testutils.NoError(t, err, "expected no error creating pidfile")
	defer func() { _ = pf.Close() }()

	// Read PID
	pid, err := pf.PID()
	testutils.NoError(t, err, "expected no error reading PID")
	testutils.Equal(t, 99999, pid, "expected PID to match")

	// Read again (should work multiple times)
	pid2, err := pf.PID()
	testutils.NoError(t, err, "expected no error reading PID again")
	testutils.Equal(t, 99999, pid2, "expected PID to match on second read")
}

func TestLock(t *testing.T) {
	tmpDir := t.TempDir()
	pidfilePath := filepath.Join(tmpDir, "test.pid")

	// Create and lock pidfile
	pf, err := New(pidfilePath, 0, 0644)
	testutils.NoError(t, err, "expected no error creating pidfile")
	defer func() { _ = pf.Close() }()

	err = pf.Lock()
	_ = err

	// Test that we can't create another pidfile with the same path
	_, err = New(pidfilePath, 0, 0644)
	testutils.Error(t, err, "expected error when trying to create locked pidfile")
}

func TestUnlock(t *testing.T) {
	tmpDir := t.TempDir()
	pidfilePath := filepath.Join(tmpDir, "test.pid")

	// Create pidfile
	pf, err := New(pidfilePath, 0, 0644)
	testutils.NoError(t, err, "expected no error creating pidfile")

	// Unlock should succeed
	err = pf.Unlock()
	testutils.NoError(t, err, "expected no error unlocking pidfile")

	// Close the file
	err = pf.Close()
	testutils.NoError(t, err, "expected no error closing pidfile")
}

func TestRemove(t *testing.T) {
	tmpDir := t.TempDir()
	pidfilePath := filepath.Join(tmpDir, "test.pid")

	// Create pidfile
	pf, err := New(pidfilePath, 0, 0644)
	testutils.NoError(t, err, "expected no error creating pidfile")

	// Verify file exists
	_, err = os.Stat(pidfilePath)
	testutils.NoError(t, err, "expected pidfile to exist")

	// Remove should succeed
	err = pf.Remove()
	testutils.NoError(t, err, "expected no error removing pidfile")

	// Verify file is removed
	_, err = os.Stat(pidfilePath)
	testutils.Error(t, err, "expected error when statting removed pidfile")
	testutils.Assert(t, os.IsNotExist(err), "expected IsNotExist error")

}

func TestFileOperations(t *testing.T) {
	tmpDir := t.TempDir()
	pidfilePath := filepath.Join(tmpDir, "test.pid")

	pf, err := New(pidfilePath, 0, 0644)
	testutils.NoError(t, err, "expected no error creating pidfile")
	defer func() { _ = pf.Close() }()

	name := pf.Name()
	testutils.Equal(t, pidfilePath, name, "expected filename to match")

	testutils.Assert(t, pf.File != nil, "expected embedded File to be non-nil")
}

func TestPIDInvalidContent(t *testing.T) {
	for name, content := range map[string]string{
		"trailing garbage": "123abc",
		"negative":         "-5",
		"zero":             "0",
		"empty":            "",
		"whitespace":       " \n\t ",
	} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "x.pid")
			if !testutils.NoError(t, os.WriteFile(p, []byte(content), 0600)) {
				return
			}
			pf, err := Open(p)
			if !testutils.NoError(t, err) {
				return
			}
			defer func() { _ = pf.Close() }()
			pid, err := pf.PID()
			testutils.Error(t, err, "expected error for %q", content)
			testutils.Assert(t, errors.Is(err, Error), "error must wrap Error")
			testutils.Equal(t, 0, pid)
		})
	}
}

func TestPIDValidContent(t *testing.T) {
	for _, content := range []string{"12345", "12345\n"} {
		p := filepath.Join(t.TempDir(), "x.pid")
		if !testutils.NoError(t, os.WriteFile(p, []byte(content), 0600)) {
			return
		}
		pf, err := Open(p)
		if !testutils.NoError(t, err) {
			return
		}
		pid, err := pf.PID()
		_ = pf.Close()
		testutils.NoError(t, err)
		testutils.Equal(t, 12345, pid)
	}
}

func TestNewExistingFileKeepsContent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.pid")
	if !testutils.NoError(t, os.WriteFile(p, []byte("4242"), 0600)) {
		return
	}
	pf, err := New(p, 1, 0600)
	testutils.Error(t, err, "O_EXCL must refuse an existing file")
	testutils.Nil(t, pf)
	testutils.Assert(t, errors.Is(err, Error), "error must wrap Error")
	testutils.Assert(t, errors.Is(err, os.ErrExist), "error must wrap os.ErrExist")
	data, rerr := os.ReadFile(p)
	testutils.NoError(t, rerr)
	testutils.Equal(t, "4242", string(data), "existing file must be left alone")
}

func TestNewSecondWhileLocked(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.pid")
	pf, err := New(p, 777, 0600)
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = pf.Remove() }()

	second, err := New(p, 888, 0600)
	testutils.Error(t, err)
	testutils.Nil(t, second)
	testutils.Assert(t, errors.Is(err, os.ErrExist), "second New must fail with exist error")

	pid, err := pf.PID()
	testutils.NoError(t, err)
	testutils.Equal(t, 777, pid, "failed New must not touch the held pidfile")
}

func TestNewInMissingDir(t *testing.T) {
	pf, err := New(filepath.Join(t.TempDir(), "missing", "x.pid"), 1, 0600)
	testutils.Nil(t, pf)
	testutils.Assert(t, errors.Is(err, Error), "error must wrap Error")
	testutils.Assert(t, errors.Is(err, os.ErrNotExist), "error must wrap os.ErrNotExist")
}

func TestRemoveAfterUnlock(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.pid")
	pf, err := New(p, 0, 0600)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, pf.Unlock())
	testutils.NoError(t, pf.Remove(), "Remove after Unlock must succeed")
	_, err = os.Stat(p)
	testutils.Assert(t, os.IsNotExist(err), "pidfile must be gone")
	// The file is closed by Remove.
	testutils.Error(t, pf.Close(), "file must already be closed")
}

func TestPIDOversizedContent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.pid")
	if !testutils.NoError(t, os.WriteFile(p, []byte(strings.Repeat("1", 64)), 0600)) {
		return
	}
	pf, err := Open(p)
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = pf.Close() }()
	pid, err := pf.PID()
	testutils.Error(t, err, "content longer than the read limit is not a pid")
	testutils.Equal(t, 0, pid)
}

func TestPIDOnClosedFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.pid")
	pf, err := New(p, 5, 0600)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, pf.Close())
	pid, err := pf.PID()
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, Error), "error must wrap Error")
	testutils.Equal(t, 0, pid)
}
func TestRemoveAfterClose(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.pid")
	pf, err := New(p, 0, 0600)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, pf.Close())
	testutils.NoError(t, pf.Remove(), "Remove on a closed pidfile must still delete it")
	_, err = os.Stat(p)
	testutils.Assert(t, os.IsNotExist(err), "pidfile must be gone")
}


func TestPIDReadError(t *testing.T) {
	// A directory can be opened and seeked, but not read.
	pf, err := Open(t.TempDir())
	if !testutils.NoError(t, err) {
		return
	}
	defer func() { _ = pf.Close() }()
	pid, err := pf.PID()
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, Error), "error must wrap Error")
	testutils.Equal(t, 0, pid)
}
