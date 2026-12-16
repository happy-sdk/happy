// SPDX-License-Identifier: Apache-2.0
// Copyright © 2018-2025 The Happy SDK Authors

package logging

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// QueueLogger is a lightweight, slog-compatible logger that queues log records in a
// ring buffer with a Block policy, ensuring no logs are lost. It collects records without
// writing them until drained into a configured Logger with Logger.Consume. It can be set as
// slog.Default and reused after consumption.
//
// Usage:
//
//	queue := NewQueueLogger(1024) // ~0.7 MiB for 1024 records
//	queue.Info("early log", "key", "value")
//	config := DefaultConfig()
//	logger := New(config, NewBufferedTextAdapter(os.Stdout, nil))
//	logger.Consume(queue) // Drain queued records to logger
//	defer logger.Dispose()
type QueueLogger struct {
	*slog.Logger
	adapter *BufferedAdapter[*queueAdapter]
	queue   *queueAdapter
}

// NewQueueLogger creates a QueueLogger with the given buffer size (~0.7 MiB for 1024).
// The Block policy ensures no records are lost. Size must be a power of two.
func NewQueueLogger(size int) *QueueLogger {
	config := AdapterConfig{
		BufferSize:    normalizeBufferSize(size),
		Policy:        AdapterPolicyBlock,
		BatchSize:     512,
		FlushInterval: 0,
		FlushTimeout:  DefaultAdapterFlushTimeout,
		MaxRetries:    DefaultAdapterMaxRetries,
		RetryTimeout:  DefaultAdapterRetryTimeout,
	}
	queue := &queueAdapter{
		buf: []Record{},
	}
	adapter := NewBufferedAdapter(queue, config, nil)
	ql := &QueueLogger{
		Logger:  slog.New(newQueueHandler(adapter)),
		adapter: adapter,
		queue:   queue,
	}
	return ql
}

// Consume moves all records queued in queue into ql, leaving queue empty.
// Consuming a queue into itself, or consuming an already drained queue,
// is a no-op that returns 0.
// It returns the number of records consumed and any error encountered.
func (ql *QueueLogger) Consume(queue *QueueLogger) (int, error) {
	if ql.queue.disposed.Load() {
		return 0, fmt.Errorf("%w: QueueLogger disposed", ErrAdapter)
	}
	if queue == ql {
		return 0, nil
	}

	if queue.queue.disposed.Load() {
		return 0, fmt.Errorf("%w: QueueLogger disposed", ErrAdapter)
	}

	if err := ql.adapter.Flush(); err != nil {
		return 0, err
	}
	// Records flushes and takes the source buffer; no two queue locks are held at once.
	records := queue.Records()

	ql.queue.mu.Lock()
	ql.queue.buf = append(ql.queue.buf, records...)
	ql.queue.mu.Unlock()

	return len(records), nil
}

// LogDepth logs a message with additional context at a given depth.
// The depth is the number of stack frames to ascend when logging the message.
// It is useful only when AddSource is enabled.
func (ql *QueueLogger) LogDepth(depth int, lvl Level, msg string, attrs ...slog.Attr) error {
	if ql.queue.disposed.Load() {
		return fmt.Errorf("%w: QueueLogger disposed", ErrAdapter)
	}

	var pcs [1]uintptr
	runtime.Callers(depth+2, pcs[:])
	r := slog.NewRecord(time.Now(), slog.Level(lvl), msg, pcs[0])
	r.AddAttrs(attrs...)
	return ql.Handler().Handle(context.Background(), r)
}

// Records flushes and returns all queued records, leaving the queue empty.
// It returns nil once the QueueLogger is disposed.
func (ql *QueueLogger) Records() []Record {
	if ql.queue.disposed.Load() {
		return nil
	}
	_ = ql.adapter.Flush()
	ql.queue.mu.Lock()
	defer ql.queue.mu.Unlock()

	records := ql.queue.buf
	ql.queue.buf = nil
	return records
}

func (ql *QueueLogger) Dispose() error {
	if ql.queue.disposed.Swap(true) {
		return nil
	}
	// adapter and Logger are never reassigned: concurrent readers use them
	// without locking, and the disposed flag makes them inert.
	_ = ql.adapter.Dispose()
	ql.queue.mu.Lock()
	ql.queue.buf = nil
	ql.queue.mu.Unlock()
	return nil
}

type queueAdapter struct {
	mu       sync.RWMutex
	buf      []Record
	disposed atomic.Bool
}

// Enabled return always true unless Disposed.
func (qa *queueAdapter) Enabled(ctx context.Context, level slog.Level) bool {
	return !qa.disposed.Load()
}

func (qa *queueAdapter) Handle(ctx context.Context, record slog.Record) error {
	if qa.disposed.Load() {
		return fmt.Errorf("%w: QueueLogger disposed", ErrAdapter)
	}
	qa.mu.Lock()
	defer qa.mu.Unlock()
	rec := Record{Ctx: ctx, Record: record}
	qa.buf = append(qa.buf, rec)
	return nil
}

func (qa *queueAdapter) HandlerBatch(records []Record) error {
	qa.mu.Lock()
	defer qa.mu.Unlock()
	qa.buf = append(qa.buf, records...)
	return nil
}

// WithAttrs returns a handler that adds attrs to every record before queueing.
func (qa *queueAdapter) WithAttrs(attrs []slog.Attr) slog.Handler {
	return newQueueHandler(qa).WithAttrs(attrs)
}

// WithGroup returns a handler that qualifies record attrs with group name.
func (qa *queueAdapter) WithGroup(name string) slog.Handler {
	return newQueueHandler(qa).WithGroup(name)
}

// queueFrame holds the attrs added via WithAttrs at a given group level.
// The first frame is the root (no group); each WithGroup opens a new frame.
type queueFrame struct {
	group string
	attrs []slog.Attr
}

// queueHandler applies With attrs and groups to records before they are
// passed to the underlying handler, so the data is retained in queued records.
type queueHandler struct {
	next   slog.Handler
	frames []queueFrame
}

func newQueueHandler(next slog.Handler) *queueHandler {
	return &queueHandler{next: next, frames: []queueFrame{{}}}
}

func (h *queueHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *queueHandler) Handle(ctx context.Context, r slog.Record) error {
	if len(h.frames) == 1 && len(h.frames[0].attrs) == 0 {
		return h.next.Handle(ctx, r)
	}
	cur := make([]slog.Attr, 0, r.NumAttrs())
	r.Attrs(func(a slog.Attr) bool {
		cur = append(cur, a)
		return true
	})
	for i := len(h.frames) - 1; i >= 0; i-- {
		f := h.frames[i]
		items := make([]slog.Attr, 0, len(f.attrs)+len(cur))
		items = append(items, f.attrs...)
		items = append(items, cur...)
		if i > 0 {
			if len(items) == 0 {
				cur = nil
				continue
			}
			args := make([]any, len(items))
			for j, a := range items {
				args[j] = a
			}
			cur = []slog.Attr{slog.Group(f.group, args...)}
		} else {
			cur = items
		}
	}
	nr := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	nr.AddAttrs(cur...)
	return h.next.Handle(ctx, nr)
}

func (h *queueHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	nh := h.clone()
	last := &nh.frames[len(nh.frames)-1]
	last.attrs = append(last.attrs, attrs...)
	return nh
}

func (h *queueHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	nh := h.clone()
	nh.frames = append(nh.frames, queueFrame{group: name})
	return nh
}

func (h *queueHandler) clone() *queueHandler {
	nh := &queueHandler{next: h.next, frames: make([]queueFrame, len(h.frames))}
	for i, f := range h.frames {
		nh.frames[i] = queueFrame{group: f.group, attrs: append([]slog.Attr(nil), f.attrs...)}
	}
	return nh
}
