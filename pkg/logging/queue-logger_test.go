// SPDX-License-Identifier: Apache-2.0
// Copyright © 2018-2025 The Happy SDK Authors

package logging

import (
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func queueAttrs(r Record) []string {
	var out []string
	r.Record.Attrs(func(a slog.Attr) bool {
		out = append(out, a.String())
		return true
	})
	return out
}

func TestQueueLoggerWithAttrsAndGroup(t *testing.T) {
	q := NewQueueLogger(8)
	defer func() { _ = q.Dispose() }()

	q.With("a", 1).WithGroup("g").With("c", 3).Info("hello", "b", 2)
	q.Info("plain", "x", 1)

	recs := q.Records()
	if !testutils.Equal(t, 2, len(recs)) {
		return
	}
	testutils.Equal(t, "hello", recs[0].Record.Message)
	testutils.Equal(t, "[a=1 g=[c=3 b=2]]", "["+strings.Join(queueAttrs(recs[0]), " ")+"]")
	testutils.Equal(t, "[x=1]", "["+strings.Join(queueAttrs(recs[1]), " ")+"]")
}

func TestQueueLoggerWithAttrsConsumeOutput(t *testing.T) {
	q := NewQueueLogger(8)
	defer func() { _ = q.Dispose() }()
	q.With("a", 1).WithGroup("g").Info("hello", "b", 2)

	logger, _, buf := newDefaultTestLogger()
	defer func() { _ = logger.Dispose() }()
	n, err := logger.Consume(q)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 1, n)
	out := buf.String()
	testutils.Assert(t, strings.Contains(out, "a=1"), out)
	testutils.Assert(t, strings.Contains(out, "g.b=2"), out)
}

func TestQueueLoggerConsume(t *testing.T) {
	dst := NewQueueLogger(8)
	defer func() { _ = dst.Dispose() }()
	src := NewQueueLogger(8)
	defer func() { _ = src.Dispose() }()
	src.Info("one")
	src.Info("two")

	n, err := dst.Consume(src)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 2, n)
	testutils.Equal(t, 2, len(dst.Records()))

	disposed := NewQueueLogger(8)
	_ = disposed.Dispose()
	_, err = disposed.Consume(src)
	testutils.Assert(t, errors.Is(err, ErrAdapter))
}

func TestQueueLoggerLogDepth(t *testing.T) {
	q := NewQueueLogger(8)
	if !testutils.NoError(t, q.LogDepth(0, LevelInfo, "msg", slog.Int("k", 1))) {
		return
	}
	recs := q.Records()
	if !testutils.Equal(t, 1, len(recs)) {
		return
	}
	testutils.Equal(t, "msg", recs[0].Record.Message)
	testutils.Equal(t, "[k=1]", "["+strings.Join(queueAttrs(recs[0]), " ")+"]")
	testutils.Assert(t, recs[0].Record.PC != 0)

	_ = q.Dispose()
	testutils.Assert(t, errors.Is(q.LogDepth(0, LevelInfo, "x"), ErrAdapter))
}

func TestLoggerConsumeErrors(t *testing.T) {
	logger, _, _ := newDefaultTestLogger()
	defer func() { _ = logger.Dispose() }()

	q := NewQueueLogger(8)
	_ = q.Dispose()
	_, err := logger.Consume(q)
	testutils.Assert(t, errors.Is(err, ErrAdapter))

	q2 := NewQueueLogger(8)
	defer func() { _ = q2.Dispose() }()
	q2.Info("x")
	l2, _, _ := newDefaultTestLogger()
	_ = l2.Dispose()
	_, err = l2.Consume(q2)
	testutils.Assert(t, errors.Is(err, ErrLoggerDisposed))
}

func TestQueueLoggerConsumeDrainsSource(t *testing.T) {
	a := NewQueueLogger(8)
	defer func() { _ = a.Dispose() }()
	b := NewQueueLogger(8)
	defer func() { _ = b.Dispose() }()

	b.Info("x")

	n, err := a.Consume(b)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 1, n)

	n, err = a.Consume(b)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 0, n)

	testutils.Equal(t, 0, len(b.Records()))
	got := a.Records()
	if !testutils.Equal(t, 1, len(got)) {
		return
	}
	testutils.Equal(t, "x", got[0].Record.Message)
}

func TestQueueLoggerConsumeSelf(t *testing.T) {
	q := NewQueueLogger(8)
	defer func() { _ = q.Dispose() }()
	q.Info("x")

	n, err := q.Consume(q)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 0, n)
	testutils.Equal(t, 1, len(q.Records()))
}

func TestQueueLoggerRecordsAfterDispose(t *testing.T) {
	q := NewQueueLogger(8)
	q.Info("a")
	_ = q.Dispose()
	testutils.Assert(t, q.Records() == nil)
}

func TestQueueLoggerConsumeDisposedSource(t *testing.T) {
	a := NewQueueLogger(8)
	defer func() { _ = a.Dispose() }()
	b := NewQueueLogger(8)
	b.Info("x")
	_ = b.Dispose()

	n, err := a.Consume(b)
	testutils.Assert(t, errors.Is(err, ErrAdapter), "expected ErrAdapter, got %v", err)
	testutils.Equal(t, 0, n)
}

func TestQueueLoggerConcurrentRecordsDispose(t *testing.T) {
	q := NewQueueLogger(8)
	q.Info("a")
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); _ = q.Records() }()
	go func() { defer wg.Done(); q.Info("b") }()
	go func() { defer wg.Done(); _ = q.Dispose() }()
	wg.Wait()
	testutils.Assert(t, q.Records() == nil)
}
