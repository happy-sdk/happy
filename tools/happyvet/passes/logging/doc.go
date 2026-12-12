// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

// Package logging defines an Analyzer that checks for
// mismatched key-value pairs in github.com/happy-sdk/happy/pkg/logging calls.
//
// # Analyzer logging
//
// logging: check for invalid structured logging calls
//
// The logging checker looks for calls to *github.com/happy-sdk/happy/pkg/logging.Logger
// methods that take alternating key-value pairs: Debug, Info, Warn, Error,
// their *Context variants, Log and With (promoted from Logger's embedded
// *slog.Logger), and every method Logger declares itself with the signature
// (msg string, args ...any) or (ctx context.Context, msg string, args ...any),
// such as Happy, DebugPkg, DebugAddon, Trace, Notice, Success, NotImpl,
// NotImplemented, Deprecated, Out, BUG and their *Context variants. The
// checker follows the same rules as slog itself: an argument in a key position
// must be a string or a slog.Attr (an Attr is self-contained and takes no
// value), and a final key must have a value. The diagnostic is reported on the
// argument that follows a bad key and names the method's declaring type:
// log/slog.Logger for the promoted methods (Debug, Info, Warn, Error, Log,
// With and their *Context variants) and pkg/logging.Logger for the methods
// Logger declares itself. For example, it would report
//
//	logger.Warn("message", 11, "k") // log/slog.Logger.Warn arg "\"k\"" should be a string (previous arg "11" cannot be a key)
//
// and
//
//	logger.Info("message", "k1", v1, "k2") // call to log/slog.Logger.Info missing a final value
//
// and, for a method declared by Logger,
//
//	logger.Trace("message", "k1") // call to github.com/happy-sdk/happy/pkg/logging.Logger.Trace missing a final value
package logging
