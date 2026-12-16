// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package varflag

import (
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
)

// foreignSet is a Flags implementation which is not a *FlagSet.
type foreignSet struct{ *FlagSet }

type (
	genericVar  = vars.GenericVariable[vars.Value]
	genericFlag = FlagIface[genericVar, vars.Value]
)

// wrap adapts a flag to the generic flag interface.
func wrap(f Flag) genericFlag {
	return AsFlag[genericFlag, genericVar, vars.Value](f)
}

type genericSet interface {
	FlagsIface[genericSet, genericFlag, genericVar, vars.Value]
	AddSet(set ...genericSet) error
	AcceptsArgs() bool
	Len() int
	Pos() int
}

func newGenericSet(t *testing.T, name string, argsn int) genericSet {
	t.Helper()
	s, err := NewFlagSetAs[genericSet, genericSet, genericFlag, genericVar, vars.Value](name, argsn)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return s.(genericSet)
}

func TestFuncConstructors(t *testing.T) {
	tests := []struct {
		name   string
		create FlagCreateFunc
		args   []string
		want   string
		def    string
	}{
		{"bool", BoolFunc("on", false, "usage", "o"), []string{"--on"}, "true", "false"},
		{"int", IntFunc("num", 3, "usage", "n"), []string{"--num=7"}, "7", "3"},
		{"uint", UintFunc("unum", 4, "usage", "u"), []string{"-u", "9"}, "9", "4"},
		{"float64", Float64Func("flt", 1.5, "usage", "f"), []string{"--flt=2.5"}, "2.5", "1.5"},
		{"string", StringFunc("str", "dflt", "usage", "s"), []string{"--str=abc"}, "abc", "dflt"},
		{"bexp", BexpFunc("bx", "a", "usage", "b"), []string{"--bx=x{1,2}"}, "", "a"},
		{"duration", DurationFunc("dur", time.Second, "usage", "d"), []string{"--dur=2m"}, "2m", "1s"},
		{"option", OptionFunc("opt", []string{"a"}, []string{"a", "b"}, "usage", "p"), []string{"--opt=b"}, "b", "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := tt.create()
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, tt.def, f.Default().String())
			testutils.Assert(t, !f.Present(), "must not be present before parse")
			ok, err := f.Parse(tt.args)
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Assert(t, ok, "flag must be found")
			testutils.Assert(t, f.Present(), "flag must be present")
			if tt.want != "" {
				testutils.Equal(t, tt.want, f.Var().String())
			}
			testutils.Assert(t, len(f.Input()) > 0, "input must be recorded")
		})
	}
}

func TestFuncConstructorsInvalidName(t *testing.T) {
	for name, create := range map[string]FlagCreateFunc{
		"bool":     BoolFunc("Bad Name", false, ""),
		"int":      IntFunc("Bad Name", 0, ""),
		"uint":     UintFunc("Bad Name", 0, ""),
		"float64":  Float64Func("Bad Name", 0, ""),
		"duration": DurationFunc("Bad Name", 0, ""),
		"bexp":     BexpFunc("Bad Name", "", ""),
		"option":   OptionFunc("Bad Name", nil, []string{"a"}, ""),
	} {
		f, err := create()
		testutils.ErrorIs(t, err, ErrFlag, name)
		testutils.Assert(t, f == nil || err != nil, name)
	}
	_, err := OptionFunc("opt", nil, nil, "")()
	testutils.ErrorIs(t, err, ErrMissingOptions)
}

func TestDuration(t *testing.T) {
	f, err := Duration("timeout", 5*time.Second, "timeout usage", "-t")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "timeout", f.Name())
	testutils.Equal(t, "-t", "-"+f.Aliases()[0])
	testutils.Equal(t, "5s", f.Default().String())

	ok, err := f.Parse([]string{"--timeout", "1h30m"})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, ok)
	testutils.Equal(t, 90*time.Minute, f.Var().Duration())
	testutils.Equal(t, "1h30m", f.String())
}

func TestDurationInvalid(t *testing.T) {
	_, err := Duration("-bad name", time.Second, "")
	testutils.ErrorIs(t, err, ErrFlag)

	f, err := Duration("timeout", time.Second, "")
	if !testutils.NoError(t, err) {
		return
	}
	_, err = f.Parse([]string{"--timeout=notaduration"})
	testutils.ErrorIs(t, err, ErrInvalidValue)
	testutils.Assert(t, f.Var().Duration() == time.Second, "default must survive invalid input")
}

func TestOptionUsageAndInvalid(t *testing.T) {
	f, err := Option("mode", []string{"fast"}, []string{"fast"}, "select mode")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, `select mode - options: [fast] - default: "fast"`, f.Usage())

	g, err := Option("mode", nil, []string{"a"}, "pick")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "pick - options: [a]", g.Usage())

	_, err = g.Parse([]string{"--mode=zzz"})
	testutils.ErrorIs(t, err, ErrInvalidValue)
	testutils.Equal(t, 0, len(g.Value()))
}

func TestFlagHelpers(t *testing.T) {
	f, err := Bool("verbose", false, "be loud", "v", "--loud")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "-v,--loud", f.UsageAliases())
	testutils.Assert(t, !f.Hidden())
	f.Hide()
	testutils.Assert(t, f.Hidden())

	testutils.Equal(t, "", f.BelongsTo())
	testutils.Assert(t, !f.Global(), "global is decided while parsing")
	f.AttachTo("cmd")
	testutils.Equal(t, "cmd", f.BelongsTo())
	f.AttachTo("other") // first attachment wins
	testutils.Equal(t, "cmd", f.BelongsTo())

	testutils.Assert(t, !f.Required())
	f.MarkAsRequired()
	testutils.Assert(t, f.Required())

	// Unset resets a parsed flag to its default.
	g, err := Bool("debug", false, "")
	if !testutils.NoError(t, err) {
		return
	}
	ok, err := g.Parse([]string{"--debug"})
	testutils.NoError(t, err)
	testutils.Assert(t, ok && g.Present() && g.Value())
	testutils.Equal(t, "--debug", g.Input()[0])
	testutils.Assert(t, g.Global(), "unattached flag parsed from the command line is global")
	g.Unset()
	testutils.Assert(t, !g.Present())
	testutils.Assert(t, !g.Value())

	s, err := New("name", "dflt", "")
	if !testutils.NoError(t, err) {
		return
	}
	_, err = s.Parse([]string{"--name=x"})
	testutils.NoError(t, err)
	testutils.Equal(t, "x", s.String())
	s.Unset()
	testutils.Assert(t, !s.Present())
	testutils.Equal(t, "dflt", s.String())
}

func TestRequiredMissing(t *testing.T) {
	f, err := New("token", "", "")
	if !testutils.NoError(t, err) {
		return
	}
	f.MarkAsRequired()
	ok, err := f.Parse([]string{"--other", "x"})
	testutils.ErrorIs(t, err, ErrMissingRequired)
	testutils.Assert(t, !ok)

	set, err := NewFlagSet("cmd", 0)
	if !testutils.NoError(t, err) {
		return
	}
	g, _ := New("token", "", "")
	g.MarkAsRequired()
	testutils.NoError(t, set.Add(g))
	testutils.ErrorIs(t, set.Parse([]string{"cmd"}), ErrMissingRequired)
}

func TestFlagSetAccessors(t *testing.T) {
	set, err := NewFlagSet("cmd", 0)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 0, set.Len())
	testutils.Assert(t, !set.AcceptsArgs())
	testutils.Equal(t, 0, len(set.Flags()))
	testutils.Equal(t, 0, len(set.Sets()))

	a, _ := Bool("alpha", false, "", "a")
	b, _ := Bool("beta", false, "")
	testutils.NoError(t, set.Add(a, b))
	testutils.Equal(t, 2, set.Len())
	testutils.Equal(t, 2, len(set.Flags()))
	testutils.Equal(t, "alpha", set.Flags()[0].Name())
	testutils.Equal(t, "cmd", a.BelongsTo())

	got, err := set.Get("beta")
	testutils.NoError(t, err)
	testutils.Equal(t, "beta", got.Name())
	_, err = set.Get("missing")
	testutils.ErrorIs(t, err, ErrNoNamedFlag)

	sub, _ := NewFlagSet("sub", 0)
	testutils.NoError(t, set.AddSet(sub))
	testutils.Equal(t, 1, len(set.Sets()))
	testutils.Equal(t, "sub", set.Sets()[0].Name())

	testutils.NoError(t, SetArgcMax(set, 2))
	testutils.Assert(t, set.AcceptsArgs())
}

func TestFlagSetAddErrors(t *testing.T) {
	set, _ := NewFlagSet("cmd", 0)
	a, _ := Bool("alpha", false, "", "a")
	testutils.NoError(t, set.Add(a))

	dup, _ := Bool("alpha", false, "")
	testutils.ErrorIs(t, set.Add(dup), ErrFlagExists)

	shadow, _ := Bool("other", false, "", "a")
	testutils.ErrorIs(t, set.Add(shadow), ErrAliasShadow)
	testutils.Equal(t, 1, set.Len())
}

func TestSetArgcMax(t *testing.T) {
	set, _ := NewFlagSet("cmd", 0)
	testutils.NoError(t, SetArgcMax(set, -1))
	testutils.NoError(t, set.Parse([]string{"cmd", "a", "b", "c"}))
	testutils.Equal(t, 3, len(set.Args()))

	// without SetArgcMax the set rejects arguments
	strict, _ := NewFlagSet("cmd", 0)
	testutils.ErrorIs(t, strict.Parse([]string{"cmd", "a"}), ErrInvalidArguments)

	// not a *FlagSet
	testutils.ErrorIs(t, SetArgcMax(foreignSet{}, 1), ErrFlag)
}

func TestNewFlagSetAs(t *testing.T) {
	s := newGenericSet(t, "cmd", 2)
	testutils.Equal(t, "cmd", s.Name())
	testutils.Assert(t, s.AcceptsArgs())
	testutils.Assert(t, !s.Present())
	testutils.Equal(t, 0, s.Pos())
	testutils.Equal(t, 0, len(s.Args()))
}

func TestGenericFlagSet(t *testing.T) {
	root := newGenericSet(t, "*", -1)
	cmd := newGenericSet(t, "cmd", 2)
	other := newGenericSet(t, "other", 0)
	testutils.NoError(t, root.AddSet(cmd, other))
	testutils.Equal(t, 2, len(root.Sets()))
	testutils.Equal(t, "cmd", root.Sets()[0].Name())

	verbose, _ := Bool("verbose", false, "", "v")
	name, _ := New("name", "", "")
	testutils.NoError(t, root.Add(wrap(verbose)))
	testutils.NoError(t, cmd.Add(wrap(name)))
	testutils.Equal(t, "*", verbose.BelongsTo())
	testutils.Equal(t, "cmd", name.BelongsTo())

	dup, _ := Bool("verbose", false, "")
	testutils.ErrorIs(t, root.Add(wrap(dup)), ErrFlagExists)
	got, err := root.Get("verbose")
	testutils.NoError(t, err)
	testutils.Equal(t, "verbose", got.Name())
	_, err = root.Get("nope")
	testutils.ErrorIs(t, err, ErrNoNamedFlag)
	testutils.Equal(t, 1, len(root.Flags()))
	testutils.Equal(t, 1, root.Len())
	testutils.Equal(t, 0, other.Len())

	// before parsing only the root itself is active
	testutils.Equal(t, 1, len(root.GetActiveSets()))

	testutils.NoError(t, root.Parse([]string{"-v", "cmd", "--name=n", "one", "two"}))
	testutils.Assert(t, root.Present())
	testutils.Assert(t, verbose.Present())
	testutils.Assert(t, cmd.Present())
	testutils.Assert(t, !other.Present())
	testutils.Equal(t, "n", name.String())
	testutils.Equal(t, 0, cmd.Pos())

	active := root.GetActiveSets()
	testutils.Equal(t, 2, len(active))
	testutils.Equal(t, "*", active[0].Name())
	testutils.Equal(t, "cmd", active[1].Name())

	args := cmd.Args()
	testutils.Equal(t, 2, len(args)) // set name is stripped
	testutils.Equal(t, "one", args[0].String())
	testutils.Equal(t, "two", args[1].String())
}

func TestGenericFlagSetErrors(t *testing.T) {
	// a flag error is reported with the set name
	cmd := newGenericSet(t, "cmd", 0)
	n, _ := Int("num", 0, "")
	testutils.NoError(t, cmd.Add(wrap(n)))
	testutils.Error(t, cmd.Parse([]string{"cmd", "--num=abc"}))

	// set that does not appear in args is not an error
	absent := newGenericSet(t, "absent", 0)
	testutils.NoError(t, absent.Parse([]string{"cmd"}))
	testutils.Assert(t, !absent.Present())

	// positional argument for a set which accepts none
	none := newGenericSet(t, "none", 0)
	testutils.NoError(t, none.Parse([]string{"none", "x"}))
	testutils.Equal(t, 0, len(none.Args()))

	// unknown flag where args are accepted
	acc := newGenericSet(t, "acc", 1)
	testutils.ErrorIs(t, acc.Parse([]string{"acc", "--unknown"}), ErrInvalidArguments)

	// an argument matching a present subset name ends the parent's args
	root := newGenericSet(t, "*", 3)
	sub := newGenericSet(t, "sub", 1)
	testutils.NoError(t, root.AddSet(sub))
	testutils.NoError(t, root.Parse([]string{"sub", "x"}))
	testutils.Equal(t, 0, len(root.Args()))
	testutils.Equal(t, 1, len(sub.Args()))
}

func TestAsFlag(t *testing.T) {
	b, err := Bool("verbose", true, "usage", "v")
	if !testutils.NoError(t, err) {
		return
	}
	f := wrap(b)
	testutils.Equal(t, "verbose", f.Name())
	testutils.HasPrefix(t, f.Usage(), "usage")
	testutils.Equal(t, "--verbose", f.Flag())
	testutils.Equal(t, "-v", f.UsageAliases())
	testutils.Equal(t, 1, len(f.Aliases()))
	testutils.Equal(t, "true", f.Default().String())
	testutils.Equal(t, "true", f.Var().String())

	testutils.Assert(t, !f.Global())
	f.AttachTo("cmd")
	testutils.Equal(t, "cmd", f.BelongsTo())
	testutils.Assert(t, !f.Hidden())
	f.Hide()
	testutils.Assert(t, f.Hidden())
	testutils.Assert(t, b.Hidden(), "wrapper must act on the wrapped flag")
	f.MarkAsRequired()
	testutils.Assert(t, f.Required())

	ok, err := f.Parse([]string{"cmd", "--verbose=false"})
	testutils.NoError(t, err)
	testutils.Assert(t, ok && f.Present())
	testutils.Equal(t, 2, f.Pos())
	testutils.Equal(t, "false", f.Var().String())
	testutils.Equal(t, "false", f.(interface{ String() string }).String())
	testutils.Equal(t, "--verbose=false", f.Input()[0])
	f.Unset()
	testutils.Assert(t, !f.Present())
}
