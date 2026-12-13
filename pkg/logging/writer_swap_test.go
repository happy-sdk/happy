// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022-2025 The Happy SDK Authors

package logging

import (
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

type closableWriter struct {
	closed atomic.Bool
	closes atomic.Int32
}

func (c *closableWriter) Write(p []byte) (int, error) {
	if c.closed.Load() {
		return 0, errors.New("write on closed writer")
	}
	return len(p), nil
}

func (c *closableWriter) Close() error {
	c.closes.Add(1)
	c.closed.Store(true)
	return nil
}

func TestWriterSwapConcurrentWrites(t *testing.T) {
	w := NewWriter(&closableWriter{})
	var (
		fails atomic.Int64
		stop  atomic.Bool
		wg    sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for !stop.Load() {
			if _, err := w.Write([]byte("x")); err != nil {
				fails.Add(1)
			}
		}
	}()
	for range 20000 {
		if !testutils.NoError(t, w.Swap(&closableWriter{})) {
			break
		}
	}
	stop.Store(true)
	wg.Wait()
	testutils.Equal(t, int64(0), fails.Load(), "writes lost during Swap")
}

func TestWriterSwapConcurrentSwaps(t *testing.T) {
	first := &closableWriter{}
	w := NewWriter(first)
	var (
		mu  sync.Mutex
		all = []*closableWriter{first}
		wg  sync.WaitGroup
	)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 500 {
				n := &closableWriter{}
				mu.Lock()
				all = append(all, n)
				mu.Unlock()
				_ = w.Swap(n)
			}
		}()
	}
	wg.Wait()
	cur := w.Get()
	for _, c := range all {
		want := int32(1)
		if io.Writer(c) == cur {
			want = 0
		}
		testutils.Equal(t, want, c.closes.Load(), "close count")
	}
}
