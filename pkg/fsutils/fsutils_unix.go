// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

//go:build linux || freebsd || openbsd || netbsd

package fsutils

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func availableSpace(path string) (uint64, error) {
	var stat syscall.Statfs_t
	err := syscall.Statfs(path, &stat)
	if err != nil {
		return 0, err
	}
	return uint64(stat.Bavail) * uint64(stat.Bsize), nil
}

func runtimeDir(appslug string) string {
	return resolveRuntimeDir(appslug, os.Getuid(), os.Getenv, IsDir, os.TempDir())
}

func fileStat(f *os.File) (FileInfo, error) {
	sc, err := f.SyscallConn()
	if err != nil {
		return FileInfo{}, err
	}

	var statx unix.Statx_t
	var statxErr error
	err = sc.Control(func(fd uintptr) {
		statxErr = unix.Statx(
			int(fd),
			"",
			unix.AT_EMPTY_PATH|unix.AT_STATX_SYNC_AS_STAT,
			unix.STATX_ALL,
			&statx,
		)
	})
	if err != nil {
		return FileInfo{}, fmt.Errorf("%w: %s", Error, err.Error())
	}
	if statxErr != nil {
		return FileInfo{}, fmt.Errorf("%w: statx %s", Error, statxErr.Error())
	}

	return statxFileInfo(filepath.Base(f.Name()), &statx), nil
}

// statxFileInfo converts a statx result to FileInfo. Btime is only valid when
// the kernel set STATX_BTIME in the mask; otherwise (NFS, some FUSE, older
// filesystems) it falls back to the oldest of Mtime and Ctime.
func statxFileInfo(name string, statx *unix.Statx_t) FileInfo {
	ts := func(t unix.StatxTimestamp) time.Time { return time.Unix(int64(t.Sec), int64(t.Nsec)) }
	mtime, ctime := ts(statx.Mtime), ts(statx.Ctime)
	var btime time.Time
	if statx.Mask&unix.STATX_BTIME != 0 {
		btime = ts(statx.Btime)
	} else {
		btime = mtime
		if ctime.Before(btime) {
			btime = ctime
		}
	}
	return FileInfo{
		Name:     name,
		Atime:    ts(statx.Atime),
		Btime:    btime,
		Ctime:    ctime,
		Mtime:    mtime,
		Blksize:  statx.Blksize,
		Nlink:    statx.Nlink,
		Size:     statx.Size,
		Blocks:   statx.Blocks,
		Ino:      statx.Ino,
		Mode:     statx.Mode,
		Uid:      statx.Uid,
		Gid:      statx.Gid,
		DevMajor: statx.Dev_major,
		DevMinor: statx.Dev_minor,
	}
}

func stat(path string) (FileInfo, error) {
	var statx unix.Statx_t
	err := unix.Statx(
		unix.AT_FDCWD,
		path,
		unix.AT_STATX_SYNC_AS_STAT,
		unix.STATX_ALL,
		&statx,
	)
	if err != nil {
		return FileInfo{}, fmt.Errorf("%w: %s", Error, err.Error())
	}

	return statxFileInfo(filepath.Base(path), &statx), nil
}

func fileSELinuxContext(f *os.File) (string, error) {
	sc, err := f.SyscallConn()
	if err != nil {
		return "", fmt.Errorf("%w: %w", Error, err)
	}

	buf := make([]byte, 256)
	var n int
	var xattrErr error

	err = sc.Control(func(fd uintptr) {
		n, xattrErr = unix.Fgetxattr(int(fd), "security.selinux", buf)
	})
	if err != nil {
		return "", fmt.Errorf("%w: %w", Error, err)
	}
	if xattrErr != nil {
		if errors.Is(xattrErr, unix.ENODATA) || errors.Is(xattrErr, unix.ENOTSUP) {
			return "", nil // No SELinux context available
		}
		return "", fmt.Errorf("%w: %w", Error, xattrErr)
	}

	// Trim null terminator from the SELinux context
	return strings.TrimRight(string(buf[:n]), "\x00"), nil
}

func sELinuxContext(path string) (string, error) {
	buf := make([]byte, 256)
	n, err := unix.Getxattr(path, "security.selinux", buf)
	if err != nil {
		if errors.Is(err, unix.ENODATA) || errors.Is(err, unix.ENOTSUP) {
			return "", nil // No SELinux context available
		}
		return "", err
	}

	// Trim null terminator from the SELinux context
	return strings.TrimRight(string(buf[:n]), "\x00"), nil
}

func dirBtimeSpan(dir string, recursive bool) (oldest, newest time.Time, bspan time.Duration, err error) {
	first := true

	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if !recursive && path != dir {
				return filepath.SkipDir // Skip subdirectories if not recursive
			}
			return nil // Continue scanning directories
		}

		stat, err := stat(path)
		if err != nil {
			return err
		}

		if first {
			oldest = stat.Btime
			newest = stat.Btime
			first = false
		} else {
			if stat.Btime.Before(oldest) {
				oldest = stat.Btime
			}
			if stat.Btime.After(newest) {
				newest = stat.Btime
			}
		}
		return nil
	})
	if err != nil {
		return oldest, newest, 0, err
	}

	if first {
		return oldest, newest, 0, os.ErrNotExist
	}

	return oldest, newest, newest.Sub(oldest), nil
}
