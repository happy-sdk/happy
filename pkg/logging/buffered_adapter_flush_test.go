// SPDX-License-Identifier: Apache-2.0

package logging

import (
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

type slowWriter struct{ delay time.Duration }

func (s slowWriter) Write(p []byte) (int, error) {
	time.Sleep(s.delay)
	return len(p), nil
}

func disposeWithin(t *testing.T, l *Logger, d time.Duration) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		_ = l.Dispose()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatal("Dispose did not return in bounded time")
	}
}

func TestBufferedAdapterFlushTimeoutDoesNotWedgeWorker(t *testing.T) {
	c := DefaultConfig()
	c.SetSlogOutput = false
	c.Adapter.FlushTimeout = 50 * time.Millisecond
	l := New(c, NewBufferedTextAdapter(slowWriter{delay: 300 * time.Millisecond}, nil))

	l.Info("x")
	testutils.Assert(t, l.Flush() != nil, "expected flush timeout error")
	disposeWithin(t, l, 5*time.Second)
}

func TestBufferedAdapterZeroFlushTimeoutUsesDefault(t *testing.T) {
	c := DefaultConfig()
	c.SetSlogOutput = false
	c.Adapter.FlushTimeout = 0
	l := New(c, NewBufferedTextAdapter(slowWriter{delay: 20 * time.Millisecond}, nil))

	l.Info("x")
	if !testutils.NoError(t, l.Flush()) {
		return
	}
	disposeWithin(t, l, 5*time.Second)
}
