// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package fsutils

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// DirBtimeSpan returns the time duration between the oldest and newest file
// in the directory based on their Btime (creation time). If recursive is true,
// it includes files in subdirectories; otherwise, it scans only the top-level directory.
func DirBtimeSpan(dir string, recursive bool) (oldest, newest time.Time, bspan time.Duration, err error) {
	return dirBtimeSpan(dir, recursive)
}

// DirSize calculates the total size of regular files in dir and its subdirectories.
// If dir is a symlink it is resolved first, so the target is measured. Symlinks
// inside the tree are not followed and not counted.
func DirSize(dir string) (int64, error) {
	var size int64
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return 0, err
	}
	err = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			size += info.Size()
		}
		return nil
	})
	return size, err
}

// IsDir checks if the given path is a directory.
func IsDir(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}

// BackupDir archives srcDir into outArchive as a tar.gz file and optionally deletes source files.
// Paths for which skip(path) returns true are not archived and not removed. When skip returns
// true for a directory, the directory and everything below it is skipped and left untouched.
// If removeSrc is true and srcDir is empty after removal, srcDir is also removed; it is kept
// when skipped paths remain. srcDir and outArchive are made absolute, so skip receives absolute
// paths. All errors are wrapped with Error.
//
// If srcDir is a symlink to a directory it is resolved and the contents of the target are
// archived; skip then receives paths below the resolved target. With removeSrc the contents
// of the target are removed, but neither the target directory nor the symlink is, so the
// symlink stays valid.
//
// Entries are written in sorted path order, parents before children, so the same tree
// yields the same entry order. File types tar cannot represent (unix sockets) are skipped:
// they are not archived and, with removeSrc, not removed. Names in the archive use "/".
func BackupDir(ctx context.Context, srcDir, outArchive string, removeSrc bool, skip func(string) bool) (err error) {
	// Make both paths absolute so that comparisons do not depend on how each was spelled.
	srcDir, err = filepath.Abs(srcDir)
	if err != nil {
		return fmt.Errorf("%w: resolve source directory: %w", Error, err)
	}
	srcIsLink := false
	if fi, lerr := os.Lstat(srcDir); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
		srcIsLink = true
		srcDir, err = filepath.EvalSymlinks(srcDir)
		if err != nil {
			return fmt.Errorf("%w: resolve source symlink: %w", Error, err)
		}
	}
	outArchive, err = filepath.Abs(outArchive)
	if err != nil {
		return fmt.Errorf("%w: resolve destination archive: %w", Error, err)
	}

	// Check if output archive exists
	if _, err := os.Stat(outArchive); err == nil {
		return fmt.Errorf("%w: destination archive %s already exists", Error, outArchive)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("%w: stat destination %s: %w", Error, outArchive, err)
	}

	// Ensure source directory exists and is a directory
	srcInfo, err := os.Stat(srcDir)
	if err != nil {
		return fmt.Errorf("%w: source directory %s: %w", Error, srcDir, err)
	}
	if !srcInfo.IsDir() {
		return fmt.Errorf("%w: source %s is not a directory", Error, srcDir)
	}

	// Check if output archive would be inside source directory
	if rel, rerr := filepath.Rel(srcDir, outArchive); rerr == nil && rel != "." && rel != ".." &&
		!strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%w: output archive %s cannot be inside source directory %s", Error, outArchive, srcDir)
	}

	// Create output file with atomic write (write to temp, then rename)
	// The temporary file is created exclusively with a unique name next to the destination,
	// so it never clobbers an existing file and concurrent backups do not share it.
	out, err := os.CreateTemp(filepath.Dir(outArchive), filepath.Base(outArchive)+".*.tmp")
	if err != nil {
		return fmt.Errorf("%w: create temporary archive for %s: %w", Error, outArchive, err)
	}
	tempArchive := out.Name()
	if e := out.Chmod(0644); e != nil && runtime.GOOS != "windows" {
		_ = out.Close()
		_ = os.Remove(tempArchive)
		return fmt.Errorf("%w: chmod temporary archive %s: %w", Error, tempArchive, e)
	}

	// Set up gzip and tar writers
	gw := gzip.NewWriter(out)
	tw := tar.NewWriter(gw)

	archiveSuccess := false

	// Defer cleanup with proper error handling
	var deferAll = func(perr error) (err error) {
		// Close writers in correct order
		if e := tw.Close(); e != nil && err == nil {
			err = fmt.Errorf("%w: close tar writer: %w", Error, e)
		}
		if e := gw.Close(); e != nil && err == nil {
			err = fmt.Errorf("%w: close gzip writer: %w", Error, e)
		}
		if e := out.Close(); e != nil && err == nil {
			err = fmt.Errorf("%w: close archive file: %w", Error, e)
		}

		// Handle temp file cleanup and atomic rename
		if archiveSuccess && err == nil {
			if e := publishArchive(tempArchive, outArchive); e != nil {
				err = e
			}
			if e2 := os.Remove(tempArchive); e2 != nil && !errors.Is(e2, os.ErrNotExist) {
				err = errors.Join(err, fmt.Errorf("remove temp archive: %w", e2))
			}
		} else {
			// Clean up temp file on failure
			if e := os.Remove(tempArchive); e != nil {
				err = errors.Join(err, fmt.Errorf("remove temp archive: %w", e))
			}
		}
		return errors.Join(perr, err)
	}

	// Collect all files first to ensure consistent view
	var filesToArchive []string
	err = filepath.WalkDir(srcDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("%w: walk %s: %w", Error, path, err)
		}

		// Skip root directory, temp archive, and user-specified files
		if path == srcDir || path == tempArchive || path == outArchive {
			return nil
		}
		if skip != nil && skip(path) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		filesToArchive = append(filesToArchive, path)
		return nil
	})
	if err != nil {
		return deferAll(fmt.Errorf("%w: collect files to archive: %w", Error, err))
	}

	// Entries are written one at a time in sorted path order, so a directory always
	// precedes its children and the archive of a given tree is reproducible.
	sort.Strings(filesToArchive)
	archived := filesToArchive[:0:0]
	for _, path := range filesToArchive {
		if ctx.Err() != nil {
			return deferAll(fmt.Errorf("%w: context canceled during archiving", Error))
		}

		ok, err := archiveEntry(tw, srcDir, path)
		if err != nil {
			return deferAll(fmt.Errorf("%w: archive files: %w", Error, err))
		}
		if ok {
			archived = append(archived, path)
		}
	}
	// Unsupported entries (sockets) and entries deleted meanwhile are not removed.
	filesToArchive = archived
	sem := make(chan struct{}, 10) // Limit removal concurrency

	archiveSuccess = true

	// If not removing source, we're done
	if !removeSrc {
		return deferAll(nil)
	}

	// Remove source files in reverse order (deepest first) to handle directories properly
	sort.Sort(sort.Reverse(sort.StringSlice(filesToArchive)))

	// Use separate context-aware removal with timeout and retries
	return deferAll(removeSourceFiles(ctx, filesToArchive, srcDir, srcIsLink, sem))
}

func removeSourceFiles(ctx context.Context, filesToRemove []string, srcDir string, keepSrcDir bool, sem chan struct{}) error {
	// Split into non-directories (removed concurrently) and directories
	// (removed afterwards, sequentially, deepest first), so a directory is
	// never removed before its contents.
	var files, dirs []string
	for _, path := range filesToRemove {
		info, err := os.Lstat(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return fmt.Errorf("%w: stat %s: %w", Error, path, err)
		}
		if info.IsDir() {
			dirs = append(dirs, path)
		} else {
			files = append(files, path)
		}
	}
	// Deepest first: longer paths never precede their ancestors.
	sort.SliceStable(dirs, func(i, j int) bool {
		di, dj := strings.Count(dirs[i], string(filepath.Separator)), strings.Count(dirs[j], string(filepath.Separator))
		if di != dj {
			return di > dj
		}
		return dirs[i] > dirs[j]
	})

	var wg sync.WaitGroup
	errChan := make(chan error, len(files))

	for _, path := range files {

		// Check context before each batch
		if ctx.Err() != nil {
			wg.Wait()
			return fmt.Errorf("%w: context canceled before removal", Error)
		}

		path := path // Capture for goroutine

		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return fmt.Errorf("%w: context canceled during removal", Error)
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()

			// Retry removal with exponential backoff for transient failures
			maxRetries := 3
			for attempt := range maxRetries {
				if ctx.Err() != nil {
					errChan <- fmt.Errorf("%w: context canceled during removal retry", Error)
					return
				}

				err := os.Remove(path)
				if err == nil || errors.Is(err, os.ErrNotExist) {
					return // Success or already removed
				}

				if isTransientError(err) && attempt < maxRetries-1 {
					// Exponential backoff: 10ms, 100ms, 1s
					backoff := time.Duration(10*math.Pow(10, float64(attempt))) * time.Millisecond

					select {
					case <-time.After(backoff):
						continue // Retry
					case <-ctx.Done():
						errChan <- fmt.Errorf("%w: context canceled during removal backoff", Error)
						return
					}
				}

				// Final attempt failed or non-transient error
				errChan <- fmt.Errorf("%w: remove %s (attempt %d/%d): %w", Error, path, attempt+1, maxRetries, err)
				return
			}
		}()
	}

	// Wait for all removal operations to complete
	wg.Wait()
	close(errChan)

	// Collect any errors (but don't fail on the first one)
	var errs []error
	for err := range errChan {
		errs = append(errs, err)
	}

	if len(errs) > 0 {
		// Return first error, but log others if you have logging
		return errs[0]
	}

	// Remove directories deepest first. A directory that still holds
	// entries (skipped paths) is kept silently, as are its ancestors.
	for _, path := range dirs {
		if ctx.Err() != nil {
			return fmt.Errorf("%w: context canceled during removal", Error)
		}
		err := os.Remove(path)
		if err == nil || errors.Is(err, os.ErrNotExist) || isDirectoryNotEmpty(err) {
			continue
		}
		return fmt.Errorf("%w: remove %s: %w", Error, path, err)
	}

	// A symlinked source keeps its target so the link does not dangle.
	if keepSrcDir {
		return nil
	}

	// Finally, try to remove the source directory itself
	if err := os.Remove(srcDir); err != nil && !os.IsNotExist(err) {
		// If directory is not empty, that's usually fine
		if !isDirectoryNotEmpty(err) {
			return fmt.Errorf("%w: remove source directory %s: %w", Error, srcDir, err)
		}
	}

	return nil
}

// Helper function to check if error indicates directory is not empty
func isDirectoryNotEmpty(err error) bool {
	if pathErr, ok := err.(*os.PathError); ok {
		return pathErr.Err == syscall.ENOTEMPTY || pathErr.Err == syscall.EEXIST
	}
	return false
}

// Helper function to check if an error is transient and worth retrying
func isTransientError(err error) bool {
	if pathErr, ok := err.(*os.PathError); ok {
		switch pathErr.Err {
		case syscall.EBUSY, syscall.ETXTBSY, syscall.EAGAIN:
			return true
		}
	}
	return false
}

// archiveEntry writes path to tw. It reports false when the entry was not archived
// because it is unsupported by tar (sockets) or vanished before it could be read.
func archiveEntry(tw *tar.Writer, srcDir, path string) (bool, error) {
	info, err := os.Lstat(path) // Use Lstat to handle symlinks properly
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil // deleted during archiving
		}
		return false, fmt.Errorf("%w: stat %s: %w", Error, path, err)
	}
	if info.Mode()&os.ModeSocket != 0 {
		return false, nil
	}

	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return false, fmt.Errorf("%w: create tar header for %s: %w", Error, path, err)
	}

	rel, err := filepath.Rel(srcDir, path)
	if err != nil {
		return false, fmt.Errorf("%w: get relative path for %s: %w", Error, path, err)
	}
	header.Name = filepath.ToSlash(rel)

	if info.Mode()&os.ModeSymlink != 0 {
		if header.Linkname, err = os.Readlink(path); err != nil {
			return false, fmt.Errorf("%w: read symlink %s: %w", Error, path, err)
		}
	}

	var f *os.File
	if header.Typeflag == tar.TypeReg {
		// Open before writing the header so a vanished file leaves no half entry.
		if f, err = os.Open(path); err != nil {
			if os.IsNotExist(err) {
				return false, fmt.Errorf("%w: file %s was deleted during archiving", Error, path)
			}
			return false, fmt.Errorf("%w: open %s: %w", Error, path, err)
		}
		defer func() { _ = f.Close() }()
	}

	if err := tw.WriteHeader(header); err != nil {
		return false, fmt.Errorf("%w: write tar header for %s: %w", Error, path, err)
	}
	if f != nil {
		if _, err := io.Copy(tw, f); err != nil {
			return false, fmt.Errorf("%w: copy %s to archive: %w", Error, path, err)
		}
	}
	return true, nil
}

// publishArchive makes tmp visible as dst without replacing an existing dst: a hard link
// fails if dst exists, so of several concurrent backups exactly one succeeds. Where hard
// links are unsupported it falls back to a rename. The caller removes tmp.
func publishArchive(tmp, dst string) error {
	lerr := os.Link(tmp, dst)
	if lerr == nil {
		return nil
	}
	if errors.Is(lerr, os.ErrExist) {
		return fmt.Errorf("%w: destination archive %s already exists", Error, dst)
	}
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("%w: destination archive %s already exists", Error, dst)
	}
	if e := os.Rename(tmp, dst); e != nil {
		return fmt.Errorf("%w: rename temp archive: %w", Error, e)
	}
	return nil
}
