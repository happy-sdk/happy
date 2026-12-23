// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

/*
Package tail provides functionality for tailing files and readers, similar to the Unix 'tail -f' command.
It uses Go's iterator pattern to provide a composable and memory-efficient way to stream lines from files
and readers, with support for file rotation detection and context-based cancellation.

The package offers two main approaches:
  - iter.Seq2[string, error] for explicit error handling during iteration
  - iter.Seq[string] for simpler cases where iteration stops on the first error

# Basic Usage

To tail a file and handle errors explicitly:

	ctx := context.Background()
	for line, err := range tail.TailFile(ctx, "app.log", 10) {
		if err != nil {
			log.Printf("Error: %v", err)
			break
		}
		fmt.Println(line)
	}

To tail a file with automatic error handling (stops on first error):

	for line := range tail.TailLines(ctx, "app.log", 10) {
		fmt.Println(line)
	}

# File Rotation Support

TailFile automatically detects file rotation (rename/remove events), drains the
old file, waits for the new file to appear and reads it from the start:

	// This will continue working even if app.log is rotated
	for line := range tail.TailLines(ctx, "app.log", 0) {
		processLogLine(line)
	}

# Reader Support

For non-file readers, use TailReader:

	reader := strings.NewReader("line1\nline2\nline3\n")
	for line := range tail.TailReaderLines(ctx, reader, 2) {
		fmt.Println(line) // Prints: line2, line3
	}

# Initial Lines Parameter

The parameter 'n' controls how many recent lines to read initially:
  - n > 0: Read the last n lines initially, then stream new lines
  - n = 0: Read the last 10 lines initially (default), then stream new lines
  - n < 0 (use -1): Skip initial lines, only stream new lines as they're written

For TailFile, n = -1 seeks to the end of the file and streams only data appended
afterwards. For TailReader with an io.ReadSeeker, n = -1 likewise seeks to the end
and yields only data that becomes readable after that point (a static reader such
as strings.Reader therefore yields nothing). A plain io.Reader cannot be seeked,
so there is nothing to skip: with n = -1 every line it produces is streamed.

# Composition with Standard Library

The iterators work seamlessly with Go's standard library functions:

	// Collect all lines into a slice
	lines := slices.Collect(tail.TailLines(ctx, "app.log", 5))

	// Filter lines while tailing
	for line := range tail.TailLines(ctx, "app.log", -1) {
		if strings.Contains(line, "ERROR") {
			alert(line)
		}
	}

# Context Cancellation

All functions respect context cancellation for graceful shutdown, including
TailReader on a reader that is blocked waiting for data (see TailReader):

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for line := range tail.TailLines(ctx, "app.log", 0) {
		if shouldStop(line) {
			cancel() // Will stop the iteration
			break
		}
		process(line)
	}

# Performance Considerations

The package is designed for efficiency:
  - Uses buffered I/O for reading
  - Debounces rapid file writes: a write event within 10ms of the previous
    read does not read at once but arms a timer, so one trailing read still
    happens when the window elapses and no data is left unread
  - Lines are limited to the maximum buffer size (1 MiB by default, see
    SetBufferSizes); a longer line makes streaming fail with bufio.ErrTooLong
  - Efficiently seeks backward to read last N lines from large files
  - Memory usage scales with the number of initial lines requested, not file size
  - Pull-based iteration provides natural backpressure

# Error Handling

Errors can be handled in two ways:

 1. Explicit error handling with iter.Seq2[string, error]:
    for line, err := range tail.TailFile(ctx, "app.log", 10) {
    if err != nil {
    // Handle specific error
    continue // or break
    }
    // Process line
    }

 2. Automatic error handling with iter.Seq[string] (stops on first error):
    for line := range tail.TailLines(ctx, "app.log", 10) {
    // Process line (iteration stops if any error occurs)
    }

# Supported Platforms

The package works on all platforms supported by Go, with file rotation detection
using the fsnotify package. Rotation relies on fsnotify Rename and Remove
events. On Linux, removing a file that is still open produces only a Chmod
event (the link count changed); TailFile then checks whether the path still
refers to the open file and treats a missing or different file as rotation.
Delivery of events varies with the filesystem; network filesystems may not
report changes made by other hosts.
*/
package tail

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"iter"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/happy-sdk/happy/pkg/bytesize"
)

const (
	DefaultInitialLines = 10
	// 8 KiB buffer - better for modern structured logging
	// Handles most JSON logs without reallocation
	DefaultBufferSize    = 8 * bytesize.KiB
	DefaultMaxBufferSize = bytesize.MiB
)

var (
	currentBufferSize    atomic.Uint64
	currentMaxBufferSize atomic.Uint64
)

func init() {
	SetBufferSizes(DefaultBufferSize, DefaultMaxBufferSize)
}

// SetBufferSizes sets the initial scan buffer size and the maximum line
// length (the largest buffer a scan may grow to) used by later scans.
//
// Valid values are bufferSize > 0 and maxBufferSize >= bufferSize. Invalid
// values are clamped rather than rejected: a zero bufferSize becomes
// DefaultBufferSize, and a maxBufferSize below bufferSize is raised to
// bufferSize. Both sizes are clamped to math.MaxInt, the largest buffer
// bufio.Scanner can use. Lines longer than maxBufferSize fail the scan with
// bufio.ErrTooLong.
//
// The change applies to scans started after the call; scans already running
// keep the sizes they began with. Buffers already held in the internal pool
// that no longer match the new bufferSize are discarded and reallocated when
// next used, so the new size takes full effect.
func SetBufferSizes(bufferSize, maxBufferSize bytesize.IECSize) {
	if bufferSize == 0 {
		bufferSize = DefaultBufferSize
	}
	if maxBufferSize < bufferSize {
		maxBufferSize = bufferSize
	}
	// Sizes are used as int by bufio.Scanner; a larger value would wrap
	// negative (always on 32-bit above 2 GiB), so clamp to math.MaxInt.
	bufferSize = min(bufferSize, bytesize.IECSize(math.MaxInt))
	maxBufferSize = min(max(maxBufferSize, bufferSize), bytesize.IECSize(math.MaxInt))
	currentBufferSize.Store(bufferSize.Bytes())
	currentMaxBufferSize.Store(maxBufferSize.Bytes())
}

// BufferSizes returns the sizes set by SetBufferSizes (after clamping): the
// initial scan buffer size and the maximum line length. Scans started after
// a SetBufferSizes call use the returned values; pooled buffers of another
// size are not reused.
func BufferSizes() (bufferSize, maxBufferSize bytesize.IECSize) {
	bufferSize = bytesize.IECSize(currentBufferSize.Load())
	maxBufferSize = bytesize.IECSize(currentMaxBufferSize.Load())
	return
}

// Pool for reusable byte slices to reduce allocations in scanners
var bufferPool = sync.Pool{
	New: func() any {
		bufferSize, _ := BufferSizes()
		buf := make([]byte, bufferSize.Bytes())
		return &buf
	},
}

// newScannerWithPooledBuffer creates a scanner with a pooled buffer for efficiency
func newScannerWithPooledBuffer(r io.Reader) (*bufio.Scanner, func()) {
	bufferSize, maxBufferSize := BufferSizes()

	bufPtr := bufferPool.Get().(*[]byte)
	if uint64(cap(*bufPtr)) != bufferSize.Bytes() {
		// Pooled before the sizes changed: replace it.
		buf := make([]byte, bufferSize.Bytes())
		bufPtr = &buf
	}
	scanner := bufio.NewScanner(r)

	// Allow growth up to maxBufferSize for very large log entries
	// e.g. (stack traces, etc.)
	scanner.Buffer(*bufPtr, int(maxBufferSize.Bytes()))

	// Return cleanup function. Note: bufio.Scanner.Buffer never grows *bufPtr
	// itself (it reallocates its own internal buffer instead), so cap(*bufPtr)
	// never changes here regardless of line size - this just resets length.
	cleanup := func() {
		*bufPtr = (*bufPtr)[:min(len(*bufPtr), int(bufferSize))]
		bufferPool.Put(bufPtr)
	}

	return scanner, cleanup
}

// scanTerminated yields newline-terminated lines of f. An unterminated tail
// is not yielded: the file offset is rewound to its start so it is re-read,
// complete, once its newline arrives. With final set the tail is yielded as a
// line (used when the file will receive no more writes). It reports false when
// iteration must stop; any error has then already been yielded.
func scanTerminated(ctx context.Context, f tailFile, final bool, yield func(string, error) bool) bool {
	scanner, cleanup := newScannerWithPooledBuffer(f)
	defer cleanup()
	pending := 0
	if !final {
		scanner.Split(func(data []byte, atEOF bool) (int, []byte, error) {
			if atEOF && len(data) > 0 && bytes.IndexByte(data, '\n') < 0 {
				pending = len(data)
				return 0, nil, nil
			}
			adv, tok, err := bufio.ScanLines(data, atEOF)
			return adv, tok, err
		})
	}
	for scanner.Scan() {
		if !yield(scanner.Text(), nil) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		default:
		}
	}
	if err := scanner.Err(); err != nil && err != io.EOF {
		yield("", err)
		return false
	}
	if pending > 0 {
		if _, err := f.Seek(-int64(pending), io.SeekCurrent); err != nil {
			yield("", err)
			return false
		}
	}
	return true
}

// fsWatcher abstracts the subset of *fsnotify.Watcher's behavior TailFile
// depends on. Tests substitute a fully controllable fake so file-rotation,
// debounce, and error-handling paths can be exercised deterministically
// instead of racing against real filesystem event timing.
type fsWatcher interface {
	Add(name string) error
	Close() error
	Events() <-chan fsnotify.Event
	Errors() <-chan error
}

// fsnotifyWatcher adapts *fsnotify.Watcher (whose Events/Errors are fields,
// not methods) to fsWatcher.
type fsnotifyWatcher struct{ *fsnotify.Watcher }

func (w *fsnotifyWatcher) Events() <-chan fsnotify.Event { return w.Watcher.Events }
func (w *fsnotifyWatcher) Errors() <-chan error          { return w.Watcher.Errors }

// tailFile abstracts the subset of *os.File's behavior TailFile depends on,
// so tests can inject Stat/Seek failures (e.g. mid-tail, during rotation)
// deterministically instead of needing to provoke real filesystem errors.
type tailFile interface {
	Read(p []byte) (int, error)
	Seek(offset int64, whence int) (int64, error)
	Stat() (os.FileInfo, error)
	Close() error
}

// newWatcher, resolveAbsPath, and openFile are indirection points so tests
// can inject controllable failures instead of depending on real OS/fsnotify
// failure modes that are impractical or unsafe to trigger for real (e.g.
// exhausting inotify instance limits, or making os.Getwd fail).
var (
	newWatcher = func() (fsWatcher, error) {
		w, err := fsnotify.NewWatcher()
		if err != nil {
			return nil, err
		}
		return &fsnotifyWatcher{w}, nil
	}
	resolveAbsPath = filepath.Abs
	openFile       = func(name string) (tailFile, error) {
		f, err := os.Open(name)
		if err != nil {
			return nil, err
		}
		// A directory opens, seeks to its end and can be watched on Linux and
		// macOS, so tailing one would wait for events forever; Windows refuses
		// it by itself. Refuse it here, the same on every OS.
		if info, err := f.Stat(); err == nil && info.IsDir() {
			_ = f.Close()
			return nil, &os.PathError{Op: "tail", Path: name, Err: errors.New("is a directory")}
		}
		return f, nil
	}
)

// TailFile watches the specified file for changes and returns an iterator over lines.
// The parameter n specifies the number of most recent lines to read initially (default 10).
// If n = -1, no initial lines are read, and only new lines are streamed.
// The iterator stops when the context is canceled or an error occurs.
//
// On rotation (a rename or remove of the file, or the path coming to refer to another file) TailFile first yields any lines
// still unread from the old file handle, then closes it. If the path does not
// exist yet, which is normal for rename-then-create rotation, it waits, retrying
// with a backoff, until the file appears or ctx is canceled, and then reads the
// new file from its start. Any other error while reopening is yielded and ends
// the iteration.
func TailFile(ctx context.Context, filePath string, n int) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		// Initialize file watcher
		watcher, err := newWatcher()
		if err != nil {
			yield("", err)
			return
		}
		defer func() { _ = watcher.Close() }()

		// Resolve absolute path to handle renames
		absPath, err := resolveAbsPath(filePath)
		if err != nil {
			yield("", err)
			return
		}

		// Open the file
		file, err := openFile(absPath)
		if err != nil {
			yield("", err)
			return
		}
		defer func() { _ = file.Close() }()

		// Read initial lines if n >= 0
		if n >= 0 {
			if n == 0 {
				n = DefaultInitialLines
			}
			lines, err := readLastTerminatedLines(file, n)
			if err != nil {
				yield("", err)
				return
			}
			// Yield initial lines
			for _, line := range lines {
				if !yield(line, nil) {
					return
				}
				select {
				case <-ctx.Done():
					return
				default:
				}
			}
		} else {
			// Seek to the end if n = -1
			_, err = file.Seek(0, io.SeekEnd)
			if err != nil {
				yield("", err)
				return
			}
		}

		// Add file to watcher
		err = watcher.Add(absPath)
		if err != nil {
			yield("", err)
			return
		}

		currentFile := file
		// Zero value, not time.Now(): a real write landing within 10ms of
		// attaching the watcher must never be debounced away just because
		// it happens to be "recent" relative to startup.
		var lastWrite time.Time

		// mark holds the bytes just before the read offset, to notice a file
		// that was truncated and regrown past the offset between two reads.
		var mark []byte

		// scan reads the new complete lines and remembers what precedes the
		// offset afterwards.
		scan := func() bool {
			if !scanTerminated(ctx, currentFile, false, yield) {
				return false
			}
			var err error
			if mark, err = readMark(currentFile); err != nil {
				yield("", err)
				return false
			}
			return true
		}

		// Data written between the initial read and watcher.Add produces no
		// event, so read once more now that the watcher is attached.
		if !scan() {
			return
		}

		// drain yields all remaining complete lines of f. It reports false
		// when iteration must stop (consumer stopped, ctx done, or an error
		// which has already been yielded).
		drain := func(f tailFile) bool {
			return scanTerminated(ctx, f, true, yield)
		}

		// readNew reports false when iteration must stop.
		readNew := func() bool {
			lastWrite = time.Now()

			// Check for truncation by comparing current file size
			info, err := currentFile.Stat()
			if err != nil {
				yield("", err)
				return false
			}
			offset, err := currentFile.Seek(0, io.SeekCurrent)
			if err != nil {
				yield("", err)
				return false
			}
			truncated := info.Size() < offset
			if !truncated && len(mark) > 0 {
				// The file may have been truncated and written again before
				// this read, ending up as long as before. Then the bytes
				// before the offset are not the ones read earlier.
				cur, err := readMark(currentFile)
				if err != nil {
					yield("", err)
					return false
				}
				truncated = !bytes.Equal(cur, mark)
			}
			if truncated {
				// Truncation detected: read again from the start.
				if _, err := currentFile.Seek(0, io.SeekStart); err != nil {
					yield("", err)
					return false
				}
			}

			// Read new complete lines
			return scan()
		}

		// Debounce rapid writes with a trailing read: an event inside the
		// window arms a timer so one read still happens once it elapses.
		const debounce = 10 * time.Millisecond
		var trailing *time.Timer
		var trailingC <-chan time.Time
		defer func() {
			if trailing != nil {
				trailing.Stop()
			}
		}()

		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-watcher.Events():
				if !ok {
					yield("", fsnotify.ErrEventOverflow)
					return
				}
				if event.Has(fsnotify.Write) {
					if wait := debounce - time.Since(lastWrite); wait > 0 {
						if trailing == nil {
							trailing = time.NewTimer(wait)
						} else if trailingC == nil {
							trailing.Reset(wait)
						}
						trailingC = trailing.C
					} else {
						trailingC = nil
						if trailing != nil {
							trailing.Stop()
						}
						if !readNew() {
							return
						}
					}
				}
				if event.Has(fsnotify.Rename|fsnotify.Remove) ||
					(event.Has(fsnotify.Chmod) && pathReplaced(absPath, currentFile)) {
					// Handle log rotation. First drain whatever was written to
					// the old handle before the rename, then wait for the new
					// file to appear and re-open it.
					if !drain(currentFile) {
						_ = currentFile.Close()
						return
					}
					_ = currentFile.Close()
					newFile, err := openAfterRotation(ctx, absPath)
					if err != nil {
						if ctx.Err() == nil {
							yield("", err)
						}
						return
					}
					currentFile = newFile

					// Start reading from beginning of new file (don't seek to end!)
					// The new file may already contain log entries we need to process
					if _, err := currentFile.Stat(); err != nil {
						yield("", err)
						return
					}

					err = watcher.Add(absPath)
					if err != nil {
						yield("", err)
						return
					}

					// Read any content already in the new file. Done after
					// watcher.Add: data written between open and Add produces
					// no event, so it must be picked up here.
					if !scan() {
						return
					}
				}
			case <-trailingC:
				trailingC = nil
				if !readNew() {
					return
				}
			case err, ok := <-watcher.Errors():
				if !ok {
					return
				}
				yield("", err)
				return
			}
		}
	}
}

// pathReplaced reports whether path no longer refers to the open file f. On
// Linux, removing a file that is still open only produces a Chmod event (the
// link count changed); Remove follows once the last descriptor is closed.
// Errors other than the path not existing are not treated as rotation.
func pathReplaced(path string, f tailFile) bool {
	pi, err := os.Stat(path)
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return !os.SameFile(pi, fi)
}

// markSize is how many bytes before the read offset readMark keeps.
const markSize = 64

// readMark returns up to markSize bytes ending at the current offset of f and
// leaves the offset unchanged.
func readMark(f tailFile) ([]byte, error) {
	off, err := f.Seek(0, io.SeekCurrent)
	if err != nil || off == 0 {
		return nil, err
	}
	size := min(off, markSize)
	if _, err := f.Seek(off-size, io.SeekStart); err != nil {
		return nil, err
	}
	buf := make([]byte, size)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, err
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return nil, err
	}
	return buf[:n], nil
}

// openAfterRotation opens path after a rotation event. Rotation is commonly
// rename-then-create, so the path may be missing for a short while: on
// fs.ErrNotExist it retries with a context-aware exponential backoff until the
// file appears or ctx is done (then ctx.Err() is returned). Any other open
// error is returned immediately.
func openAfterRotation(ctx context.Context, path string) (tailFile, error) {
	delay := 10 * time.Millisecond
	const maxDelay = 250 * time.Millisecond
	for {
		f, err := openFile(path)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
		delay = min(delay*2, maxDelay)
	}
}

// ctxReader makes a possibly blocking Read return when ctx is done. Each Read
// runs r.Read in a goroutine into a buffer the goroutine owns, so nothing
// writes to the caller's slice after Read has returned. When ctx ends first,
// Read returns ctx.Err() and the goroutine stays blocked in r.Read until the
// underlying reader produces data or is closed; the reader must not be used
// by the caller afterwards. Once ctx is done every Read fails.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
	buf []byte
}

type readResult struct {
	n   int
	err error
}

func newCtxReader(ctx context.Context, r io.Reader) *ctxReader {
	return &ctxReader{ctx: ctx, r: r}
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) == 0 {
		return 0, nil
	}
	if cap(c.buf) < len(p) {
		c.buf = make([]byte, len(p))
	}
	buf := c.buf[:len(p)]
	res := make(chan readResult, 1)
	go func() {
		n, err := c.r.Read(buf)
		res <- readResult{n, err}
	}()
	select {
	case rr := <-res:
		n := copy(p, buf[:rr.n])
		return n, rr.err
	case <-c.ctx.Done():
		// The goroutine keeps buf; never reuse it.
		c.buf = nil
		return 0, c.ctx.Err()
	}
}

// scanErr reports whether a scanner error should be yielded: io.EOF and the
// error caused by ctx being done end the iteration silently.
func scanErr(ctx context.Context, err error) bool {
	return err != nil && err != io.EOF && ctx.Err() == nil
}

// TailReader tails lines from an io.Reader and returns an iterator over lines.
// If the reader implements io.ReadSeeker, it seeks to read the last n lines efficiently.
// Otherwise, it buffers lines in memory. The parameter n specifies the number of most
// recent lines to send initially (default 10).
//
// If n = -1, no initial lines are sent. For an io.ReadSeeker, TailReader seeks
// to the end and yields only data that becomes readable after that point,
// matching TailFile. A plain io.Reader cannot be seeked, so nothing is skipped:
// every line it produces is streamed.
//
// A reader that blocks (a pipe, socket or stdin) does not delay cancellation:
// the iteration ends as soon as ctx is done, without yielding an error. The
// read in progress cannot be interrupted, so it remains blocked in the
// reader's Read until that returns; close the reader to release it, and do
// not read from it concurrently after TailReader has returned. For a
// non-seekable reader with n >= 0 the lines are only yielded once the reader
// reaches EOF, as before.
func TailReader(ctx context.Context, r io.Reader, n int) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		if n == 0 {
			n = 10 // Default to 10 lines
		}

		// Check if the reader is an io.ReadSeeker
		if rs, ok := r.(io.ReadSeeker); ok {
			var lines []string
			if n >= 0 {
				var err error
				lines, err = readLastLines(rs, n)
				if err != nil {
					yield("", err)
					return
				}
			} else if _, err := rs.Seek(0, io.SeekEnd); err != nil {
				// n = -1: skip existing content, stream only what follows.
				yield("", err)
				return
			}

			// Yield initial lines
			for _, line := range lines {
				if !yield(line, nil) {
					return
				}
				select {
				case <-ctx.Done():
					return
				default:
				}
			}

			// Stream new lines
			scanner, cleanup := newScannerWithPooledBuffer(newCtxReader(ctx, rs))
			defer cleanup()
			for scanner.Scan() {
				if !yield(scanner.Text(), nil) {
					return
				}
				select {
				case <-ctx.Done():
					return
				default:
				}
			}
			if err := scanner.Err(); scanErr(ctx, err) {
				yield("", err)
			}
			return
		}

		// Handle non-seekable io.Reader
		scanner, cleanup := newScannerWithPooledBuffer(newCtxReader(ctx, r))
		defer cleanup()
		var lines []string
		if n >= 0 {
			// Buffer last n lines in memory
			lines = slices.Grow(lines, min(n, 1024)) // capped: n is the caller's request, not the input size
			for scanner.Scan() {
				lines = append(lines, scanner.Text())
				if len(lines) > n {
					lines = lines[1:]
				}
			}
			if err := scanner.Err(); scanErr(ctx, err) {
				yield("", err)
				return
			}
			if ctx.Err() != nil {
				return
			}
			// Yield initial lines
			for _, line := range lines {
				if !yield(line, nil) {
					return
				}
				select {
				case <-ctx.Done():
					return
				default:
				}
			}
		} else {
			// Stream new lines only (n = -1)
			for scanner.Scan() {
				if !yield(scanner.Text(), nil) {
					return
				}
				select {
				case <-ctx.Done():
					return
				default:
				}
			}
			if err := scanner.Err(); scanErr(ctx, err) {
				yield("", err)
			}
		}
	}
}

// TailLines returns an iterator that yields only the lines (no errors).
// Any error encountered will cause the iterator to stop.
func TailLines(ctx context.Context, filePath string, n int) iter.Seq[string] {
	return func(yield func(string) bool) {
		for line, err := range TailFile(ctx, filePath, n) {
			if err != nil {
				return // Stop on error
			}
			if !yield(line) {
				return
			}
		}
	}
}

// TailReaderLines returns an iterator that yields only the lines from a reader (no errors).
// Any error encountered will cause the iterator to stop.
func TailReaderLines(ctx context.Context, r io.Reader, n int) iter.Seq[string] {
	return func(yield func(string) bool) {
		for line, err := range TailReader(ctx, r, n) {
			if err != nil {
				return // Stop on error
			}
			if !yield(line) {
				return
			}
		}
	}
}

// ReadLastLines returns an iterator over the last n lines of a ReadSeeker.
// This is a pure iterator version without context cancellation.
// If n <= 0 no lines are yielded.
func ReadLastLines(rs io.ReadSeeker, n int) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		lines, err := readLastLines(rs, n)
		if err != nil {
			yield("", err)
			return
		}
		for _, line := range lines {
			if !yield(line, nil) {
				return
			}
		}
	}
}

// readLastLines reads the last n lines from an io.ReadSeeker. It seeks to the end
// and scans backward to collect lines, restoring the seeker to the end afterward.
// It assumes the seeker is positioned arbitrarily.
//
// An unterminated last line counts as a line: the reader is finite.
func readLastLines(rs io.ReadSeeker, n int) ([]string, error) {
	if n <= 0 {
		return nil, nil
	}
	// Seek to end to get file size
	endPos, err := rs.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, err
	}
	return readLastLinesBefore(rs, n, endPos)
}

// readLastTerminatedLines is readLastLines for a file that may still be
// written to: a final line without its newline may be incomplete, so it is not
// returned and the offset is left at its start (like scanTerminated), for it to
// be read complete once terminated.
func readLastTerminatedLines(rs io.ReadSeeker, n int) ([]string, error) {
	endPos, err := rs.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, err
	}
	end := endPos
	buf := make([]byte, 4096)
	for pos := endPos; pos > 0; {
		size := min(int64(len(buf)), pos)
		pos -= size
		if _, err := rs.Seek(pos, io.SeekStart); err != nil {
			return nil, err
		}
		nRead, err := io.ReadFull(rs, buf[:size])
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return nil, err
		}
		if i := bytes.LastIndexByte(buf[:nRead], '\n'); i >= 0 {
			end = pos + int64(i) + 1
			break
		}
		end = pos
	}
	if n <= 0 {
		_, err = rs.Seek(end, io.SeekStart)
		return nil, err
	}
	return readLastLinesBefore(rs, n, end)
}

// readLastLinesBefore reads the last n lines of the first endPos bytes and
// leaves the offset at endPos.
func readLastLinesBefore(rs io.ReadSeeker, n int, endPos int64) ([]string, error) {
	var err error
	if endPos == 0 {
		_, err = rs.Seek(0, io.SeekStart)
		return nil, err // Empty
	}

	var lines []string
	buf := make([]byte, 4096) // 4KB buffer for reading backward
	pos := endPos
	// pending holds the pieces of the partial line at the start of the text
	// read so far, in the order read (latest in the file first). Each byte is
	// copied once, so a file without newlines is read in linear time.
	var pending [][]byte
	join := func(head []byte) string {
		var sb strings.Builder
		size := len(head)
		for _, p := range pending {
			size += len(p)
		}
		sb.Grow(size)
		sb.Write(head)
		for i := len(pending) - 1; i >= 0; i-- {
			sb.Write(pending[i])
		}
		pending = nil
		return strings.TrimSuffix(sb.String(), "\r")
	}
	first := true

	for pos > 0 && len(lines) < n {
		readSize := min(int64(len(buf)), pos)
		pos -= readSize

		if _, err := rs.Seek(pos, io.SeekStart); err != nil {
			return nil, err
		}
		nRead, err := io.ReadFull(rs, buf[:readSize])
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return nil, err
		}

		data := buf[:nRead]
		if first {
			// A final "\n" terminates the last line; it is not an extra empty line.
			data = bytes.TrimSuffix(data, []byte("\n"))
			first = false
		}
		for len(lines) < n {
			i := bytes.LastIndexByte(data, '\n')
			if i < 0 {
				break
			}
			lines = append(lines, join(data[i+1:]))
			data = data[:i]
		}
		if len(lines) < n {
			pending = append(pending, bytes.Clone(data))
		}
	}

	// Start of file reached: what is left is the first line.
	if pos == 0 && len(lines) < n {
		lines = append(lines, join(nil))
	}
	// lines were collected newest-first.
	slices.Reverse(lines)

	// Seek back to end
	_, err = rs.Seek(endPos, io.SeekStart)
	if err != nil {
		return nil, err
	}

	return lines, nil
}
