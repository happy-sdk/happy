// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package options

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/happy-sdk/happy/pkg/vars"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestExtendNamespacesEverything(t *testing.T) {
	errParse := errors.New("parse failed")
	errValidate := errors.New("validate failed")

	other, err := New("other",
		NewOption("key", "def").
			Parser(func(opt Option, v Value) (Value, error) {
				if v.String() == "bad" {
					return v, errParse
				}
				return NewValue("parsed-" + v.String())
			}).
			Validator(func(opt Option) error {
				if opt.Value().String() == "parsed-invalid" {
					return errValidate
				}
				return nil
			}),
	)
	if !testutils.NoError(t, err) {
		return
	}
	other.AllowWildcard()
	other.opts.wildcards = append(other.opts.wildcards, "dyn.")

	dest, err := New("dest")
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.NoError(t, dest.Extend(other)) {
		return
	}
	opts, err := dest.Seal()
	if !testutils.NoError(t, err) {
		return
	}

	testutils.Equal(t, "other.key", opts.Get("other.key").Key())
	testutils.Equal(t, "parsed-def", opts.Get("other.key").Default().String())
	testutils.Assert(t, !opts.Accepts("key"), "un-namespaced key must not exist")

	// Parser carried over under the namespaced key.
	testutils.NoError(t, opts.Set("other.key", "x"))
	testutils.Equal(t, "parsed-x", opts.Get("other.key").Value().String())
	testutils.ErrorIs(t, opts.Set("other.key", "bad"), errParse)

	// Validator carried over under the namespaced key.
	testutils.ErrorIs(t, opts.Set("other.key", "invalid"), errValidate)

	// Wildcards are prefixed with the namespace: "other." and "other.dyn.".
	testutils.Assert(t, opts.Accepts("other.anything"))
	testutils.Assert(t, opts.Accepts("other.dyn.x"))
	testutils.Assert(t, !opts.Accepts("unrelated"))
	testutils.NoError(t, opts.Set("other.new", "v"))
	testutils.Equal(t, "v", opts.Get("other.new").Value().String())
	testutils.ErrorIs(t, opts.Set("unrelated", "v"), ErrOptionNotExists)
}

func TestExtendRejects(t *testing.T) {
	t.Run("sealed receiver", func(t *testing.T) {
		dest, _ := New("dest")
		src, _ := New("src")
		_, err := dest.Seal()
		testutils.NoError(t, err)
		testutils.ErrorIs(t, dest.Extend(src), ErrOptions)
	})
	t.Run("nil", func(t *testing.T) {
		dest, _ := New("dest")
		testutils.ErrorIs(t, dest.Extend(nil), ErrOptions)
	})
	t.Run("sealed other", func(t *testing.T) {
		dest, _ := New("dest")
		src, _ := New("src", NewOption("k", "v"))
		_, err := src.Seal()
		testutils.NoError(t, err)
		testutils.ErrorIs(t, dest.Extend(src), ErrOptions)
	})
	t.Run("duplicate", func(t *testing.T) {
		dest, _ := New("dest", NewOption("src.k", "v"))
		src, _ := New("src", NewOption("k", "v"))
		testutils.ErrorIs(t, dest.Extend(src), ErrOption)
	})
	t.Run("extending twice", func(t *testing.T) {
		dest, _ := New("dest")
		src, _ := New("src", NewOption("k", "v"))
		testutils.NoError(t, dest.Extend(src))
		testutils.ErrorIs(t, dest.Extend(src), ErrOption)
	})
}

func TestSpecAcceptsGetSet(t *testing.T) {
	spec, err := New("test", NewOption("known", "v").Description("desc"))
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, spec.Accepts("known"))
	testutils.Assert(t, !spec.Accepts("unknown"))
	testutils.ErrorIs(t, spec.Set("unknown", 1), ErrOptionNotExists)

	got := spec.Get("known")
	testutils.Equal(t, "known", got.Key())
	testutils.Equal(t, "desc", got.Description())
	testutils.Equal(t, UndefinedOptionDescription, spec.Get("nope").Description())

	spec.AllowWildcard()
	testutils.Assert(t, spec.Accepts("unknown"))
	testutils.NoError(t, spec.Set("unknown", 1))
	testutils.Equal(t, "1", spec.Get("unknown").Value().String())

	opts, err := spec.Seal()
	if !testutils.NoError(t, err) {
		return
	}
	// Spec itself refuses Set once sealed, Options still accepts wildcard keys.
	testutils.ErrorIs(t, spec.Set("another", 1), ErrOptions)
	testutils.NoError(t, opts.Set("another", 2))
	testutils.Equal(t, "2", opts.Get("another").Value().String())
}

func TestOnceAndReadOnlyFlags(t *testing.T) {
	spec, err := New("test",
		NewOption("once", "a").Flags(Once),
		NewOption("ro", "a").Flags(ReadOnly),
	)
	if !testutils.NoError(t, err) {
		return
	}
	opts, err := spec.Seal()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, opts.Set("once", "b"))
	testutils.ErrorIs(t, opts.Set("once", "c"), ErrOptionOnce)
	testutils.Equal(t, "b", opts.Get("once").Value().String())

	testutils.ErrorIs(t, opts.Set("ro", "b"), ErrOptionReadOnly)
	testutils.Equal(t, "a", opts.Get("ro").Value().String())
}

func TestOptionVariable(t *testing.T) {
	spec, err := New("test", NewOption("k", "def"))
	if !testutils.NoError(t, err) {
		return
	}
	opts, err := spec.Seal()
	if !testutils.NoError(t, err) {
		return
	}
	v := opts.Get("k").Variable()
	testutils.Equal(t, "k", v.Name())
	testutils.Equal(t, "def", v.String())

	testutils.NoError(t, opts.Set("k", "new"))
	testutils.Equal(t, "new", opts.Get("k").Variable().String())
}

func TestNewValueErrorWrapsErrOption(t *testing.T) {
	v, err := NewValue(vars.EmptyVariable)
	testutils.ErrorIs(t, err, ErrOption)
	testutils.Assert(t, v.Empty())

	spec, _ := New("test", NewOption("k", "v"))
	opts, _ := spec.Seal()
	testutils.ErrorIs(t, opts.Set("k", vars.EmptyVariable), ErrOption)
}

func TestRangeAndAllStopEarly(t *testing.T) {
	spec, err := New("test", NewOption("a", 1), NewOption("b", 2), NewOption("c", 3))
	if !testutils.NoError(t, err) {
		return
	}
	opts, err := spec.Seal()
	if !testutils.NoError(t, err) {
		return
	}
	var seen []string
	opts.Range(func(opt Option) bool {
		seen = append(seen, opt.Key())
		return false
	})
	testutils.Equal(t, 1, len(seen))
	testutils.Equal(t, "a", seen[0])

	seen = nil
	for opt := range opts.All() {
		seen = append(seen, opt.Key())
		if len(seen) == 2 {
			break
		}
	}
	testutils.Equal(t, 2, len(seen))
	testutils.Equal(t, "b", seen[1])
}

func TestBuiltinValidators(t *testing.T) {
	spec, err := New("test", NewOption("k", "v"))
	if !testutils.NoError(t, err) {
		return
	}
	opt := spec.Get("k")
	testutils.NoError(t, OptionNoopValueValidator(opt))
	testutils.NoError(t, OptionValidatorNotEmpty(opt))

	empty := newOption(vars.EmptyVariable, vars.EmptyVariable, false, 0, "")
	testutils.ErrorIs(t, OptionValidatorNotEmpty(*empty), ErrOption)
}

func TestAddDefaultParserError(t *testing.T) {
	errParse := errors.New("parse failed")
	_, err := New("test", NewOption("k", "v").Parser(func(opt Option, v Value) (Value, error) {
		return v, errParse
	}))
	testutils.ErrorIs(t, err, errParse)
}

func TestValidatorSeesParsedDefault(t *testing.T) {
	spec, err := New("a", NewOption("k", "  X ").
		Parser(func(o Option, v Value) (Value, error) {
			nv, _ := NewValue(strings.TrimSpace(v.String()))
			return nv, nil
		}).
		Validator(func(o Option) error {
			if o.Value().String() != "X" {
				return errors.New("unparsed:" + o.Value().String())
			}
			return nil
		}))
	if !testutils.NoError(t, err) {
		return
	}
	opts, err := spec.Seal()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "X", opts.Get("k").Value().String())
}

func TestBuiltinValidatorsWithSpec(t *testing.T) {
	spec, err := New("test",
		NewOption("k", "v").Validator(OptionValidatorNotEmpty),
		NewOption("n", "v").Validator(OptionNoopValueValidator),
	)
	if !testutils.NoError(t, err) {
		return
	}
	opts, err := spec.Seal()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, opts.Set("k", "x"))
	testutils.ErrorIs(t, opts.Set("k", ""), ErrOption)
	testutils.NoError(t, opts.Set("n", ""))
}

func TestExtendSelfAndMutualDoNotDeadlock(t *testing.T) {
	within := func(t *testing.T, f func()) {
		t.Helper()
		done := make(chan struct{})
		go func() { defer close(done); f() }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("deadlock")
		}
	}

	t.Run("self", func(t *testing.T) {
		s, err := New("app", NewOption("a", "x"))
		if !testutils.NoError(t, err) {
			return
		}
		within(t, func() { testutils.ErrorIs(t, s.Extend(s), ErrOptions) })
	})

	t.Run("mutual", func(t *testing.T) {
		within(t, func() {
			for i := 0; i < 200; i++ {
				a, _ := New("a", NewOption("k", "v"))
				b, _ := New("b", NewOption("k", "v"))
				var wg sync.WaitGroup
				wg.Add(2)
				go func() { defer wg.Done(); _ = a.Extend(b) }()
				go func() { defer wg.Done(); _ = b.Extend(a) }()
				wg.Wait()
			}
		})
	})
}

func TestNilOptionSpec(t *testing.T) {
	t.Run("New", func(t *testing.T) {
		spec, err := New("a", NewOption("x", "1"), nil)
		testutils.Nil(t, spec)
		testutils.ErrorIs(t, err, ErrOption)
	})
	t.Run("Add", func(t *testing.T) {
		spec, err := New("a", NewOption("x", "1"))
		if !testutils.NoError(t, err) {
			return
		}
		err = spec.Add(NewOption("y", "2"), nil)
		testutils.ErrorIs(t, err, ErrOption)
		// the valid spec before the nil one must not have been added
		if !testutils.NoError(t, spec.Add(NewOption("y", "2"))) {
			return
		}
	})
}

func TestExtendSealConcurrent(t *testing.T) {
	for i := 0; i < 50; i++ {
		a, err := New("a")
		if !testutils.NoError(t, err) {
			return
		}
		b, err := New("b", NewOption("k1", "v1"), NewOption("k2", "v2"), NewOption("k3", "v3"))
		if !testutils.NoError(t, err) {
			return
		}

		start := make(chan struct{})
		var wg sync.WaitGroup
		var extendErr error
		var sealErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			extendErr = a.Extend(b)
		}()
		go func() {
			defer wg.Done()
			<-start
			_, sealErr = b.Seal()
		}()
		close(start)
		wg.Wait()

		testutils.NoError(t, sealErr)
		if extendErr != nil {
			testutils.Assert(t, errors.Is(extendErr, ErrOptions), "extend error %v", extendErr)
		}
	}
}

func TestNewInvalidNameErrorShowsName(t *testing.T) {
	for _, name := range []string{"a\x00b", "a\nb"} {
		spec, err := New(name)
		testutils.Assert(t, spec == nil, "spec must be nil for %q", name)
		if !testutils.ErrorIs(t, err, ErrOptions) {
			continue
		}
		testutils.Assert(t, strings.Contains(err.Error(), fmt.Sprintf("name %q", name)),
			"error %q must contain the quoted name %q", err.Error(), name)
	}
}
