// SPDX-License-Identifier: Apache-2.0
// Copyright © 2018-2025 The Happy SDK Authors

package internal

import (
	"log/slog"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestNewHttpRecord(t *testing.T) {
	ts := time.Date(2025, 9, 6, 12, 0, 0, 0, time.UTC)
	r := NewHttpRecord(ts, "POST", 201, "/items", "k", "v")

	testutils.Equal(t, ts, r.Time)
	testutils.Equal(t, "", r.Message)
	testutils.Equal(t, httpRecordLevel, r.Level)
	testutils.NotEqual(t, uintptr(0), r.PC)

	var (
		rec   HttpRecord
		found bool
		extra string
	)
	r.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case HttpRecordKey:
			rec, found = a.Value.Any().(HttpRecord)
		case "k":
			extra = a.Value.String()
		}
		return true
	})
	if !testutils.Assert(t, found, "http record attr missing") {
		return
	}
	testutils.Equal(t, "POST", rec.Method)
	testutils.Equal(t, 201, rec.Code)
	testutils.Equal(t, "/items", rec.Path)
	testutils.Equal(t, "v", extra)
	testutils.Equal(t, 2, r.NumAttrs())
}

func TestRingBufferCapIsFull(t *testing.T) {
	b := NewRingBuffer[int](5) // rounded up to 8
	testutils.Equal(t, 8, b.Cap())
	testutils.Assert(t, !b.IsFull())
	for i := range b.Cap() {
		testutils.Assert(t, !b.IsFull())
		b.Add(i)
	}
	testutils.Assert(t, b.IsFull())
	testutils.Equal(t, 8, b.Len())
	_, _ = b.Take()
	testutils.Assert(t, !b.IsFull())
}

func TestRingBufferTakePreallocatedBatch(t *testing.T) {
	b := NewRingBuffer[int](4)
	scratch := make([]int, 3)

	testutils.Len(t, b.TakePreallocatedBatch(scratch), 0)

	// advance head/tail so the next batch wraps around the end
	for i := range 3 {
		b.Add(i)
	}
	testutils.Len(t, b.TakePreallocatedBatch(scratch), 3)

	for i := 10; i < 14; i++ {
		b.Add(i)
	}
	got := b.TakePreallocatedBatch(scratch)
	if !testutils.Len(t, got, 3) {
		return
	}
	for i, want := range []int{10, 11, 12} {
		testutils.Equal(t, want, got[i])
	}
	testutils.Equal(t, 1, b.Len())
	got = b.TakePreallocatedBatch(scratch)
	if !testutils.Len(t, got, 1) {
		return
	}
	testutils.Equal(t, 13, got[0])
	testutils.Assert(t, b.Empty())
}

func TestRingBufferTakeBatchDrainWrap(t *testing.T) {
	b := NewRingBuffer[int](4)
	testutils.Equal(t, 0, len(b.TakeBatch(2)))
	testutils.Equal(t, 0, len(b.Drain()))
	for i := range 3 {
		b.Add(i)
	}
	b.TakeBatch(3)
	for i := 10; i < 14; i++ {
		b.Add(i)
	}
	got := b.TakeBatch(2) // wraps
	if !testutils.Len(t, got, 2) {
		return
	}
	testutils.Equal(t, 10, got[0])
	testutils.Equal(t, 11, got[1])
	b.Add(14)
	b.Add(15) // buffer now wraps again
	rest := b.Drain()
	if !testutils.Len(t, rest, 4) {
		return
	}
	for i, want := range []int{12, 13, 14, 15} {
		testutils.Equal(t, want, rest[i])
	}
	testutils.Assert(t, b.Empty())
}
