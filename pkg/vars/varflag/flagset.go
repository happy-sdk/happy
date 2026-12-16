// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package varflag

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/happy-sdk/happy/pkg/vars"
)

// FlagSet holds collection of flags for parsing
// e.g. global, sub command or custom flag collection.
type FlagSet struct {
	mu      sync.RWMutex
	name    string
	argn    int
	present bool
	flags   []Flag
	sets    []Flags
	args    []vars.Value
	pos     int
	parsed  bool
	aliases map[string]string
}

var ErrInvalidFlagSetName = errors.New("invalid flag set name")

// NewFlagSet is wrapper to parse flags together.
// e.g. under specific command. Where "name" is command name
// to search before parsing the flags under this set.
// argsn is number of command line arguments allowed within this set.
// If argsn is -gt 0 then parser will stop after finding argsn+1 argument
// which is not a flag.
func NewFlagSet(name string, argn int) (*FlagSet, error) {
	if name == "/" {
		name = filepath.Base(os.Args[0])
	} else if !ValidFlagName(name) {
		return nil, fmt.Errorf("%w: %q is not valid name for flag set", ErrInvalidFlagSetName, name)
	}
	return &FlagSet{
		name:    name,
		argn:    argn,
		aliases: make(map[string]string),
	}, nil
}

func SetArgcMax(flags Flags, max int) error {
	s, ok := flags.(*FlagSet)
	if !ok {
		return fmt.Errorf("%w: can not call SetArgcMax for %T", ErrFlag, flags)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.parsed {
		return fmt.Errorf("%w: %s", ErrFlagAlreadyParsed, s.name)
	}
	s.argn = max
	return nil
}

// Name returns name of the flag set.
func (s *FlagSet) Name() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.name
}

// Len returns nuber of flags in set.
func (s *FlagSet) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.flags)
}

// Add flag to flag set.
func (s *FlagSet) Add(flag ...Flag) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, f := range flag {
		_, err := s.get(f.Name())
		if !errors.Is(err, ErrNoNamedFlag) {
			return fmt.Errorf("%w: %s", ErrFlagExists, f.Name())
		}
		if err := s.checkAliasShadowing(f); err != nil {
			return err
		}
		f.AttachTo(s.name)
		for _, alias := range f.Aliases() {
			s.aliases[alias] = f.Name()
		}
	}

	s.flags = append(s.flags, flag...)
	return nil
}

// Get flag of current set.
func (s *FlagSet) Get(name string) (Flag, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.get(name)
}
func (s *FlagSet) get(name string) (Flag, error) {
	for _, f := range s.flags {
		if f.Name() == name {
			return f, nil
		}
	}
	return nil, ErrNoNamedFlag
}

// AddSet adds flag set.
func (s *FlagSet) AddSet(set ...Flags) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sets = append(s.sets, set...)
	return nil
}

// GetActiveSets returns this set followed by all present subsets, recursively.
func (s *FlagSet) GetActiveSets() []Flags {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var tree []Flags
	tree = append(tree, s)
	if s.Present() {
		for _, set := range s.sets {
			if set.Present() {
				tree = append(tree, set.GetActiveSets()...)
			}
		}
	}

	return tree
}

// Pos returns flagset position from it's parent.
func (s *FlagSet) Pos() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pos
}

// Present returns true if this set was parsed.
func (s *FlagSet) Present() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.present
}

// Args returns parsed arguments for this flag set.
func (s *FlagSet) Args() []vars.Value {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.args
}

// AcceptsArgs reports whether this flag set accepts positional arguments.
func (s *FlagSet) AcceptsArgs() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.argn > 0
}

// Flags returns slice of flags in this set.
func (s *FlagSet) Flags() []Flag {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.flags
}

// Sets retruns subsets of flags under this flagset.
func (s *FlagSet) Sets() []Flags {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sets
}

// Parse all flags recursively.
func (s *FlagSet) Parse(args []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.parsed {
		return fmt.Errorf("%w: %s", ErrFlagAlreadyParsed, s.name)
	}
	s.parsed = true

	var currargs []string
	if s.name != "*" && s.name != filepath.Base(os.Args[0]) {
		head, _ := splitTerminator(args)
		for i, arg := range head {
			if arg == s.name {
				s.pos = i
				currargs = args[i:]
				s.present = true
				break
			}
		}
	} else {
		currargs = args
		// root cmd is always considered as present
		s.present = true
	}

	// if set is not present it is not an error
	if !s.present {
		return nil
	}

	// Everything after a bare "--" is positional: flags are parsed and
	// consumed from the part before it only.
	flagargs, tail := splitTerminator(currargs)

	// first parse flags for current set
	for _, gflag := range s.flags {
		_, err := gflag.Parse(flagargs)
		if err != nil && !errors.Is(err, ErrFlagAlreadyParsed) {
			return fmt.Errorf("%s %w", s.name, err)
		}
		// this flag need to be removed from sub command args
		if gflag.Present() {
			flagargs = slicediff(flagargs, gflag.Input())
		}
	}
	currargs = flagargs
	if tail != nil {
		currargs = append(append([]string{}, flagargs...), terminator)
		currargs = append(currargs, tail...)
	}

	// Parse flags for sets. A command name can legitimately repeat
	// elsewhere in the tree (e.g. two different subcommands both having
	// their own "info" child), so we must not let each set independently
	// scan the whole remaining argv for its own name -- that would let a
	// set whose name merely occurs *somewhere* later in argv shadow the
	// set that the argv actually addresses. Instead we scan currargs once,
	// left to right, and dispatch to whichever direct child's name is the
	// first one encountered; every earlier or unrelated occurrence of some
	// other set's name deeper in argv is irrelevant.
	if set := s.firstMatchingSet(currargs); set != nil {
		if err := set.Parse(currargs); err != nil {
			return err
		}
	}

	// since we did not have errors we can look up args
	return s.extractArgs(currargs)
}

// firstMatchingSet returns the direct child set whose name is the first
// (left-to-right) token match in args, or nil if none of the direct
// children's names occur in args at all.
func (s *FlagSet) firstMatchingSet(args []string) Flags {
	args, _ = splitTerminator(args)
	for _, arg := range args {
		for _, set := range s.sets {
			if arg == set.Name() {
				return set
			}
		}
	}
	return nil
}

func (s *FlagSet) extractArgs(args []string) error {
	if len(args) == 0 {
		return nil
	}

	// Tokens after a bare "--" are positional, never flags or subcommands.
	args, tail := splitTerminator(args)
	if len(args) == 0 && tail == nil {
		return nil
	}

	// rm subcmds
includessubset:
	for _, set := range s.sets {
		if set.Present() {
			for i, arg := range args {
				if arg == set.Name() {
					args = args[:i]
					if i == 0 {
						return nil
					}
					// there is no args for current set since
					// there is sub set which was first arg
					break includessubset
				}
			}
		}
	}

	// Drop this set's own leading identifier token, by position, not by
	// value: a positional argument whose value happens to equal s.name (or
	// os.Args[0]) must still be kept, not stripped as if it were another
	// occurrence of the identifier.
	sargs := args
	if len(args) > 0 && (args[0] == s.name || args[0] == os.Args[0]) {
		sargs = args[1:]
	}

	if s.argn == 0 {
		if len(sargs) > 0 {
			if looksLikeFlag(sargs[0]) {
				return fmt.Errorf("%w: %s does not accept flag %s", ErrInvalidArguments, s.name, sargs[0])
			}
			return errors.Join(ErrInvalidArguments, ErrInvalidCommandOrArgs.WithArgs("name", s.name, "arg", sargs[0]))
		}
		if len(tail) > 0 {
			return errors.Join(ErrInvalidArguments, ErrInvalidCommandOrArgs.WithArgs("name", s.name, "arg", tail[0]))
		}
	}

	for _, arg := range sargs {
		// A leftover token that looks like a flag (and isn't a negative
		// number, which is a legitimate positional value) was never
		// consumed by any known flag above, so it's an unknown flag --
		// not a positional argument. Without this check it was silently
		// accepted as one, defeating typo protection for any command that
		// accepts at least one positional argument.
		if looksLikeFlag(arg) {
			return fmt.Errorf("%w: %s does not accept flag %s", ErrInvalidArguments, s.name, arg)
		}
		if ok, err := s.appendArg(arg); err != nil || !ok {
			return err
		}
	}
	for _, arg := range tail {
		if ok, err := s.appendArg(arg); err != nil || !ok {
			return err
		}
	}
	return nil
}

// appendArg stores arg as positional argument. It reports false when the
// set accepts no more arguments.
func (s *FlagSet) appendArg(arg string) (bool, error) {
	if s.argn != -1 && len(s.args) > s.argn {
		return false, nil
	}
	a, err := vars.NewValue(arg)
	if err != nil {
		return false, err
	}
	s.args = append(s.args, a)
	return true, nil
}

// terminator ends flag parsing: every token after it is positional.
const terminator = "--"

// splitTerminator splits args at the first bare "--". tail is nil when there
// is no terminator and non-nil (possibly empty) when there is one.
func splitTerminator(args []string) (head, tail []string) {
	for i, a := range args {
		if a == terminator {
			return args[:i], append([]string{}, args[i+1:]...)
		}
	}
	return args, nil
}

// looksLikeFlag reports whether s is shaped like a CLI flag (e.g. "-v" or
// "--verbose") rather than a positional argument. A leading "-" followed by
// a valid number (e.g. "-5", "-3.14") is treated as a negative numeric
// value, not a flag.
func looksLikeFlag(s string) bool {
	if !strings.HasPrefix(s, "-") || s == "-" || s == "--" {
		return false
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return false
	}
	return true
}

func (s *FlagSet) checkAliasShadowing(flag Flag) error {
	if flag.Aliases() == nil {
		return nil
	}
	for _, alias := range flag.Aliases() {
		if flagName, ok := s.aliases[alias]; ok && flag.Name() != flagName {
			return fmt.Errorf("%w: --%s alias -%s shadows --%s alias --%s", ErrAliasShadow, flag.Name(), alias, flagName, alias)
		}
	}
	return nil
}
