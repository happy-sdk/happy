// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

//go:build darwin

package fsutils

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestDarwinRuntimeDir(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root uses /var/run")
	}

	run := t.TempDir()
	t.Setenv("RUNTIME_DIRECTORY", run)
	t.Setenv("HOME", t.TempDir())
	testutils.Equal(t, run, UserRuntimeDir("app"))

	home := t.TempDir()
	t.Setenv("RUNTIME_DIRECTORY", "")
	t.Setenv("HOME", home)
	testutils.Equal(t, filepath.Join(home, "Library", "Application Support", "app", "Runtime"), UserRuntimeDir("app"))

	// no home: per-user temp dir, which is what EnsurePrivateDir protects
	t.Setenv("HOME", "")
	testutils.Equal(t, UserTempDir("app"), UserRuntimeDir("app"))
	testutils.Equal(t, filepath.Join(os.TempDir(), "app"), UserRuntimeDir("app"))
}
