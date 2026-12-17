// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package options

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
)

func TestSpec(t *testing.T) {
	t.Run("New_empty_name", func(t *testing.T) {
		spec, err := New("")
		testutils.Nil(t, spec)
		testutils.ErrorIs(t, err, ErrOptions)
	})
	t.Run("New_valid_name", func(t *testing.T) {
		spec, err := New("name")
		testutils.NotNil(t, spec)
		testutils.NoError(t, err)
	})
}

func TestNewWithOptions(t *testing.T) {
	spec, err := New("test",
		NewOption("key1", "val1"),
		NewOption("key2", 42),
	)
	testutils.NoError(t, err)
	opts, err := spec.Seal()
	testutils.NoError(t, err)
	testutils.Equal(t, "test", opts.Name())
	testutils.Equal(t, 2, opts.Len())
	testutils.Assert(t, opts.Accepts("key1"))
	testutils.Assert(t, opts.Accepts("key2"))
}

func TestNewDuplicatedKey(t *testing.T) {
	_, err := New("test",
		NewOption("key1", "val1"),
		NewOption("key1", "val2"),
	)
	testutils.ErrorIs(t, err, ErrOption)
}

func TestSpecAddToSealed(t *testing.T) {
	spec, err := New("test", NewOption("key1", "val1"))
	testutils.NoError(t, err)
	_, err = spec.Seal()
	testutils.NoError(t, err)

	err = spec.Add(NewOption("key2", "val2"))
	testutils.ErrorIs(t, err, ErrOption)
}

func TestSetAndGet(t *testing.T) {
	spec, err := New("test", NewOption("key1", "default"))
	testutils.NoError(t, err)
	opts, err := spec.Seal()
	testutils.NoError(t, err)

	testutils.NoError(t, opts.Set("key1", "value1"))
	testutils.Equal(t, "value1", opts.Get("key1").Value().String())

	// Unknown key without a wildcard.
	err = opts.Set("unknown", "value")
	testutils.ErrorIs(t, err, ErrOptionNotExists)
}

func TestReadOnlyOption(t *testing.T) {
	spec, err := New("test", NewOption("key1", "default").Flags(ReadOnly))
	testutils.NoError(t, err)
	opts, err := spec.Seal()
	testutils.NoError(t, err)

	err = opts.Set("key1", "value1")
	testutils.ErrorIs(t, err, ErrOptionReadOnly)
}

func TestOnceOption(t *testing.T) {
	spec, err := New("test", NewOption("key1", "default").Flags(Mutable|Once))
	testutils.NoError(t, err)
	opts, err := spec.Seal()
	testutils.NoError(t, err)

	testutils.NoError(t, opts.Set("key1", "value1"))
	err = opts.Set("key1", "value2")
	testutils.ErrorIs(t, err, ErrOptionOnce)
}

func TestValidation(t *testing.T) {
	validator := func(opt Option) error {
		if opt.Value().String() == "invalid" {
			return fmt.Errorf("%w: invalid value", ErrOptionValidation)
		}
		return nil
	}
	spec, err := New("test", NewOption("key1", "default").Validator(validator))
	testutils.NoError(t, err)
	opts, err := spec.Seal()
	testutils.NoError(t, err)

	testutils.NoError(t, opts.Set("key1", "valid"))
	err = opts.Set("key1", "invalid")
	testutils.ErrorIs(t, err, ErrOptionValidation)
}

func TestParser(t *testing.T) {
	parser := func(opt Option, newval Value) (Value, error) {
		return vars.NewValue("parsed:" + newval.String())
	}
	spec, err := New("test", NewOption("key1", "default").Parser(parser))
	testutils.NoError(t, err)
	opts, err := spec.Seal()
	testutils.NoError(t, err)

	testutils.Equal(t, "parsed:default", opts.Get("key1").Value().String())

	testutils.NoError(t, opts.Set("key1", "value1"))
	testutils.Equal(t, "parsed:value1", opts.Get("key1").Value().String())
}

func TestAccepts(t *testing.T) {
	t.Run("no wildcard", func(t *testing.T) {
		spec, err := New("test", NewOption("key1", "val1"))
		testutils.NoError(t, err)
		opts, err := spec.Seal()
		testutils.NoError(t, err)

		testutils.Assert(t, opts.Accepts("key1"))
		testutils.Assert(t, !opts.Accepts("random"))
	})

	t.Run("empty string wildcard accepts anything", func(t *testing.T) {
		spec, err := New("test", NewOption("key1", "val1"))
		testutils.NoError(t, err)
		spec.AllowWildcard()
		opts, err := spec.Seal()
		testutils.NoError(t, err)

		testutils.Assert(t, opts.Accepts("key1"))
		testutils.Assert(t, opts.Accepts("anything"))
	})
}

// TestAcceptsPrefixWildcardRejectsNonMatching is a regression test: Accepts
// unconditionally returned true after the wildcard loop regardless of
// whether any wildcard actually matched, so once any non-empty prefix
// wildcard was registered, every key was accepted -- not just keys matching
// that prefix.
func TestAcceptsPrefixWildcardRejectsNonMatching(t *testing.T) {
	spec, err := New("test", NewOption("key1", "val1"))
	testutils.NoError(t, err)
	spec.opts.wildcards = append(spec.opts.wildcards, "allowed.")
	opts, err := spec.Seal()
	testutils.NoError(t, err)

	testutils.Assert(t, opts.Accepts("key1"), "exact key must be accepted")
	testutils.Assert(t, opts.Accepts("allowed.foo"), "key matching prefix wildcard must be accepted")
	testutils.Assert(t, !opts.Accepts("unrelated.key"), "key not matching any wildcard or exact key must be rejected")
}

func TestExtend(t *testing.T) {
	dest, err := New("dest", NewOption("key1", "val1"))
	testutils.NoError(t, err)

	src, err := New("src", NewOption("key2", "val2"))
	testutils.NoError(t, err)

	testutils.NoError(t, dest.Extend(src))

	opts, err := dest.Seal()
	testutils.NoError(t, err)

	testutils.Assert(t, opts.Accepts("key1"))
	testutils.Assert(t, opts.Accepts("src.key2"))
	testutils.Equal(t, "val2", opts.Get("src.key2").Value().String())
}

func TestExtendNilSpec(t *testing.T) {
	dest, err := New("dest")
	testutils.NoError(t, err)
	err = dest.Extend(nil)
	testutils.ErrorIs(t, err, ErrOptions)
}

func TestExtendSealedOther(t *testing.T) {
	dest, err := New("dest")
	testutils.NoError(t, err)

	src, err := New("src", NewOption("key1", "val1"))
	testutils.NoError(t, err)
	_, err = src.Seal()
	testutils.NoError(t, err)

	err = dest.Extend(src)
	testutils.ErrorIs(t, err, ErrOptions)
}

func TestExtendDuplicateKey(t *testing.T) {
	dest, err := New("dest", NewOption("src.key1", "x"))
	testutils.NoError(t, err)

	src, err := New("src", NewOption("key1", "val1"))
	testutils.NoError(t, err)

	err = dest.Extend(src)
	testutils.ErrorIs(t, err, ErrOption)
}

// TestExtendConcurrentWithSet is a regression test: Extend read other's
// fields (other.sealed, other.opts.db/parsers/validators/wildcards)
// directly without acquiring other's locks, racing with any concurrent
// call that mutates other (e.g. other.Set).
func TestExtendConcurrentWithSet(t *testing.T) {
	other, err := New("other", NewOption("key2", "val2"))
	testutils.NoError(t, err)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		// Mutate the same Spec that's concurrently being extended, many
		// times, to maximize the chance of overlapping with Extend's
		// (previously unguarded) read window under -race.
		for i := range 1000 {
			_ = other.Set("key2", fmt.Sprintf("v%d", i))
		}
	}()
	go func() {
		defer wg.Done()
		dest, err := New("dest")
		testutils.NoError(t, err)
		_ = dest.Extend(other)
	}()
	wg.Wait()
}

func TestSeal(t *testing.T) {
	spec, err := New("test", NewOption("key1", "default1"))
	testutils.NoError(t, err)

	opts, err := spec.Seal()
	testutils.NoError(t, err)
	testutils.Equal(t, "default1", opts.Get("key1").Value().String())

	_, err = spec.Seal()
	testutils.ErrorIs(t, err, ErrOptions)
}

func TestRange(t *testing.T) {
	spec, err := New("test", NewOption("key1", "val1"), NewOption("key2", "val2"))
	testutils.NoError(t, err)
	opts, err := spec.Seal()
	testutils.NoError(t, err)

	var keys []string
	opts.Range(func(opt Option) bool {
		keys = append(keys, opt.Key())
		return true
	})
	testutils.Equal(t, 2, len(keys))
}

func TestAll(t *testing.T) {
	spec, err := New("test", NewOption("key1", "val1"), NewOption("key2", "val2"))
	testutils.NoError(t, err)
	opts, err := spec.Seal()
	testutils.NoError(t, err)

	count := 0
	for range opts.All() {
		count++
	}
	testutils.Equal(t, 2, count)
}

func TestDescribe(t *testing.T) {
	spec, err := New("test", NewOption("key1", "default1").Description("description for key1"))
	testutils.NoError(t, err)
	opts, err := spec.Seal()
	testutils.NoError(t, err)

	testutils.Equal(t, "description for key1", opts.Describe("key1"))
	testutils.Equal(t, UndefinedOptionDescription, opts.Describe("nonexistent"))
}

func TestLoad(t *testing.T) {
	spec, err := New("test", NewOption("key1", "value1"))
	testutils.NoError(t, err)
	opts, err := spec.Seal()
	testutils.NoError(t, err)

	opt, loaded := opts.Load("key1")
	testutils.Assert(t, loaded)
	testutils.Equal(t, "value1", opt.Value().String())

	_, loaded = opts.Load("nonexistent")
	testutils.Assert(t, !loaded)
}

func TestIsSet(t *testing.T) {
	spec, err := New("test", NewOption("key1", "default"))
	testutils.NoError(t, err)
	opts, err := spec.Seal()
	testutils.NoError(t, err)

	testutils.Assert(t, !opts.IsSet("key1"))
	testutils.NoError(t, opts.Set("key1", "value1"))
	testutils.Assert(t, opts.IsSet("key1"))
}

func TestOptionMethods(t *testing.T) {
	spec, err := New("test",
		NewOption("key1", "value1").Description("desc1"),
		NewOption("key2", 42).Flags(ReadOnly),
	)
	testutils.NoError(t, err)
	opts, err := spec.Seal()
	testutils.NoError(t, err)

	opt1 := opts.Get("key1")
	testutils.Equal(t, "key1", opt1.Key())
	testutils.Equal(t, "value1", opt1.Value().String())
	testutils.Equal(t, "value1", opt1.Default().String())
	testutils.Equal(t, "desc1", opt1.Description())
	testutils.Assert(t, !opt1.ReadOnly())
	testutils.Assert(t, !opt1.IsSet())
	testutils.Assert(t, opt1.HasFlag(Mutable))
	testutils.Equal(t, "value1", opt1.String())

	opt2 := opts.Get("key2")
	testutils.Assert(t, opt2.ReadOnly())
	v, err := opt2.Value().Int()
	testutils.NoError(t, err)
	testutils.Equal(t, 42, v)
}

func TestArgMethods(t *testing.T) {
	arg := NewArg("key1", "value1")
	testutils.Equal(t, "key1", arg.Key())
	testutils.Equal(t, "value1", arg.Value())
}

func TestConcurrentSetAndGet(t *testing.T) {
	spec, err := New("test", NewOption("key1", "default"))
	testutils.NoError(t, err)
	opts, err := spec.Seal()
	testutils.NoError(t, err)

	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			_ = opts.Set("key1", fmt.Sprintf("value%d", i))
		}(i)
		go func() {
			defer wg.Done()
			_ = opts.Get("key1").Value().String()
		}()
	}
	wg.Wait()
}

func TestNewOptionInvalidKey(t *testing.T) {
	_, err := New("test", NewOption("", "value"))
	testutils.ErrorIs(t, err, ErrOption)
}

func TestNilDefaultValidatorParser(t *testing.T) {
	mk := func() *Spec {
		s, err := New("a",
			NewOption("v", nil).Validator(func(o Option) error {
				if o.String() == "bad" {
					return fmt.Errorf("invalid")
				}
				return nil
			}),
			NewOption("p", nil).Parser(func(o Option, v Value) (Value, error) {
				return NewValue("parsed-" + v.String())
			}),
		)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	t.Run("Spec.Set", func(t *testing.T) {
		s := mk()
		testutils.Error(t, s.Set("v", "bad"))
		testutils.NoError(t, s.Set("v", "good"))
		if !testutils.NoError(t, s.Set("p", "x")) {
			return
		}
		testutils.Equal(t, "parsed-x", s.Get("p").String())
	})
	t.Run("Options.Set", func(t *testing.T) {
		o, err := mk().Seal()
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Error(t, o.Set("v", "bad"))
		testutils.NoError(t, o.Set("v", "good"))
		if !testutils.NoError(t, o.Set("p", "x")) {
			return
		}
		testutils.Equal(t, "parsed-x", o.Get("p").String())
	})
}

func TestAddFailureLeavesNoHooks(t *testing.T) {
	s, err := New("a")
	if !testutils.NoError(t, err) {
		return
	}
	err = s.Add(NewOption("k", "d").Validator(func(o Option) error { return fmt.Errorf("no") }))
	testutils.Error(t, err)
	_, hasV := s.opts.validators["k"]
	testutils.Assert(t, !hasV)
	err = s.Add(NewOption("p", "d").Parser(func(o Option, v Value) (Value, error) { return v, fmt.Errorf("no") }))
	testutils.Error(t, err)
	_, hasP := s.opts.parsers["p"]
	testutils.Assert(t, !hasP)
}

func TestRangeCallbackSetNoDeadlock(t *testing.T) {
	spec, err := New("a", NewOption("k", "x"), NewOption("j", "x"))
	if !testutils.NoError(t, err) {
		return
	}
	opts, err := spec.Seal()
	if !testutils.NoError(t, err) {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		var keys []string
		opts.Range(func(opt Option) bool {
			keys = append(keys, opt.Key())
			_ = opts.Get(opt.Key())
			testutils.NoError(t, opts.Set(opt.Key(), "y"))
			return true
		})
		testutils.Equal(t, "j,k", fmt.Sprint(keys[0], ",", keys[1]))
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("deadlock: Range callback calling Set did not return")
	}
	testutils.Equal(t, "y", opts.Get("k").String())
}

func TestRangeConcurrentSet(t *testing.T) {
	spec, err := New("a", NewOption("k", "x"))
	if !testutils.NoError(t, err) {
		return
	}
	opts, err := spec.Seal()
	if !testutils.NoError(t, err) {
		return
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				_ = opts.Set("k", j)
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				opts.Range(func(Option) bool { return true })
				for range opts.All() {
				}
			}
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("deadlock in concurrent Set + Range")
	}
}

func TestAllowWildcardAfterSealIsIgnored(t *testing.T) {
	s, err := New("a", NewOption("k", "v"))
	if !testutils.NoError(t, err) {
		return
	}
	o, err := s.Seal()
	if !testutils.NoError(t, err) {
		return
	}
	s.AllowWildcard()
	testutils.Error(t, o.Set("new.key", 1))
	testutils.Equal(t, 1, o.Len())
	testutils.Assert(t, !o.Accepts("new.key"), "sealed options must not accept new keys")
}

func TestAllowWildcardConcurrentWithSet(t *testing.T) {
	s, err := New("a", NewOption("k", "v"))
	if !testutils.NoError(t, err) {
		return
	}
	s.AllowWildcard()
	o, err := s.Seal()
	if !testutils.NoError(t, err) {
		return
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); s.AllowWildcard() }()
		go func() { defer wg.Done(); _ = o.Set("x.y", 1); _ = o.Accepts("x.y") }()
	}
	wg.Wait()
}

func TestExtendFailureLeavesReceiverUnchanged(t *testing.T) {
	newParsed := func(name string) *Spec {
		s, err := New(name, NewOption("x", "1").
			Parser(func(o Option, v vars.Value) (vars.Value, error) { return v, nil }).
			Validator(func(o Option) error { return nil }))
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		return s
	}
	type failing struct {
		name   string
		others func() []*Spec
	}
	cases := []failing{
		{"same_spec_twice", func() []*Spec { d := newParsed("d"); return []*Spec{d, d} }},
		{"later_conflicts_with_earlier", func() []*Spec { return []*Spec{newParsed("d"), newParsed("d")} }},
		{"nil_after_valid", func() []*Spec { return []*Spec{newParsed("d"), nil} }},
		{"sealed_after_valid", func() []*Spec {
			s := newParsed("e")
			_, _ = s.Seal()
			return []*Spec{newParsed("d"), s}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, err := New("a", NewOption("own", "v"))
			if !testutils.NoError(t, err) {
				return
			}
			err = a.Extend(tc.others()...)
			testutils.Error(t, err)
			testutils.Equal(t, 1, a.opts.Len())
			testutils.Assert(t, !a.Accepts("d.x"), "d.x must not be accepted")
			testutils.Assert(t, a.Accepts("own"), "own must be accepted")
			testutils.Equal(t, 0, len(a.opts.parsers))
			testutils.Equal(t, 0, len(a.opts.validators))
			testutils.Equal(t, 0, len(a.opts.wildcards))
			// A retry with a valid spec must succeed.
			testutils.NoError(t, a.Extend(newParsed("d")))
			testutils.Assert(t, a.Accepts("d.x"), "d.x accepted after retry")
		})
	}
}

func TestWildcardKeyIsParsedLikeDeclaredKey(t *testing.T) {
	newSpec := func(t *testing.T) *Spec {
		t.Helper()
		s, err := New("wild")
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		s.AllowWildcard()
		return s
	}

	t.Run("normalised", func(t *testing.T) {
		s := newSpec(t)
		if !testutils.NoError(t, s.Set("  foo ", 1)) {
			return
		}
		opts := s.opts
		opt, ok := opts.Load("foo")
		testutils.Assert(t, ok, "normalised key must be found")
		testutils.Equal(t, "foo", opt.Key())
		testutils.Assert(t, opts.Accepts("  foo "))
		_, raw := opts.db["  foo "]
		testutils.Assert(t, !raw, "raw key must not be stored")
	})

	t.Run("invalid", func(t *testing.T) {
		for _, key := range []string{"", "a=b", "1abc", "a\x00b", "a$b", "\"\""} {
			s := newSpec(t)
			testutils.Error(t, s.Set(key, 1), "key %q", key)
			testutils.Equal(t, 0, s.opts.Len(), "key %q", key)
		}
	})
}

func TestErrorWrapping(t *testing.T) {
	cause := errors.New("bad")

	t.Run("set validator", func(t *testing.T) {
		spec, err := New("test", NewOption("k", nil).Validator(func(Option) error { return cause }))
		if !testutils.NoError(t, err) {
			return
		}
		err = spec.Set("k", "x")
		testutils.ErrorIs(t, err, ErrOptionValidation)
		testutils.ErrorIs(t, err, ErrOption)
		testutils.ErrorIs(t, err, ErrOptions)
		testutils.ErrorIs(t, err, cause)
		testutils.Assert(t, strings.Contains(err.Error(), "k"), "key missing from %q", err)
	})

	t.Run("set parser", func(t *testing.T) {
		spec, err := New("test", NewOption("k", nil).Parser(func(Option, Value) (Value, error) {
			return vars.EmptyValue, cause
		}))
		if !testutils.NoError(t, err) {
			return
		}
		err = spec.Set("k", "x")
		testutils.ErrorIs(t, err, ErrOption)
		testutils.ErrorIs(t, err, cause)
		testutils.Assert(t, strings.Contains(err.Error(), "k"), "key missing from %q", err)
	})

	t.Run("add parser", func(t *testing.T) {
		_, err := New("test", NewOption("k", "1").Parser(func(Option, Value) (Value, error) {
			return vars.EmptyValue, cause
		}))
		testutils.ErrorIs(t, err, ErrOption)
		testutils.ErrorIs(t, err, cause)
	})
}

func TestOptionSpecReuseWithoutDefault(t *testing.T) {
	t.Run("validator", func(t *testing.T) {
		calls := 0
		os := NewOption("k", nil).Validator(func(Option) error {
			calls++
			return errors.New("no")
		})
		for _, name := range []string{"b", "c"} {
			_, err := New(name, os)
			testutils.NoError(t, err, name)
		}
		testutils.Equal(t, 0, calls)
	})
	t.Run("parser", func(t *testing.T) {
		calls := 0
		os := NewOption("k", nil).Parser(func(_ Option, v vars.Value) (vars.Value, error) {
			calls++
			return v, errors.New("no")
		})
		for _, name := range []string{"b", "c"} {
			_, err := New(name, os)
			testutils.NoError(t, err, name)
		}
		testutils.Equal(t, 0, calls)
	})
	t.Run("spec_unchanged", func(t *testing.T) {
		os := NewOption("k", nil)
		_, err := New("b", os)
		testutils.NoError(t, err)
		testutils.Equal(t, nil, os.value)
	})
}

func TestSpecAddFailureLeavesSpecUnchanged(t *testing.T) {
	failing := func(opt Option) error { return errors.New("rejected") }
	tests := []struct {
		name string
		opts []*OptionSpec
	}{
		{"invalid key", []*OptionSpec{NewOption("x", 1), NewOption("", 1)}},
		{"duplicate within call", []*OptionSpec{NewOption("x", 1), NewOption("x", 2)}},
		{"duplicate of existing", []*OptionSpec{NewOption("x", 1), NewOption("existing", 2)}},
		{"failing validator", []*OptionSpec{NewOption("x", 1), NewOption("y", 1).Validator(failing)}},
		{"failing parser", []*OptionSpec{NewOption("x", 1), NewOption("y", 1).Parser(func(Option, Value) (Value, error) {
			return vars.EmptyValue, errors.New("rejected")
		})}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec, err := New("a", NewOption("existing", 1))
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Error(t, spec.Add(tt.opts...))
			testutils.Assert(t, !spec.Accepts("x"), "x must not be added")
			testutils.Assert(t, !spec.Accepts("y"), "y must not be added")
			testutils.Equal(t, 1, spec.opts.Len())
			testutils.Assert(t, spec.Accepts("existing"))
			// The spec stays usable: the same keys can be added again.
			testutils.NoError(t, spec.Add(NewOption("x", 1), NewOption("y", 1)))
			testutils.Equal(t, 3, spec.opts.Len())
		})
	}
}
