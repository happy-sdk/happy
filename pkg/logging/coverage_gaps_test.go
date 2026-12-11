// SPDX-License-Identifier: Apache-2.0
// Copyright © 2018-2025 The Happy SDK Authors

package logging

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestBufferedAdapterRecordHandleDropPolicyIncrementsDropped(t *testing.T) {
	b := NewBufferedAdapter[Adapter](&DefaultAdapter{}, AdapterConfig{BufferSize: 2, Policy: AdapterPolicyDrop}, nil)
	// keep the worker from starting so the buffer cannot drain
	b.workerStart.Do(func() {})

	rec := Record{Ctx: context.Background(), Record: slog.NewRecord(time.Now(), slog.LevelInfo, "m", 0)}
	for range 2 {
		if !testutils.NoError(t, b.RecordHandle(rec)) {
			return
		}
	}
	testutils.Equal(t, int64(0), b.Dropped())
	testutils.ErrorIs(t, b.RecordHandle(rec), ErrAdapterBufferFull)
	testutils.Equal(t, int64(1), b.Dropped())
	testutils.Equal(t, 2, b.records.Len())
	testutils.NoError(t, b.Err(), "a drop is counted, not sticky")
}

type batchRecorder struct {
	slog.Handler
	got [][]Record
	err error
}

func (r *batchRecorder) BatchHandle(records []Record) error {
	r.got = append(r.got, records)
	return r.err
}

func TestDefaultAdapterBatchHandle(t *testing.T) {
	mk := func(msg string) Record {
		return Record{Ctx: context.Background(), Record: slog.NewRecord(time.Now(), slog.LevelInfo, msg, 0)}
	}

	// wrapped handler without batch support: no-op
	testutils.NoError(t, (&DefaultAdapter{Handler: slog.NewTextHandler(NewBuffer(), nil)}).BatchHandle([]Record{mk("x")}))

	rec := &batchRecorder{}
	d := &DefaultAdapter{Handler: rec}
	if !testutils.NoError(t, d.BatchHandle([]Record{mk("a"), mk("b"), mk("c")})) {
		return
	}
	if !testutils.Len(t, rec.got, 1) || !testutils.Len(t, rec.got[0], 3) {
		return
	}
	for i, want := range []string{"a", "b", "c"} {
		testutils.Equal(t, want, rec.got[0][i].Record.Message)
	}

	boom := errors.New("boom")
	rec.err = boom
	testutils.ErrorIs(t, d.BatchHandle([]Record{mk("d")}), boom)
}

func TestLoggerLevel(t *testing.T) {
	for _, lvl := range []Level{LevelDebug, LevelInfo, LevelWarn, LevelError} {
		config := DefaultConfig()
		config.Level = lvl
		config.SetSlogOutput = false
		l := New(config, NewTextAdapter(NewBuffer()))
		testutils.Equal(t, lvl, l.Level())
		testutils.NoError(t, l.Dispose())
	}
}

func TestReplaceAttrLevelAndTime(t *testing.T) {
	// level
	a := ReplaceAttrLevel(nil, slog.Any(slog.LevelKey, LevelWarn.Level()))
	testutils.Equal(t, LevelWarn.String(), a.Value.String())
	a = ReplaceAttrLevel(nil, slog.Any(slog.LevelKey, LevelSuccess.Level()))
	testutils.Equal(t, LevelSuccess.String(), a.Value.String())

	// time
	ts := time.Date(2025, 9, 6, 23, 30, 0, 0, time.UTC)
	loc := time.FixedZone("p2", 2*3600)
	a = ReplaceAttrTime(loc, "2006-01-02 15:04")(nil, slog.Time(slog.TimeKey, ts))
	testutils.Equal(t, "2025-09-07 01:30", a.Value.String())
	// empty format removes the attribute
	a = ReplaceAttrTime(loc, "")(nil, slog.Time(slog.TimeKey, ts))
	testutils.Equal(t, "", a.Key)
	// other attributes are untouched
	o := slog.String("k", "v")
	testutils.Equal(t, o.String(), ReplaceAttrTime(loc, "15:04")(nil, o).String())
	testutils.Equal(t, o.String(), ReplaceAttrLevel(nil, o).String())
}
