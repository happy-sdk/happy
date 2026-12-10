// SPDX-License-Identifier: Apache-2.0
// Copyright © 2018-2025 The Happy SDK Authors

package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"testing/slogtest"
)

func jsonLines(t *testing.T, out *bytes.Buffer) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("%v: %s", err, line)
		}
		lines = append(lines, m)
	}
	return lines
}

// The Logger's handler behaves as log/slog says a handler does: attributes and groups of derived handlers included.
func TestHandlerConformsToSlog(t *testing.T) {
	var out bytes.Buffer
	slogtest.Run(t, func(*testing.T) slog.Handler {
		out.Reset()
		config := DefaultConfig()
		config.Level = LevelDebug
		return New(config, NewJSONAdapter(&out)).Handler()
	}, func(t *testing.T) map[string]any {
		lines := jsonLines(t, &out)
		if len(lines) != 1 {
			t.Fatalf("lines: %s", out.String())
		}
		return lines[0]
	})
}

// An attribute given with With is written once, on every adapter.
func TestDerivedAttributesAreWrittenOnce(t *testing.T) {
	var first, second bytes.Buffer
	config := DefaultConfig()
	config.Level = LevelInfo
	logger := New(config, NewJSONAdapter(&first), NewJSONAdapter(&second))
	logger.With("app", "mobile").WithGroup("req").With("id", "7").Info("hello", "path", "/")
	for name, out := range map[string]*bytes.Buffer{"first": &first, "second": &second} {
		line := out.String()
		if strings.Count(line, `"app":"mobile"`) != 1 || strings.Count(line, `"id":"7"`) != 1 {
			t.Errorf("%s: %s", name, line)
		}
		if !strings.Contains(line, `"app":"mobile","req":{"id":"7","path":"/"}`) {
			t.Errorf("%s: groups: %s", name, line)
		}
	}
}

// An adapter's own level still holds for a derived logger.
func TestDerivedRespectsAdapterLevel(t *testing.T) {
	var all, errorsOnly bytes.Buffer
	config := DefaultConfig()
	config.Level = LevelDebug
	logger := New(config, NewJSONAdapter(&all), slog.NewJSONHandler(&errorsOnly, &slog.HandlerOptions{Level: slog.LevelError}))
	derived := logger.With("k", "v")
	derived.Info("quiet")
	derived.Error("loud")
	if strings.Contains(errorsOnly.String(), "quiet") || !strings.Contains(errorsOnly.String(), "loud") || !strings.Contains(all.String(), "quiet") {
		t.Errorf("errors only: %s", errorsOnly.String())
	}
}
