// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package fsutils

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// symlinkedRoot creates real/a ("hi"), real/sub/ and link -> real, and returns link.
func symlinkedRoot(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	real := filepath.Join(tmp, "real")
	if err := os.MkdirAll(filepath.Join(real, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "a"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(tmp, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	return link
}

func TestCountFilesAndDirsSymlinkRoot(t *testing.T) {
	link := symlinkedRoot(t)
	filec, dirc, err := CountFilesAndDirs(link)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 1, filec, "files")
	testutils.Equal(t, 2, dirc, "dirs: root and sub")
}

func TestDirSizeSymlinkRoot(t *testing.T) {
	link := symlinkedRoot(t)
	size, err := DirSize(link)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, int64(2), size, "size")
}
