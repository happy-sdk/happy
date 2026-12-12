// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

// Package bug reports conditions that should never happen, i.e. bugs in the
// calling program or library, through the global [log/slog] default logger.
//
// Records are emitted at a level just below [math.MaxInt] (math.MaxInt-1),
// which is above every conventional level including [slog.LevelError], so a
// handler's level threshold never filters them out.
package bug

import (
	"context"
	"log/slog"
	"math"
	"runtime"
	"time"
)

var logLevel = slog.Level(math.MaxInt - 1)

// Log logs msg through the [slog.Default] logger at level math.MaxInt-1,
// above all normal levels, so it is not dropped by level thresholds
// such as slog.LevelError.
//
// args are slog key/value attributes, as in [slog.Logger.Log]: alternating
// keys and values, or [slog.Attr] values.
func Log(msg string, args ...any) {
	ctx := context.Background()
	h := slog.Default().Handler()
	if !h.Enabled(ctx, logLevel) {
		return
	}
	// Skip runtime.Callers and Log itself so the record names the caller.
	var pcs [1]uintptr
	runtime.Callers(2, pcs[:])
	r := slog.NewRecord(time.Now(), logLevel, msg, pcs[0])
	r.Add(args...)
	_ = h.Handle(ctx, r)
}
