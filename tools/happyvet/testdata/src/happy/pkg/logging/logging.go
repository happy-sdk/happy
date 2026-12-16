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

// The methods below have Logger as receiver but not the (msg, args ...any)
// shape of a level method, so they are not key-value methods.

func (l *Logger) Flush()                                      {}
func (l *Logger) Fixed(msg string, arg any)                   {}
func (l *Logger) Many(a, b, c string, d ...any)               {}
func (l *Logger) Strs(msg string, args ...string)             {}
func (l *Logger) Num(n int, args ...any)                      {}
func (l *Logger) Bad(ctx int, msg string, args ...any)        {}
func (l *Logger) Ifc(msg string, args ...interface{ M() })    {}
func (l *Logger) Ctx(ctx FmtContext, msg string, args ...any) {}

type FmtContext struct{}

// Other is not a Logger.
type Other struct{}

func (Other) Info(msg string, args ...any) {}

// Free is a package-level function.
func Free(msg string, args ...any) {}
