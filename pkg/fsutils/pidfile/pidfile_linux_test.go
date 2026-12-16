// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

//go:build linux

package pidfile

import (
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// TestNewWriteFailureRemovesFile makes the pid write fail with EFBIG by
// lowering the file size limit to zero. It must not run in parallel as the
// limit is process wide.
func TestNewWriteFailureRemovesFile(t *testing.T) {
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Skipf("getrlimit: %v", err)
	}
	signal.Ignore(syscall.SIGXFSZ)
	defer signal.Reset(syscall.SIGXFSZ)
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 0, Max: old.Max}); err != nil {
		t.Skipf("setrlimit: %v", err)
	}
	defer func() { _ = syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old) }()

	p := filepath.Join(t.TempDir(), "x.pid")
	pf, err := New(p, 0, 0600)
	testutils.Nil(t, pf)
	testutils.Assert(t, errors.Is(err, Error), "error must wrap Error")
	testutils.Assert(t, errors.Is(err, syscall.EFBIG), "error must report the failed write")
	_, serr := os.Stat(p)
	testutils.Assert(t, os.IsNotExist(serr), "failed New must not leave the pidfile behind")
}
