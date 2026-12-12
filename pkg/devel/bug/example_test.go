// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package bug_test

import (
	"log/slog"
	"os"

	"github.com/happy-sdk/happy/pkg/devel/bug"
)

func ExampleLog() {
	// Drop time and level so the output is stable; the handler filters at
	// ERROR, yet the bug record is still emitted.
	h := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelError,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && (a.Key == slog.TimeKey || a.Key == slog.LevelKey) {
				return slog.Attr{}
			}
			return a
		},
	})
	old := slog.Default()
	slog.SetDefault(slog.New(h))
	defer slog.SetDefault(old)

	bug.Log("unexpected state", "component", "cache", "size", 3)
	// Output:
	// msg="unexpected state" component=cache size=3
}
