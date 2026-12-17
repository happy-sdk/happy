// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2020 The Happy Authors

// Package bexp implements Brace Expansion mechanism to generate arbitrary strings.
// Patterns to be brace expanded take the form of an optional preamble,
// followed by either a series of comma-separated strings or a sequence
// expression between a pair of braces, followed by an optional postscript.
// The preamble is prefixed to each string contained within the braces, and the
// postscript is then appended to each resulting string, expanding left to right.
//
// Brace expansions may be nested. The results of each expanded string are not
// sorted; left to right order is preserved. For example,
//
//	Parse("a{d,c,b}e")
//	[]string{"ade", "ace", "abe"}
//
// Any incorrectly formed brace expansion is left unchanged.
//
// Limits: a pattern whose brace groups nest deeper than 256 levels, or whose
// expansion exceeds one million results, is returned unchanged as a whole.
// Parse time grows faster than linearly with nesting depth, so the depth
// limit keeps a hostile pattern from blocking a goroutine.
//
// More info about Bash Brace Expansion can be found at
// https://www.gnu.org/software/bash/manual/html_node/Brace-Expansion.html
package bexp

import (
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	// ErrEmptyResult representing empty result by parser.
	ErrEmptyResult = errors.New("result is empty")
	// ErrUnchangedBraceExpansion for any incorrectly formed brace expansion
	// where input string is left unchanged.
	ErrUnchangedBraceExpansion = errors.New("brace expansion left unchanged")
	// ErrEmptyElement is returned by MkdirAll when an expansion contains an
	// empty path, in which case nothing is created.
	ErrEmptyElement = errors.New("expansion has an empty path element")
	// ErrSequenceTooLarge describes an expansion exceeding maxSequenceExpansion
	// elements, either a single sequence or the cross product of several
	// brace groups. The matching brace expansion is left unchanged,
	// consistent with other malformed input. Parse does not return it; the
	// over-limit pattern comes back unchanged, so ParseValid reports
	// ErrUnchangedBraceExpansion and MkdirAll creates one directory named
	// after the pattern.
	ErrSequenceTooLarge = errors.New("sequence expansion exceeds maximum allowed size")
)

// maxSequenceExpansion caps the number of elements a single numeric or
// alphabetic sequence expression (e.g. {0..999999999}) may expand to, and
// the number of results of any one brace group combined with what follows it
// (e.g. {1..100}{1..100}{1..100}{1..100}).
// Without this limit a wide range combined with a small/zero step can
// allocate unbounded memory. The chosen value comfortably covers realistic
// use (e.g. directory/file listing patterns) while keeping worst case
// memory use bounded.
const maxSequenceExpansion = 1_000_000

// maxNestingDepth caps how deeply brace groups may be nested. Parse time and
// call stack depth grow with nesting, so a pattern of a few tens of KB such
// as "{a,{a,{a,...b}}}" could block for seconds. A pattern nested deeper than
// this is left unchanged, like any other over-limit pattern. Realistic use
// nests a handful of levels.
const maxNestingDepth = 256

const (
	// token version.
	tv        = "\u0000v3"
	escSlash  = tv + "SLASH\u0000"
	escOpen   = tv + "OPEN\u0000"
	escClose  = tv + "CLOSE\u0000"
	escComma  = tv + "COMMA\u0000"
	escPeriod = tv + "PERIOD\u0000"
	// escNul stands for a literal NUL of the input. No token starts with it,
	// so a NUL in the input can never be read as the start of a token.
	escNul = "\u0000Z"
)

// BraceExpansion represents bash style brace expansion.
type BraceExpansion []string

// Parse string expresion into BraceExpansion result.
//
// Deviation from bash brace expansion: in a character sequence such as
// {Z..a} the element for code point 0x5C (a backslash) is the empty string.
// Bash itself expands that element to a bare backslash, but it is an unquoted
// escape character in the shell word, so quote removal drops it and the word
// that the shell finally yields is empty (try printf '[%s]' {Z..a}). Parse
// returns what the shell yields, so results stay equal to bash output and
// never contain a lone escape character.
func Parse(expr string) []string {
	if expr == "" {
		return []string{""}
	}
	// escape a leading {} for case {},a}b / a{},b}c
	if strings.HasPrefix(expr, "{}") {
		expr = "\\{\\}" + expr[2:]
	}

	escaped := escapeBraces(expr)
	if nestingDepth(escaped) > maxNestingDepth {
		return []string{expr}
	}

	expanded, ok := expand(escaped, true)
	if !ok {
		// over the result limit: leave the whole pattern unchanged
		return []string{expr}
	}
	res := mapArray(expanded, unescapeBraces)

	if len(res) == 0 && len(expr) > 0 {
		return []string{""}
	}
	return res
}

// nestingDepth returns the deepest level of open braces in an escaped string.
// Unmatched closing braces do not lower the level below zero.
func nestingDepth(str string) int {
	depth, deepest := 0, 0
	for i := 0; i < len(str); i++ {
		switch str[i] {
		case '{':
			depth++
			deepest = max(deepest, depth)
		case '}':
			if depth > 0 {
				depth--
			}
		}
	}
	return deepest
}

// ParseValid is for convienience to get errors on input:
// 1. ErrEmptyResult when provided string is empty
// When working with Brace Expansions this method is for convinience to handle
// only empty string as errors in your program.
// Note that even then it is actually not invalid. As Brace Expansion docs say:
// "Any incorrectly formed brace expansion is left unchanged.".
//
// 2. ErrUnchangedBraceExpansion when provided string was left unchanged
// Result will always be `BraceExpansion` with min len 1 to satisfy
// "Any incorrectly formed brace expansion is left unchanged.".
func ParseValid(expr string) (res []string, err error) {
	res = Parse(expr)

	if len(res) == 1 && res[0] == "" {
		return res, ErrEmptyResult
	}

	if len(res) == 1 && res[0] == expr {
		return res, ErrUnchangedBraceExpansion
	}

	return res, err
}

// MkdirAll calls os.MkdirAll on each path from provided string
// to create a directory tree from brace expansion.
// Error can be ErrEmptyResult if parsing provided str results no paths,
// ErrEmptyElement or first error of os.MkdirAll.
//
// An empty path element, such as the backslash element of {Z..a}, is
// rejected, not skipped: every element is checked before anything is
// created, so an expression with an empty element creates nothing and the
// error names the element by its position. An element that only ends in a
// separator, such as "x/" from "x/{Z..a}", is not empty.
func MkdirAll(expr string, perm os.FileMode) error {
	p, err := ParseValid(expr)
	if err != nil && !errors.Is(err, ErrUnchangedBraceExpansion) {
		return err
	}
	for i, dir := range p {
		if dir == "" {
			return fmt.Errorf("%w: element %d of %d in %q", ErrEmptyElement, i+1, len(p), expr)
		}
	}
	for _, dir := range p {
		if err := os.MkdirAll(dir, perm); err != nil {
			return err
		}
	}
	return nil
}

// String calls strings.Join(b, " ") and returns resulting string.
func (b BraceExpansion) String() string {
	return strings.Join(b, " ")
}

// Result is convience to get result as string slice.
func (b BraceExpansion) Result() []string {
	return b
}

func parseCommaParts(str string) []string {
	if str == "" {
		return []string{""}
	}
	parts := []string{}
	m := Balanced("{", "}", str)
	if !m.Valid {
		return strings.Split(str, ",")
	}
	pre := m.Pre
	body := m.Body
	post := m.Post
	p := strings.Split(pre, ",")

	p[len(p)-1] += "{" + body + "}"
	postParts := parseCommaParts(post)
	if len(post) > 0 {
		p[len(p)-1] += postParts[0]
		p = append(p, postParts[1:]...)
	}
	parts = append(parts, p...)
	return parts
}

var (
	numericSequenceRegex = regexp.MustCompile(`^-?\d+\.\.-?\d+(?:\.\.-?\d+)?$`)
	alphaSequenceRegex   = regexp.MustCompile(`^[a-zA-Z]\.\.[a-zA-Z](?:\.\.-?\d+)?$`)
	commaInBracesRegex   = regexp.MustCompile(`,.*\}`)
)

// expand expands str. ok is false when any level, however deeply nested,
// would exceed maxSequenceExpansion results; the caller must then leave the
// whole pattern unchanged rather than use a partially expanded result.
func expand(str string, isTop bool) (res []string, ok bool) {
	m := Balanced("{", "}", str)

	if !m.Valid {
		return []string{str}, true
	}

	isDollar := strings.HasSuffix(m.Pre, "$")
	isNumericSequence := numericSequenceRegex.MatchString(m.Body)
	isAlphaSequence := alphaSequenceRegex.MatchString(m.Body)
	isSequence := isNumericSequence || isAlphaSequence
	isOptions := strings.Contains(m.Body, ",")

	if !isDollar && !isSequence && !isOptions {
		if commaInBracesRegex.MatchString(m.Post) {
			return expand(m.Pre+"{"+m.Body+escClose+m.Post, isTop)
		}
		return []string{str}, true
	}

	var post []string
	if len(m.Post) > 0 {
		post, ok = expand(m.Post, false)
		if !ok {
			return nil, false
		}
	} else {
		post = []string{""}
	}

	if isDollar {
		var expansions []string
		for _, p := range post {
			expansions = append(expansions, m.Pre+"{"+m.Body+"}"+p)
		}
		return expansions, true
	}

	var n, n2 []string
	if isSequence {
		n = strings.Split(m.Body, "..")
		if len(n) == 3 {
			trimmed := strings.TrimLeft(n[2], "0")
			if trimmed == "" {
				// Step was "0", "00", etc. A zero step has no well defined
				// meaning (it would never reach the end of the range), so
				// treat it like any other malformed sequence and leave the
				// brace expansion unchanged instead of panicking.
				return []string{str}, true
			}
			n[2] = trimmed
		}
		n2, ok = expandSequence(n, isAlphaSequence)
		if !ok {
			return []string{str}, true
		}
	} else {
		n = parseCommaParts(m.Body)
		if len(n) == 1 {
			inner, ok := expand(n[0], false)
			if !ok {
				return nil, false
			}
			n = mapArray(inner, embrace)
		}
		n2, ok = concatMap(n, func(el string) ([]string, bool) { return expand(el, false) })
		if !ok {
			return nil, false
		}
	}

	return expandToExpansionSlice(n2, post, m.Pre, isTop, isSequence)
}

// expandSequence expands a numeric or alphabetic sequence expression into
// its individual elements. ok is false when the expansion would exceed
// maxSequenceExpansion elements, in which case the caller should leave the
// originating brace expansion unchanged rather than allocate unbounded
// memory.
func expandSequence(n []string, isAlphaSequence bool) (result []string, ok bool) {
	x, okx := sequenceBound(n[0], isAlphaSequence)
	y, oky := sequenceBound(n[1], isAlphaSequence)
	if !okx || !oky {
		return nil, false
	}
	width := max(len(n[0]), len(n[1]))

	incr := uint64(1)
	if len(n) == 3 {
		step, ok := sequenceBound(n[2], false)
		if !ok {
			return nil, false
		}
		if step == 0 {
			// "-0", "-00", etc. parse to zero as well; see expand.
			return nil, false
		}
		incr = absUint64(step)
	}

	count := sequenceLen(x, y, incr)
	if count > maxSequenceExpansion {
		return nil, false
	}

	pad := some(n, isPadded)

	n2 := make([]string, 0, count)

	// The loop is count based and i is advanced with wrapping arithmetic,
	// so it cannot run past y even when x+incr overflows int64.
	i := x
	for k := uint64(0); k < count; k++ {
		var c string
		if isAlphaSequence {
			c = string(rune(i))
			if c == "\\" {
				c = ""
			}
		} else {
			c = expandNonAlphaSequence(i, width, pad)
		}
		n2 = append(n2, c)
		if y < x {
			i -= int64(incr) //nolint: gosec // wraps only after the last element
		} else {
			i += int64(incr) //nolint: gosec // wraps only after the last element
		}
	}
	return n2, true
}

// absUint64 returns |v| as uint64, which is also correct for math.MinInt64.
func absUint64(v int64) uint64 {
	if v < 0 {
		return -uint64(v)
	}
	return uint64(v)
}

// sequenceLen returns the number of elements a sequence from x to y
// (inclusive) with the given step magnitude would produce. The distance is
// computed in uint64 so it cannot overflow. A zero step is treated as 1.
func sequenceLen(x, y int64, incr uint64) uint64 {
	if incr == 0 {
		incr = 1
	}
	var diff uint64
	if y >= x {
		diff = uint64(y) - uint64(x)
	} else {
		diff = uint64(x) - uint64(y)
	}
	steps := diff / incr
	if steps == math.MaxUint64 {
		// diff/incr + 1 would wrap; saturate (any value above the cap works).
		return math.MaxUint64
	}
	return steps + 1
}

func expandNonAlphaSequence(i int64, width int, pad bool) string {
	c := strconv.FormatInt(i, 10) //nolint: gomnd
	if pad {
		var need = width - len(c)
		if need > 0 {
			var z = strings.Join(make([]string, need+1), "0")
			if i < 0 {
				c = "-" + z + c[1:]
			} else {
				c = z + c
			}
		}
	}
	return c
}

// expandToExpansionSlice builds the cross product of n2 and post. ok is false
// when the product would exceed maxSequenceExpansion results; the caller then
// leaves the brace expansion unchanged. The size is checked before anything
// is allocated.
func expandToExpansionSlice(n2, post []string, pre string, isTop, isSequence bool) (res []string, ok bool) {
	if len(n2) > 0 && len(post) > maxSequenceExpansion/len(n2) {
		return nil, false
	}
	expansions := []string{}
	for j := 0; j < len(n2); j++ {
		for k := 0; k < len(post); k++ {
			expansion := pre + n2[j] + post[k]
			if !isTop || isSequence || expansion != "" {
				expansions = append(expansions, expansion)
			}
		}
	}
	return expansions, true
}

// concatMap concatenates fn results. ok is false when the total would exceed
// maxSequenceExpansion elements.
func concatMap(xs []string, fn func(el string) ([]string, bool)) (res []string, ok bool) {
	res = []string{}
	for i := 0; i < len(xs); i++ {
		x, fok := fn(xs[i])
		if !fok {
			return nil, false
		}
		if len(res)+len(x) > maxSequenceExpansion {
			return nil, false
		}
		res = append(res, x...)
	}
	return res, true
}

func some(arr []string, fn func(el string) bool) bool {
	for _, v := range arr {
		if fn(v) {
			return true
		}
	}
	return false
}

func mapArray(arr []string, call func(str string) string) []string {
	ret := []string{}
	for _, v := range arr {
		ret = append(ret, call(v))
	}
	return ret
}

func max(x, y int) int {
	if x > y {
		return x
	}
	return y
}

// isPadded reports whether string starts zero left padded number.
// e.g (-?) 00, 01, 0001, -01 etc.
// Current implementation is dropin replacement to
// regexp.MustCompile(`^-?0\d`).Match([]byte(el)) and is about 15x faster.
func isPadded(el string) bool {
	if len(el) < 2 {
		return false
	}
	if !strings.HasPrefix(el, "0") && !strings.HasPrefix(el, "-0") {
		return false
	}
	test := strings.TrimLeft(el, "-")[1:]
	if test == "" {
		return false
	}

	return unicode.IsNumber(rune(test[0]))
}

func embrace(str string) string {
	return "{" + str + "}"
}

// sequenceBound converts a sequence bound or step to int64. Alpha sequences
// use the code of the first byte for single letters. A numeric value that does
// not fit int64 yields ok=false so the expansion is left unchanged.
func sequenceBound(str string, alpha bool) (int64, bool) {
	v, err := strconv.ParseInt(str, 10, 64)
	if err == nil {
		return v, true
	}
	if alpha && str != "" {
		return int64(str[0]), true
	}
	return 0, false
}

// escapeBraces is cheaper strings.NewReplacer to escape braces
//
// var escapeBraces = strings.NewReplacer(
//
//	"\\\\", escSlash,
//	"\\{", escOpen,
//	"\\}", escClose,
//	"\\,", escComma,
//	"\\.", escPeriod,
//
// )
//
// escapeBraces.Replace(str).
func escapeBraces(str string) string {
	str = sliceAndJoin(str, escNul, "\u0000")
	return sliceAndJoin(
		sliceAndJoin(
			sliceAndJoin(
				sliceAndJoin(
					sliceAndJoin(str, escSlash, "\\\\"), escOpen, "\\{"), escClose, "\\}"), escComma, "\\,"), escPeriod, "\\.")
}

// unescapeBraces is cheaper strings.NewReplacer to escape braces
// var unescapeBraces = strings.NewReplacer(
//
//	escSlash, "",
//	escOpen, "{",
//	escClose, "}",
//	escComma, ",",
//	escPeriod, ".",
//
// ).
func unescapeBraces(str string) string {
	str = sliceAndJoin(
		sliceAndJoin(
			sliceAndJoin(
				sliceAndJoin(
					sliceAndJoin(str, "\\", escSlash), "{", escOpen), "}", escClose), ",", escComma), ".", escPeriod)
	return sliceAndJoin(str, "\u0000", escNul)
}

// sliceAndJoin replaces separators
// return strings.Join(strings.Split(str, slice), join).
func sliceAndJoin(str, join, slice string) string {
	return strings.ReplaceAll(str, slice, join)
}
