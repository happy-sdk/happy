// SPDX-License-Identifier: Apache-2.0
// Copyright © 2018-2025 The Happy SDK Authors

package logging_test

import (
	"io"
	"sync"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging"
)

func TestLoggerDisposeConcurrentWithUse(t *testing.T) {
	l := logging.New(logging.DefaultConfig(), logging.NewTextAdapter(io.Discard))

	var wg sync.WaitGroup
	start := make(chan struct{})
	run := func(fn func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for range 200 {
				fn()
			}
		}()
	}
	run(func() { l.Info("x") })
	run(func() { l.With("k", "v").Info("x") })
	run(func() { l.SetLevel(logging.LevelInfo) })
	run(func() { _ = l.Flush() })
	for range 4 {
		run(func() { testutils.NoError(t, l.Dispose()) })
	}
	close(start)
	wg.Wait()
}

func TestLoggerAfterDispose(t *testing.T) {
	l := logging.New(logging.DefaultConfig(), logging.NewTextAdapter(io.Discard))
	if !testutils.NoError(t, l.Dispose()) {
		return
	}
	l.Info("ignored")
	l.With("k", "v").Info("ignored")
	l.SetLevel(logging.LevelDebug)
	testutils.ErrorIs(t, l.Flush(), logging.ErrLoggerDisposed)
	testutils.NoError(t, l.Dispose(), "second Dispose")
}
