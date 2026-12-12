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
)

var logLevel = slog.Level(math.MaxInt - 1)

// Log logs msg through the [slog.Default] logger at level math.MaxInt-1,
// above all normal levels, so it is not dropped by level thresholds
// such as slog.LevelError.
//
// args are slog key/value attributes, as in [slog.Logger.Log]: alternating
// keys and values, or [slog.Attr] values.
func Log(msg string, args ...any) {
	slog.Log(context.Background(), logLevel, msg, args...)
}
