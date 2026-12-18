// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package tail

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// memFile is an in-memory tailFile.
type memFile struct{ *bytes.Reader }

func (memFile) Stat() (os.FileInfo, error) { return nil, errors.New("no stat") }
func (memFile) Close() error               { return nil }

func newFlaky(content string) *flakyFile {
	return &flakyFile{f: memFile{bytes.NewReader([]byte(content))}}
}

func offsetOf(t *testing.T, s io.Seeker) int64 {
	t.Helper()
	off, err := s.Seek(0, io.SeekCurrent)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return off
}

func TestReadLastTerminatedLinesErrors(t *testing.T) {
	content := "a\nb\nc\n"
	tests := []struct {
		name string
		n    int
		rs   io.ReadSeeker
	}{
		{"seek end", 2, &seekFailsAfter{Reader: bytes.NewReader([]byte(content)), failAfter: 0}},
		{"seek in loop", 2, &seekFailsAfter{Reader: bytes.NewReader([]byte(content)), failAfter: 1}},
		{"read in loop", 2, &readFailsAfter{Reader: bytes.NewReader([]byte(content)), failAfter: 0}},
		{"seek to end of last line, n=0", 0, &seekFailsAfter{Reader: bytes.NewReader([]byte(content)), failAfter: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, err := readLastTerminatedLines(tt.rs, tt.n)
			testutils.Error(t, err)
			testutils.Equal(t, 0, len(lines), "no lines on error")
		})
	}
}

func TestReadLastTerminatedLinesOffsets(t *testing.T) {
	tests := []struct {
		name    string
		content string
		n       int
		want    []string
		offset  int64
	}{
		{"n=0 leaves offset after last newline", "a\nb\npart", 0, nil, 4},
		{"n=-1 leaves offset after last newline", "a\nb\npart", -1, nil, 4},
		{"n=0 without newline rewinds to start", "partial", 0, nil, 0},
		{"unterminated tail excluded", "a\nb\npart", 1, []string{"b"}, 4},
		{"large unterminated file", strings.Repeat("x", 9000), 0, nil, 0},
		{"large unterminated tail", "a\n" + strings.Repeat("x", 9000), 1, []string{"a"}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := bytes.NewReader([]byte(tt.content))
			lines, err := readLastTerminatedLines(r, tt.n)
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, len(tt.want), len(lines))
			for i := range tt.want {
				if i < len(lines) {
					testutils.Equal(t, tt.want[i], lines[i])
				}
			}
			testutils.Equal(t, tt.offset, offsetOf(t, r))
		})
	}
}

func TestReadMarkErrors(t *testing.T) {
	tests := []struct {
		name string
		mod  func(f *flakyFile)
	}{
		{"seek current", func(f *flakyFile) { f.failSeekAt = 1 }},
		{"seek to mark start", func(f *flakyFile) { f.failSeekAt = 2 }},
		{"read", func(f *flakyFile) { f.failReadAt = 1 }},
		{"restore offset", func(f *flakyFile) { f.failSeekAt = 3 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFlaky("hello\nworld\n")
			if _, err := f.f.Seek(8, io.SeekStart); !testutils.NoError(t, err) {
				return
			}
			tt.mod(f)
			mark, err := readMark(f)
			testutils.Error(t, err)
			testutils.Equal(t, 0, len(mark), "no mark on error")
		})
	}
}

func TestReadMarkKeepsOffset(t *testing.T) {
	f := newFlaky("hello\nworld\n")
	if _, err := f.Seek(8, io.SeekStart); !testutils.NoError(t, err) {
		return
	}
	mark, err := readMark(f)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "hello\nwo", string(mark))
	testutils.Equal(t, int64(8), offsetOf(t, f))

	// At offset 0 there is nothing before it.
	if _, err := f.Seek(0, io.SeekStart); !testutils.NoError(t, err) {
		return
	}
	mark, err = readMark(f)
	testutils.NoError(t, err)
	testutils.Equal(t, 0, len(mark))
	testutils.Equal(t, int64(0), offsetOf(t, f))
}

func TestScanTerminatedRewindSeekFails(t *testing.T) {
	f := newFlaky("a\nb\npart")
	f.failSeekAt = 1 // the rewind of the unterminated tail
	var got []string
	var errs []error
	ok := scanTerminated(context.Background(), f, false, func(s string, err error) bool {
		if err != nil {
			errs = append(errs, err)
			return true
		}
		got = append(got, s)
		return true
	})
	testutils.Assert(t, !ok, "scanTerminated must report stop")
	testutils.Equal(t, "a,b", strings.Join(got, ","))
	if testutils.Equal(t, 1, len(errs)) {
		testutils.Equal(t, "seek failure", errs[0].Error())
	}
}

func TestScanTerminatedRewindsUnterminatedTail(t *testing.T) {
	f := newFlaky("a\npart")
	var got []string
	ok := scanTerminated(context.Background(), f, false, func(s string, err error) bool {
		got = append(got, s)
		return true
	})
	testutils.Assert(t, ok)
	testutils.Equal(t, "a", strings.Join(got, ","))
	testutils.Equal(t, int64(2), offsetOf(t, f))
}

func TestCtxReaderZeroLengthRead(t *testing.T) {
	cr := &ctxReader{ctx: context.Background(), r: strings.NewReader("data")}
	n, err := cr.Read(nil)
	testutils.NoError(t, err)
	testutils.Equal(t, 0, n)
	n, err = cr.Read([]byte{})
	testutils.NoError(t, err)
	testutils.Equal(t, 0, n)
	// Nothing was consumed.
	p := make([]byte, 4)
	n, err = cr.Read(p)
	testutils.NoError(t, err)
	testutils.Equal(t, "data", string(p[:n]))
}

func TestCtxReaderCancelledBeforeRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cr := &ctxReader{ctx: ctx, r: strings.NewReader("data")}
	for _, p := range [][]byte{make([]byte, 4), nil} {
		n, err := cr.Read(p)
		testutils.Equal(t, 0, n)
		testutils.ErrorIs(t, err, context.Canceled)
	}
}

func TestCtxReaderCancelledDuringRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	b := &blockingSeeker{release: make(chan struct{})}
	defer close(b.release)
	cr := &ctxReader{ctx: ctx, r: b}
	time.AfterFunc(10*time.Millisecond, cancel)
	n, err := cr.Read(make([]byte, 4))
	testutils.Equal(t, 0, n)
	testutils.ErrorIs(t, err, context.Canceled)
	testutils.Assert(t, cr.buf == nil, "buffer owned by the blocked goroutine must be dropped")
}
