// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

//go:build !windows

package fsutils

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

func ensurePrivateDir(path string, euid int) error {
	// Lstat: never follow a symlink somebody planted at the final element.
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err = os.MkdirAll(path, 0o700); err != nil {
			return err
		}
		info, err = os.Lstat(path)
	}
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%w: %s is not a directory", ErrUnsafeDir, path)
	}
	// Applies to root too: a predictable shared path such as /tmp/<slug>-0
	// can be pre-created by an unprivileged user, and root must not trust it.
	if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != euid {
		return fmt.Errorf("%w: %s is owned by uid %d, not %d", ErrUnsafeDir, path, st.Uid, euid)
	}
	if info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%w: %s is writable by others (%v)", ErrUnsafeDir, path, info.Mode().Perm())
	}
	return nil
}
