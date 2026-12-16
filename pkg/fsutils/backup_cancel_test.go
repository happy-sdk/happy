// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package fsutils

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// cancelAfterCtx reports context.Canceled from Err after n calls, so the
// cancellation happens at a fixed point of the archive loop while earlier
// files are already being written by worker goroutines.
type cancelAfterCtx struct {
	context.Context
	calls atomic.Int64
	n     int64
}

func (c *cancelAfterCtx) Err() error {
	if c.calls.Add(1) > c.n {
		return context.Canceled
	}
	return nil
}

func TestBackupDirCancelWaitsForWriters(t *testing.T) {
	src := t.TempDir()
	rnd := rand.New(rand.NewSource(1))
	buf := make([]byte, 2<<20)
	for i := 0; i < 60; i++ {
		_, _ = rnd.Read(buf)
		name := filepath.Join(src, fmt.Sprintf("f%03d.bin", i))
		if !testutils.NoError(t, os.WriteFile(name, buf, 0o644)) {
			return
		}
	}
	dstDir := t.TempDir()
	out := filepath.Join(dstDir, "backup.tar.gz")

	ctx := &cancelAfterCtx{Context: context.Background(), n: 30}
	err := BackupDir(ctx, src, out, false, nil)
	if !testutils.Error(t, err) {
		return
	}
	testutils.ErrorIs(t, err, Error)

	entries, rerr := os.ReadDir(dstDir)
	if !testutils.NoError(t, rerr) {
		return
	}
	testutils.Equal(t, 0, len(entries), "no archive or temp file may remain")
}
