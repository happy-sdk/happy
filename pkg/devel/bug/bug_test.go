// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package bug_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/bug"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/logging"
)

// setDefault installs l as the default slog logger and restores the previous one on cleanup.
func setDefault(t *testing.T, l *slog.Logger) {
	t.Helper()
	old := slog.Default()
	slog.SetDefault(l)
	t.Cleanup(func() { slog.SetDefault(old) })
}

func TestLogSlog(t *testing.T) {
	var buf bytes.Buffer
	setDefault(t, slog.New(slog.NewTextHandler(&buf, nil)))

	bug.Log("test_bug")

	out := buf.String()
	testutils.ContainsString(t, out, "msg=test_bug")
	testutils.ContainsString(t, out, "level=ERROR+9223372036854775798")
}

func TestLogAttrs(t *testing.T) {
	var buf bytes.Buffer
	setDefault(t, slog.New(slog.NewTextHandler(&buf, nil)))

	bug.Log("m", "k", 1)

	out := buf.String()
	testutils.ContainsString(t, out, "msg=m")
	testutils.ContainsString(t, out, "k=1")
}

func TestLogEmittedAboveErrorLevel(t *testing.T) {
	var buf bytes.Buffer
	h := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelError})
	setDefault(t, slog.New(h))

	bug.Log("still_emitted")

	testutils.ContainsString(t, buf.String(), "msg=still_emitted")
}

func TestLogLogger(t *testing.T) {
	buf := logging.NewBuffer()
	logger := logging.New(logging.DefaultConfig(), logging.NewTextAdapter(buf))
	setDefault(t, logger.Logger)

	bug.Log("test_bug", "k", 1)

	out := buf.String()
	testutils.ContainsString(t, out, "test_bug")
	testutils.ContainsString(t, out, "level=bug")
	testutils.ContainsString(t, out, "k=1")
}

func TestLogSourceIsCaller(t *testing.T) {
	var buf bytes.Buffer
	setDefault(t, slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{AddSource: true})))

	bug.Log("x")

	out := buf.String()
	testutils.ContainsString(t, out, "bug_test.go")
	if strings.Contains(out, "bug/bug.go") {
		t.Errorf("source names bug.go instead of the caller: %s", out)
	}
}
