// SPDX-License-Identifier: Apache-2.0
// Copyright © 2018-2025 The Happy SDK Authors

package logging

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging/internal"
)

// orderAdapter records the order in which records reach it.
type orderAdapter struct {
	seen []string
}

func (a *orderAdapter) Enabled(context.Context, slog.Level) bool { return true }
func (a *orderAdapter) WithAttrs([]slog.Attr) slog.Handler       { return a }
func (a *orderAdapter) WithGroup(string) slog.Handler            { return a }
func (a *orderAdapter) Handle(_ context.Context, r slog.Record) error {
	a.seen = append(a.seen, r.Message)
	return nil
}
func (a *orderAdapter) HTTP(_ context.Context, _ string, _ int, path string, _ slog.Record) error {
	a.seen = append(a.seen, "http:"+path)
	return nil
}

// batchOrderAdapter additionally implements batch handling.
type batchOrderAdapter struct {
	orderAdapter
	batches int
}

func (a *batchOrderAdapter) BatchHandle(records []Record) error {
	a.batches++
	for _, r := range records {
		a.seen = append(a.seen, r.Record.Message)
	}
	return nil
}

func orderTestRecords() []Record {
	std := func(msg string) Record { return Record{Ctx: context.Background(), Record: slog.Record{Message: msg}} }
	h := func(path string) Record {
		return Record{Ctx: context.Background(), isHTTP: true, http: &internal.HttpRecord{Method: "GET", Code: 200, Path: path}}
	}
	return []Record{std("info"), h("/a"), h("/b"), std("warn"), std("error"), h("/c")}
}

func TestBufferedAdapterProcessBatchKeepsArrivalOrder(t *testing.T) {
	want := []string{"info", "http:/a", "http:/b", "warn", "error", "http:/c"}

	t.Run("handle", func(t *testing.T) {
		a := &orderAdapter{}
		b := NewBufferedAdapter[Adapter](a, AdapterConfig{}, nil)
		recs := orderTestRecords()
		b.queueLen.Add(int64(len(recs)))
		b.processRecordsBatch(recs)
		testutils.Equal(t, strings.Join(want, ","), strings.Join(a.seen, ","))
		testutils.Equal(t, int64(0), b.queueLen.Load())
	})

	t.Run("batch handle", func(t *testing.T) {
		a := &batchOrderAdapter{}
		b := NewBufferedAdapter[Adapter](a, AdapterConfig{}, nil)
		recs := orderTestRecords()
		b.queueLen.Add(int64(len(recs)))
		b.processRecordsBatch(recs)
		testutils.Equal(t, strings.Join(want, ","), strings.Join(a.seen, ","))
		// std runs are flushed as batches: [info] [warn error]
		testutils.Equal(t, 2, a.batches)
	})
}
