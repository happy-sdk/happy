// Package a is an analysistest fixture for the happy_logging analyzer.
package a

import (
	"context"
	"happy/pkg/logging"
	"log/slog"
)

func _() {
	var l logging.Logger

	// Valid: alternating string key / value pairs.
	l.Info("msg", "k1", "v1", "k2", 2)

	// Valid: a slog.Attr in key position is self-contained.
	l.Info("msg", slog.String("k1", "v1"), "k2", 2)
	l.Error("msg", slog.String("k1", "v1"))
	l.Log(nil, slog.LevelInfo, "msg", slog.Int("k1", 1), "k2", "v2")

	// Invalid: a non-string, non-Attr key.
	l.Info("msg", 11, "k") // want `log/slog\.Logger\.Info arg "\\"k\\"" should be a string \(previous arg "11" cannot be a key\)`

	// Invalid: missing final value.
	l.Info("msg", "k1", "v1", "k2") // want `call to log/slog\.Logger\.Info missing a final value`

	// Invalid: a bad key followed by an orphaned value.
	l.Warn("msg", 11, "k", "v") // want `log/slog\.Logger\.Warn arg "\\"k\\"" should be a string \(previous arg "11" cannot be a key\)`

	// Valid: With takes alternating pairs too.
	_ = l.With("k1", "v1")

	// Methods declared by Logger itself.
	ctx := context.Background()
	l.Notice("msg", "k1", "v1", "k2", 2)
	l.Notice("msg", 11, "k") // want `happy/pkg/logging\.Logger\.Notice arg "\\"k\\"" should be a string \(previous arg "11" cannot be a key\)`
	l.Trace("msg", "k1")     // want `call to happy/pkg/logging\.Logger\.Trace missing a final value`
	l.NoticeContext(ctx, "msg", "k1", "v1")
	l.NoticeContext(ctx, "msg", 11, "k") // want `happy/pkg/logging\.Logger\.NoticeContext arg "\\"k\\"" should be a string \(previous arg "11" cannot be a key\)`
	l.NoticeContext(ctx, "msg", "k1")    // want `call to happy/pkg/logging\.Logger\.NoticeContext missing a final value`

	// Invalid: ... args are skipped entirely (can't be checked statically).
	args := []any{"k1"}
	l.Info("msg", args...)
}

type ptrEmbed struct{ *logging.Logger }
type valEmbed struct{ logging.Logger }
type deepEmbed struct{ valEmbed }
type deepPtrEmbed struct{ *ptrEmbed }

func _() {
	var l logging.Logger
	p := ptrEmbed{&l}
	p.Info("msg", "k", "v")
	p.Info("msg", "k")   // want `call to log/slog\.Logger\.Info missing a final value`
	p.Notice("msg", "k") // want `call to happy/pkg/logging\.Logger\.Notice missing a final value`

	var v valEmbed
	v.Info("msg", "k", "v")
	v.Warn("msg", 11, "k") // want `log/slog\.Logger\.Warn arg "\\"k\\"" should be a string \(previous arg "11" cannot be a key\)`
	v.Notice("msg", "k")   // want `call to happy/pkg/logging\.Logger\.Notice missing a final value`

	var d deepEmbed
	d.Info("msg", "k")   // want `call to log/slog\.Logger\.Info missing a final value`
	d.Notice("msg", "k") // want `call to happy/pkg/logging\.Logger\.Notice missing a final value`

	dp := deepPtrEmbed{&p}
	dp.Error("msg", "k") // want `call to log/slog\.Logger\.Error missing a final value`
	dp.Trace("msg", "k") // want `call to happy/pkg/logging\.Logger\.Trace missing a final value`
}
