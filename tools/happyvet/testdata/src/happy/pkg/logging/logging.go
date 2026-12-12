// Package logging is a minimal stand-in for
// github.com/happy-sdk/happy/pkg/logging, used only by analysistest
// fixtures: it embeds *slog.Logger the same way the real Logger does, so
// the analyzer's handling of promoted methods can be tested without
// depending on the real module.
package logging

import (
	"context"
	"log/slog"
)

type Logger struct {
	*slog.Logger
}

// Notice mirrors the level methods declared by the real Logger.
func (l *Logger) Notice(msg string, args ...any) {}

// NoticeContext mirrors the Context variants declared by the real Logger.
func (l *Logger) NoticeContext(ctx context.Context, msg string, args ...any) {}

// Trace mirrors another level method.
func (l *Logger) Trace(msg string, args ...any) {}
