// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package action

import (
	"errors"
	"slices"
	"time"

	"github.com/happy-sdk/happy/pkg/options"
	"github.com/happy-sdk/happy/pkg/vars"
	"github.com/happy-sdk/happy/pkg/vars/varflag"
	"github.com/happy-sdk/happy/sdk/session"
)

// Action is a function run with the session context. It returns an error to
// signal failure.
type Action func(sess *session.Context) error

// Register is an Action run while an addon is being registered. It receives
// the session in its registration phase.
type Register func(sess session.Register) error

// WithArgs is an Action that also receives the parsed command arguments and
// flags as Args.
type WithArgs func(sess *session.Context, args Args) error

// Tick is an Action run by the engine on every tick. It receives the tick
// time ts and the delta since the previous tick.
type Tick func(sess *session.Context, ts time.Time, delta time.Duration) error

// Tock is an Action run by the engine right after each Tick. It receives the
// time elapsed since that tick started and the current ticks per second, tps.
type Tock func(sess *session.Context, delta time.Duration, tps int) error

// WithPrevErr is an Action that receives the error returned by the previous
// action in the chain, which may be nil.
type WithPrevErr func(sess *session.Context, err error) error

// WithOptions is an Action that also receives a set of options, opts.
type WithOptions func(sess *session.Context, opts *options.Options) error

// OnExit is an Action run on application exit. It receives the exit code.
type OnExit func(sess *session.Context, code int) error

// ActionNoop is an Action that does nothing and returns nil.
var ActionNoop func(*session.Context) error = func(*session.Context) error { return nil }

type Args interface {
	Arg(i uint) vars.Value
	ArgDefault(i uint, value any) (vars.Value, error)
	Args() []vars.Value
	Argn() uint
	Flag(name string) varflag.Flag
}

type args struct {
	args  []vars.Value
	argn  uint
	flags varflag.Flags
}

func NewArgs(flags varflag.Flags) Args {
	fargs := flags.Args()
	return &args{
		args:  fargs,
		argn:  uint(len(fargs)),
		flags: flags,
	}
}

func (a *args) Arg(i uint) vars.Value {
	if a.argn <= i {
		return vars.EmptyValue
	}
	return a.args[i]
}

func (a *args) ArgDefault(i uint, value any) (vars.Value, error) {
	if a.argn <= i {
		return vars.NewValue(value)
	}
	return a.Arg(i), nil
}

func (a *args) ArgVarDefault(i uint, key string, value any) (vars.Variable, error) {
	if a.argn <= i {
		return vars.New(key, value, true)
	}
	return vars.New(key, a.args[i], true)
}

func (a *args) Args() []vars.Value {
	return a.args
}
func (a *args) Argn() uint {
	return a.argn
}

func (a *args) Flag(name string) varflag.Flag {
	f, err := a.flags.Get(name)
	if err != nil {
		ff, _ := varflag.Bool("unknown", false, "")
		return ff
	}
	return f
}

// EnsureArgs ensures that the given arguments are present in the given Args.
// If an argument is not present, it is added to the Args.
// Important: Duplicated args are ignored.
func EnsureArgs(old Args, a ...string) (new Args, err error) {
	v, ok := old.(*args)
	if !ok {
		return nil, errors.New("can not ensure args")
	}

	var newArgs []vars.Value

	for _, arg := range a {
		found := false
		for _, v := range v.args {
			if v.String() == arg {
				found = true
				break
			}
		}
		if !found {
			v, err := vars.NewValue(arg)
			if err != nil {
				return nil, err
			}
			newArgs = append(newArgs, v)
		}
	}
	cargs := slices.Concat(v.args, newArgs)
	return &args{
		args:  cargs,
		argn:  uint(len(cargs)),
		flags: v.flags,
	}, nil
}
