// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package fsutils

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func backupTempSrc(t *testing.T) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "src")
	if !testutils.NoError(t, os.MkdirAll(src, 0o755)) {
		t.FailNow()
	}
	if !testutils.NoError(t, os.WriteFile(filepath.Join(src, "a.txt"), []byte("a"), 0o644)) {
		t.FailNow()
	}
	return src
}

func TestBackupDir_PreexistingTmpUntouched(t *testing.T) {
	src := backupTempSrc(t)
	out := filepath.Join(t.TempDir(), "out.tgz")
	if !testutils.NoError(t, os.WriteFile(out+".tmp", []byte("precious"), 0o644)) {
		return
	}
	if !testutils.NoError(t, BackupDir(context.Background(), src, out, false, nil)) {
		return
	}
	b, err := os.ReadFile(out + ".tmp")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "precious", string(b))
	if !archiveEntries(t, out)["a.txt"] {
		t.Error("archive lacks a.txt")
	}
}

func TestBackupDir_ConcurrentSameOutput(t *testing.T) {
	src := backupTempSrc(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "out.tgz")
	const n = 8
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = BackupDir(context.Background(), src, out, false, nil)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else if !strings.Contains(err.Error(), "already exists") {
			t.Errorf("unexpected error: %v", err)
		}
	}
	testutils.Equal(t, 1, ok)
	if !archiveEntries(t, out)["a.txt"] {
		t.Error("archive lacks a.txt")
	}
	entries, err := os.ReadDir(dir)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 1, len(entries))
}
