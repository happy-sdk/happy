// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package tail

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// blockingSeeker is a seekable reader whose Read blocks until closed.
type blockingSeeker struct {
	strings.Reader
	release chan struct{}
}

func (b *blockingSeeker) Read(p []byte) (int, error) {
	<-b.release
	return 0, io.EOF
}

func TestTailReaderCancelWhileBlocked(t *testing.T) {
	for _, n := range []int{-1, 0, 3} {
		t.Run("", func(t *testing.T) {
			pr, pw := io.Pipe()
			defer func() { _ = pw.Close() }()
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan []string, 1)
			go func() {
				var got []string
				for line, err := range TailReader(ctx, pr, n) {
					if err != nil {
						got = append(got, "ERR:"+err.Error())
						continue
					}
					got = append(got, line)
				}
				done <- got
			}()
			cancel()
			select {
			case got := <-done:
				testutils.Equal(t, 0, len(got), "no values after cancel: %v", got)
			case <-time.After(10 * time.Second):
				t.Fatal("TailReader did not return after ctx cancel")
			}
		})
	}
}

func TestTailReaderLinesCancelWhileBlocked(t *testing.T) {
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range TailReaderLines(ctx, pr, -1) {
		}
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("TailReaderLines did not return after ctx cancel")
	}
}

func TestTailReaderCancelAfterLines(t *testing.T) {
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	lines := make(chan string)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for line := range TailReaderLines(ctx, pr, -1) {
			lines <- line
		}
	}()
	go func() { _, _ = pw.Write([]byte("a\nb\n")) }()
	testutils.Equal(t, "a", <-lines)
	testutils.Equal(t, "b", <-lines)
	cancel() // reader now blocks with no data
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("did not return after cancel while blocked")
	}
}

func TestTailReaderSeekerCancelWhileBlocked(t *testing.T) {
	r := &blockingSeeker{release: make(chan struct{})}
	defer close(r.release)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, _ = range TailReader(ctx, r, -1) {
		}
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("did not return after cancel on blocking ReadSeeker")
	}
}
