// Package b is an analysistest fixture for the happy_logging analyzer:
// key types the analyzer cannot or must not decide on, Attr handling,
// Log, With and method expressions.
//
// Known limitation: only static calls are checked. A method value
// (g := l.Info; g("msg", 1, "k")) and calls through function variables are
// not analyzed and never report.
package b

import (
	"errors"
	"happy/pkg/logging"
	"log/slog"
)

type K string

func _() {
	var l logging.Logger

	// any may hold a string: unknown state, never reported on its own.
	var i any = "k"
	l.Info("msg", i, 1)
	l.Info("msg", i)            // end of args while unknown: no report
	l.Info("msg", i, i, i)      // still unknown
	l.Info("msg", i, 1, "k", 2) // value ends unknown, then a normal pair

	// error is an interface a string does not implement: bad key.
	var e error = errors.New("x")
	l.Info("msg", e, 1) // want `log/slog\.Logger\.Info arg "1" should be a string \(previous arg "e" cannot be a key\)`

	// A named string type is a BADKEY for slog.
	l.Info("msg", K("a"), 1) // want `log/slog\.Logger\.Info arg "1" should be a string \(previous arg "K\(\\"a\\"\)" cannot be a key\)`
	l.Info("msg", K("a"))    // want `call to log/slog\.Logger\.Info has a missing or misplaced value`

	// A Group Attr is self-contained; a following lone key is missing its value.
	l.Info("msg", slog.Group("g", "a", 1), "k") // want `call to log/slog\.Logger\.Info missing a final value`
	l.Info("msg", slog.Group("g", "a", 1), "k", "v")

	// Log: level and context precede the pairs.
	l.Log(nil, slog.LevelInfo, "msg", "k", "v")
	l.Log(nil, slog.LevelInfo, "msg", 1, "v") // want `log/slog\.Logger\.Log arg "\\"v\\"" should be a string \(previous arg "1" cannot be a key\)`
	l.Log(nil, slog.LevelInfo, "msg", "k")    // want `call to log/slog\.Logger\.Log missing a final value`

	// With: pairs from the first argument.
	_ = l.With("k", 1)
	_ = l.With("k")    // want `call to log/slog\.Logger\.With missing a final value`
	_ = l.With(1, "v") // want `log/slog\.Logger\.With arg "\\"v\\"" should be a string \(previous arg "1" cannot be a key\)`

	// Method expressions skip the receiver argument.
	p := &l
	(*logging.Logger).Notice(p, "msg", "k", "v")
	(*logging.Logger).Notice(p, "msg", "k") // want `call to happy/pkg/logging\.Logger\.Notice missing a final value`
	(*logging.Logger).Notice(p, "msg")

	// Method values and calls through variables are not checked.
	g := l.Info
	g("msg", 1, "k")
	h := (*logging.Logger).Notice
	h(p, "msg", "k")
}

// Logger methods that are not key-value methods, and things that are not
// the Logger, are never reported even with an odd argument list.
func _() {
	var l logging.Logger
	l.Flush()
	l.Fixed("msg", 1)
	l.Many("a", "b", "c", 1)
	l.Strs("msg", "k")
	l.Num(1, "k")
	l.Bad(1, "msg", "k")
	l.Ifc("msg")
	l.Ctx(logging.FmtContext{}, "msg", "k")
	logging.Other{}.Info("msg", "k")
	logging.Free("msg", "k")
}
