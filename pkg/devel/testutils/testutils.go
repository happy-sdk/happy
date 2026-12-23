// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package testutils

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// TestingIface is an interface wrapper for
// *testing.T, *testing.B, *testing.F
type TestingIface interface {
	Errorf(format string, args ...any)
	Name() string
	Helper()
}

// NoError asserts that a function returned no error (i.e. `nil`).
//
//	  actualObj, err := SomeFunction()
//	  if testutils.NoError(t, err) {
//		   testutils.Equal(t, expectedObj, actualObj)
//	  }
func NoError(ti TestingIface, err error, msgAndArgs ...any) bool {
	if err != nil {
		ti.Helper()
		return fail(ti, fmt.Sprintf("received unexpected error:\n%+v", err), msgAndArgs...)
	}
	return true
}

// Error assert that err != nil
func Error(tt TestingIface, err error, msgAndArgs ...any) bool {
	if err == nil {
		tt.Helper()
		return fail(tt, "an error is expected but got nil.", msgAndArgs...)
	}

	return true
}

// ErrorIs asserts that errors.Is(err, target) returns true, meaning target is in err's chain.
func ErrorIs(tt TestingIface, err, target error, msgAndArgs ...any) bool {
	tt.Helper()

	if errors.Is(err, target) {
		return true
	}

	// Build the expected and actual error chain for the failure message.
	var expectedText string
	if target != nil {
		expectedText = target.Error()
	} else {
		expectedText = "<nil>"
	}

	chain := buildErrorChainString(err)

	return fail(tt, fmt.Sprintf("Target error should be in err chain:\nexpected: %q\ngot chain: %s", expectedText, chain), msgAndArgs...)
}

// Equal asserts that got equals want. The expected value comes first. Types
// that cannot be compared with == fail the assertion; use EqualAny for them.
//
//	testutils.Equal(t, "hello", "hello")
func Equal[V comparable](tt TestingIface, want, got V, msgAndArgs ...any) bool {
	tt.Helper()
	return equal(tt, want, got, msgAndArgs...)
}
func equal[V comparable](tt TestingIface, want, got V, msgAndArgs ...any) bool {
	tt.Helper()
	if name, bad := uncomparable(want, got); bad {
		return failUncomparable(tt, name, msgAndArgs...)
	}
	if got != want {
		return fail(tt, fmt.Sprintf("Not equal: \n"+
			"want: %s\n"+
			"got  : %s", truncateV(want), truncateV(got)), msgAndArgs...)
	}
	return true
}

// uncomparable reports the first of vals whose dynamic type cannot be compared
// with ==, which would panic at run time. V may be an interface type holding
// such a value.
func uncomparable(vals ...any) (string, bool) {
	for _, v := range vals {
		if v == nil {
			continue
		}
		if rt := reflect.TypeOf(v); !rt.Comparable() || !comparableValue(reflect.ValueOf(v)) {
			return rt.String(), true
		}
	}
	return "", false
}

// comparableValue reports whether == on v is free of run-time panics: a
// comparable struct or array type may still hold an uncomparable dynamic value
// in an interface field.
func comparableValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Interface:
		return v.IsNil() || (v.Elem().Type().Comparable() && comparableValue(v.Elem()))
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if !comparableValue(v.Field(i)) {
				return false
			}
		}
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if !comparableValue(v.Index(i)) {
				return false
			}
		}
	}
	return true
}

func failUncomparable(tt TestingIface, name string, msgAndArgs ...any) bool {
	tt.Helper()
	return fail(tt, fmt.Sprintf("uncomparable type %s, use EqualAny", name), msgAndArgs...)
}

// HasPrefix asserts that s begins with prefix.
func HasPrefix(tt TestingIface, s, prefix string, msgAndArgs ...any) bool {
	tt.Helper()
	if !strings.HasPrefix(s, prefix) {
		return fail(tt, fmt.Sprintf("Does not have prefix: \n"+
			"expected: %s\n"+
			"actual  : %s", truncateV(prefix), truncateV(s)), msgAndArgs...)
	}
	return true
}

// HasSuffix asserts that s ends with suffix.
func HasSuffix(tt TestingIface, s, suffix string, msgAndArgs ...any) bool {
	tt.Helper()
	if !strings.HasSuffix(s, suffix) {
		return fail(tt, fmt.Sprintf("Does not have suffix: \n"+
			"expected: %s\n"+
			"actual  : %s", truncateV(suffix), truncateV(s)), msgAndArgs...)
	}
	return true
}

// NotEqual asserts that got differs from want. The expected value comes
// first. Types that cannot be compared with == fail the assertion.
func NotEqual[V comparable](tt TestingIface, want, got V, msgAndArgs ...any) bool {
	tt.Helper()
	if name, bad := uncomparable(want, got); bad {
		return failUncomparable(tt, name, msgAndArgs...)
	}
	if got == want {
		return fail(tt, fmt.Sprintf("Equal: \n"+
			"expected: %s != %s", truncateV(want), truncateV(got)), msgAndArgs...)
	}
	return true
}

// EqualAny asserts that got equals want, for types Equal cannot take. The
// expected value comes first. Values are compared with reflect.DeepEqual,
// except []byte, which uses bytes.Equal; a nil slice is not equal to an empty
// one. The assertion fails if want or got is a func.
func EqualAny(tt TestingIface, want, got any, msgAndArgs ...any) bool {
	tt.Helper()
	if err := validateEqualArgs(want, got); err != nil {
		return fail(tt, fmt.Sprintf("Invalid operation: %#v == %#v (%s)",
			want, got, err), msgAndArgs...)
	}

	if !ObjectsAreEqual(want, got) {
		want, got = formatUnequalValues(want, got)
		return fail(tt, fmt.Sprintf("Not equal: \n"+
			"expected: %s\n"+
			"actual  : %s", want, got), msgAndArgs...)
	}

	return true

}

// EqualAnyf is EqualAny with msg as a format string for args.
func EqualAnyf(tt TestingIface, want, got any, msg string, args ...any) bool {
	tt.Helper()
	return EqualAny(tt, want, got, append([]any{msg}, args...)...)
}

// Assert checks that the specified condition is true, failing the test if false.
//
// Example:
//
//	testutils.Assert(t, x > 0, "x should be positive, got %d", x)
func Assert(tt TestingIface, condition bool, msgAndArgs ...any) bool {
	tt.Helper()
	if !condition {
		return fail(tt, "Assertion failed", msgAndArgs...)
	}
	return true
}

// True asserts that the specified value is true.
//
//	testutils.True(t, myBool, "myBool should be true")
func True(tt TestingIface, value bool, msgAndArgs ...any) bool {
	tt.Helper()
	return Assert(tt, value, msgAndArgs...)
}

// False asserts that the specified value is false.
//
//	testutils.False(t, myBool, "myBool should be false")
func False(tt TestingIface, value bool, msgAndArgs ...any) bool {
	tt.Helper()
	return Assert(tt, !value, msgAndArgs...)
}

// NotNil asserts that the specified value is not nil.
//
//	testutils.NotNil(t, &val)
func NotNil(tt TestingIface, value any, msgAndArgs ...any) bool {
	if isNil(value) {
		tt.Helper()
		return fail(tt, "Should not be <nil>", msgAndArgs...)
	}
	return true
}

// Nil asserts that the specified value is nil.
func Nil(tt TestingIface, value any, msgAndArgs ...any) bool {
	if !isNil(value) {
		tt.Helper()
		return fail(tt, "Should be <nil>", msgAndArgs...)
	}
	return true
}

// isNil checks if a value is nil, handling both untyped nil and typed nil pointers/interfaces
func isNil(value any) bool {
	if value == nil {
		return true
	}

	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

type length interface {
	Len() int
}

// Len asserts that the specified value has the expected length.
func Len(tt TestingIface, value any, expected int, msgAndArgs ...any) bool {
	tt.Helper()

	if value == nil {
		return fail(tt, "Value should not be nil", msgAndArgs...)
	}

	var got int
	switch v := value.(type) {
	case length:
		// A typed nil pointer implementing Len would panic when called.
		if isNil(value) {
			return fail(tt, "Value should not be nil", msgAndArgs...)
		}
		got = v.Len()
	default:
		// Use reflection to check if value is a slice, map, string, array, or channel
		val := reflect.ValueOf(v)
		switch val.Kind() {
		case reflect.Slice, reflect.Map, reflect.String, reflect.Array, reflect.Chan:
			got = val.Len()
		default:
			return fail(tt, fmt.Sprintf("Type %T does not support length checking", value), msgAndArgs...)
		}
	}

	if expected != got {
		return fail(tt, fmt.Sprintf("Expected length %d, got %d", expected, got), msgAndArgs...)
	}
	return true
}

// KeyValErrorMsg formats key and val as "key(k) = val(v)", for use as an
// assertion message.
func KeyValErrorMsg(key string, val any) string {
	return fmt.Sprintf("key(%v) = val(%v)", key, val)
}

// ownFile is the path of this source file, used to recognise frames that
// belong to this package's own implementation.
var _, ownFile, _, _ = runtime.Caller(0)

// isOwnSource reports whether file is a non-test source file of this package.
func isOwnSource(file string) bool {
	return !strings.HasSuffix(file, "_test.go") &&
		filepath.Dir(file) == filepath.Dir(ownFile)
}

// callerInfo returns an array of strings containing the file and line number
// of each stack frame leading from the current test to the assert call that
// failed.
//
// CallerInfo is necessary because the assert functions use the testing object
// internally, causing it to print the file:line of the assert method, rather than where
// the problem actually occurred in calling code.
func callerInfo() []string {

	var pc uintptr
	var ok bool
	var file string
	var line int
	var name string

	callers := []string{}
	for i := 0; ; i++ {
		pc, file, line, ok = runtime.Caller(i)
		if !ok {
			// The breaks below failed to terminate the loop, and we ran off the
			// end of the call stack.
			break
		}

		// This is a huge edge case, but it will panic if this is the case, see #180
		if file == "<autogenerated>" {
			break
		}

		f := runtime.FuncForPC(pc)
		if f == nil {
			break
		}
		name = f.Name()

		// testing.tRunner is the standard library function that calls
		// tests. Subtests are called directly by tRunner, without going through
		// the Test/Benchmark/Example function that contains the t.Run calls, so
		// with subtests we should break when we hit tRunner, without adding it
		// to the list of callers.
		if name == "testing.tRunner" {
			break
		}

		if !isOwnSource(file) {
			callers = append(callers, fmt.Sprintf("%s:%d", file, line))
		}

		// Drop the package
		segments := strings.Split(name, ".")
		name = segments[len(segments)-1]
		if isTest(name, "Test") ||
			isTest(name, "Benchmark") ||
			isTest(name, "Example") {
			break
		}
	}

	return callers
}

func fail(tt TestingIface, failureMessage string, msgAndArgs ...any) bool {
	tt.Helper()
	content := []labeledContent{
		{"Error Trace", strings.Join(callerInfo(), "\n\t\t\t")},
		{"Error", failureMessage},
		{"Test", tt.Name()},
	}

	msg := message(msgAndArgs...)
	if msg != "" {
		content = append(content, labeledContent{"Messages", msg})
	}
	tt.Errorf("\n%s", ""+labeledOutput(content...))
	return false
}

// isTest tells whether name looks like a test (or benchmark, according to prefix).
// It is a Test (say) if there is a character after Test that is not a lower-case letter.
// We don't want TesticularCancer.
func isTest(name, prefix string) bool {
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	if len(name) == len(prefix) { // "Test" is ok
		return true
	}
	r, _ := utf8.DecodeRuneInString(name[len(prefix):])
	return !unicode.IsLower(r)
}

func message(args ...any) string {
	if len(args) == 0 || args == nil {
		return ""
	}
	if len(args) == 1 {
		msg := args[0]
		if msgAsStr, ok := msg.(string); ok {
			return msgAsStr
		}
		return fmt.Sprintf("%+v", msg)
	}
	// More than one argument: the first is a format string if it is a string,
	// otherwise there is nothing to format, so print all of them.
	if format, ok := args[0].(string); ok {
		return fmt.Sprintf(format, args[1:]...)
	}
	// Copy so vet does not infer message as a fmt.Print wrapper; its callers
	// legitimately pass format strings.
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = fmt.Sprint(a)
	}
	return strings.Join(parts, " ")
}

type labeledContent struct {
	label   string
	content string
}

// labeledOutput returns a string consisting of the provided labeledContent.
// Each labeled output is appended in the following manner:
//
//	\t{{label}}:{{align_spaces}}\t{{content}}\n
//
// The initial carriage return is required to undo/erase any padding
// added by testing.T.Errorf. The "\t{{label}}:" is for the label.
// If a label is shorter than the longest label provided, padding
// spaces are added to make all the labels match in length. Once this
// alignment is achieved, "\t{{content}}\n" is added for the output.
//
// If the content of the labeledOutput contains line breaks,
// the subsequent lines are aligned so that they start at
// the same location as the first line.
func labeledOutput(content ...labeledContent) string {
	longestLabel := 0
	for _, v := range content {
		if len(v.label) > longestLabel {
			longestLabel = len(v.label)
		}
	}
	var output string
	for _, v := range content {
		output += "\t" + v.label + ":" +
			strings.Repeat(" ", longestLabel-len(v.label)) + "\t" +
			indentMessageLines(v.content, longestLabel) + "\n"
	}
	return output
}

// Aligns the provided message so that all lines after the first line start at the same location as the first line.
// Assumes that the first line starts at the correct location (after carriage return, tab, label, spacer and tab).
// The longestLabelLen parameter specifies the length of the longest label in the output (required becaues this is the
// basis on which the alignment occurs).
func indentMessageLines(message string, longestLabelLen int) string {
	outBuf := new(bytes.Buffer)

	for i, line := range strings.Split(message, "\n") {
		// no need to align first line because it starts at the correct location (after the label)
		if i != 0 {
			// append alignLen+1 spaces to align with "{{longestLabel}}:" before adding tab
			outBuf.WriteString("\n\t" + strings.Repeat(" ", longestLabelLen+1) + "\t")
		}
		outBuf.WriteString(line)
	}

	return outBuf.String()
}

// buildErrorChainString constructs a string representation of the error chain.
func buildErrorChainString(err error) string {
	if err == nil {
		return "<nil>"
	}

	var builder strings.Builder
	fmt.Fprintf(&builder, "%q", err.Error())
	writeErrorChain(&builder, err)
	return builder.String()
}

// writeErrorChain lists every error reachable from err through Unwrap() error
// and Unwrap() []error, depth first, one per line.
func writeErrorChain(builder *strings.Builder, err error) {
	switch u := err.(type) {
	case interface{ Unwrap() []error }:
		for _, e := range u.Unwrap() {
			if e != nil {
				fmt.Fprintf(builder, "\n\t%q", e.Error())
				writeErrorChain(builder, e)
			}
		}
	case interface{ Unwrap() error }:
		if e := u.Unwrap(); e != nil {
			fmt.Fprintf(builder, "\n\t%q", e.Error())
			writeErrorChain(builder, e)
		}
	}
}

// cutRunes returns the longest prefix of s of at most max bytes that does not
// split a UTF-8 sequence.
func cutRunes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max]
}

// validateEqualArgs checks whether provided arguments can be safely used in the
// Equal/NotEqual functions.
func validateEqualArgs(want, got any) error {
	if want == nil && got == nil {
		return nil
	}

	if isFunction(want) || isFunction(got) {
		return errors.New("cannot take func type as argument")
	}
	return nil
}

// ObjectsAreEqual determines if two objects are considered equal.
//
// This function does no assertion of any kind.
func ObjectsAreEqual(expected, actual any) bool {
	if expected == nil || actual == nil {
		return expected == actual
	}

	exp, ok := expected.([]byte)
	if !ok {
		return reflect.DeepEqual(expected, actual)
	}

	act, ok := actual.([]byte)
	if !ok {
		return false
	}
	if exp == nil || act == nil {
		return exp == nil && act == nil
	}
	return bytes.Equal(exp, act)
}

func isFunction(arg any) bool {
	if arg == nil {
		return false
	}
	return reflect.TypeOf(arg).Kind() == reflect.Func
}

// formatUnequalValues takes two values of arbitrary types and returns string
// representations appropriate to be presented to the user.
//
// If the values are not of like type, the returned strings will be prefixed
// with the type name, and the value will be enclosed in parenthesis similar
// to a type conversion in the Go grammar.
func formatUnequalValues(expected, actual any) (e string, a string) {
	if reflect.TypeOf(expected) != reflect.TypeOf(actual) {
		return fmt.Sprintf("%T(%s)", expected, truncatingFormat(expected)),
			fmt.Sprintf("%T(%s)", actual, truncatingFormat(actual))
	}
	switch expected.(type) {
	case time.Duration:
		return fmt.Sprintf("%v", expected), fmt.Sprintf("%v", actual)
	}
	return truncatingFormat(expected), truncatingFormat(actual)
}

// truncateStr shortens s to a size that fits a single test log line.
func truncateStr(s string) string {
	max := bufio.MaxScanTokenSize - 100
	if len(s) > max {
		return cutRunes(s, max) + "<... truncated>"
	}
	return s
}

// truncateV formats data with %v and truncates it if it is too long.
func truncateV(data any) string {
	return truncateStr(fmt.Sprintf("%v", data))
}

// truncatingFormat formats the data and truncates it if it's too long.
//
// This helps keep formatted error messages lines from exceeding the
// bufio.MaxScanTokenSize max line length that the go testing framework imposes.
func truncatingFormat(data any) string {
	value := fmt.Sprintf("%#v", data)
	max := bufio.MaxScanTokenSize - 100 // Give us some space the type info too if needed.
	if len(value) > max {
		value = cutRunes(value, max) + "<... truncated>"
	}
	return value
}

var (
	covRe   = regexp.MustCompile(`coverage: (\d+\.\d+%)`)
	totalRe = regexp.MustCompile(`^total:\s+\(statements\)\s+(\d+\.\d+%)$`)
)

// ExtractCoverage extracts a coverage indicator from a single line of `go
// test` output. It returns:
//   - the coverage percentage (e.g. "85.3%") and a nil error, when the line
//     contains a "coverage: X% of statements" segment;
//   - ("no test files", nil) when the line is a `?  pkg  [no test files]`
//     line;
//   - ("no statements", nil) when the line reports
//     "coverage: [no statements]", a package with nothing to cover;
//   - ("", non-nil error) for a `FAIL ...` line, or for any other line
//     (e.g. a passing `ok ...` line with no coverage info) where no
//     coverage percentage can be determined.
func ExtractCoverage(s string) (string, error) {
	// Match coverage percentage.
	if match := covRe.FindStringSubmatch(s); len(match) > 1 {
		return match[1], nil
	}

	if strings.Contains(s, "coverage: [no statements]") {
		return "no statements", nil
	}

	// Match "no test files" before falling back to generic field parsing:
	// a "?  pkg  [no test files]" line also satisfies the >=3 fields check
	// below, so this must be checked first or it's unreachable.
	if strings.Contains(s, "[no test files]") {
		return "no test files", nil
	}

	fields := strings.Fields(s)
	if len(fields) > 0 && fields[0] == "FAIL" {
		return "", fmt.Errorf("test failed, no coverage info: %s", s)
	}

	return "", fmt.Errorf("no coverage info found")
}

// ExtractTotalCoverage extracts the aggregate coverage percentage from the
// summary line of `go tool cover -func` output - the trailing
// `total: (statements) XX.X%` line. Unlike the `go test` lines ExtractCoverage
// parses, this line never contains the word "coverage", so it needs its own
// parser.
func ExtractTotalCoverage(s string) (string, error) {
	if match := totalRe.FindStringSubmatch(strings.TrimSpace(s)); len(match) > 1 {
		return match[1], nil
	}
	return "", fmt.Errorf("no coverage info found")
}

// Containable defines types that can be searched for containment.
// Slices and map keys (including defined types) are supported. The ~string
// member is kept for API compatibility; Contains fails for strings, use
// ContainsString.
type Containable[T comparable] interface {
	~[]T | ~string | ~map[T]any
}

// Contains is the unified generic method that dispatches to the correct implementation
func Contains[Container Containable[Item], Item comparable](
	tt TestingIface,
	container Container,
	item Item,
	msgAndArgs ...any,
) bool {
	tt.Helper()
	return contains(tt, container, item, msgAndArgs...)
}

// SliceOrMap constrains Contains-style helpers to slices of T or maps keyed by T
// whose values are of type any.
type SliceOrMap[T comparable] interface {
	~[]T | ~map[T]any
}

// ContainsExact for exact matching (slices and map keys)
func ContainsExact[Container SliceOrMap[Item], Item comparable](
	tt TestingIface,
	container Container,
	item Item,
	msgAndArgs ...any,
) bool {
	tt.Helper()
	return containsExact(tt, container, item, msgAndArgs...)
}

func containsExact[Container SliceOrMap[Item], Item comparable](
	tt TestingIface,
	container Container,
	item Item,
	msgAndArgs ...any,
) bool {
	tt.Helper()

	// Reflection is used (rather than a type switch on []Item) so that
	// defined types such as `type Names []string` are handled too.
	rv := reflect.ValueOf(container)
	switch rv.Kind() {
	case reflect.Slice:
		if name, bad := uncomparable(item); bad {
			return failUncomparable(tt, name, msgAndArgs...)
		}
		if sliceHasItem(rv, item) {
			return true
		}
		return fail(tt, fmt.Sprintf("Slice does not contain item:\n"+
			"slice: %v\n"+
			"item: %v", container, item), msgAndArgs...)

	case reflect.Map:
		if name, bad := uncomparable(item); bad {
			return failUncomparable(tt, name, msgAndArgs...)
		}
		if mapHasKey(rv, item) {
			return true
		}
		return fail(tt, fmt.Sprintf("Map does not contain key:\n"+
			"map keys: %v\n"+
			"key: %v", mapKeys(rv), item), msgAndArgs...)

	default:
		return fail(tt, fmt.Sprintf("Unsupported container type: %T", container), msgAndArgs...)
	}
}

func sliceHasItem[Item comparable](rv reflect.Value, item Item) bool {
	for i := 0; i < rv.Len(); i++ {
		if rv.Index(i).Interface() == any(item) {
			return true
		}
	}
	return false
}

func mapKeys(rv reflect.Value) []any {
	keys := make([]any, 0, rv.Len())
	for _, k := range rv.MapKeys() {
		keys = append(keys, k.Interface())
	}
	// Map iteration order is random; sort so messages are deterministic.
	slices.SortStableFunc(keys, compareKeys)
	return keys
}

// compareKeys orders ints, uints, floats and strings naturally and any other
// key type by its formatted representation.
func compareKeys(a, b any) int {
	av, bv := reflect.ValueOf(a), reflect.ValueOf(b)
	if av.Kind() == bv.Kind() {
		switch av.Kind() {
		case reflect.String:
			return strings.Compare(av.String(), bv.String())
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return cmpOrdered(av.Int(), bv.Int())
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			return cmpOrdered(av.Uint(), bv.Uint())
		case reflect.Float32, reflect.Float64:
			return cmpOrdered(av.Float(), bv.Float())
		}
	}
	return strings.Compare(fmt.Sprint(a), fmt.Sprint(b))
}

func cmpOrdered[T int64 | uint64 | float64](a, b T) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func mapHasKey[Item comparable](rv reflect.Value, item Item) bool {
	return rv.MapIndex(reflect.ValueOf(&item).Elem()).IsValid()
}

func contains[Container Containable[Item], Item comparable](
	tt TestingIface,
	container Container,
	item Item,
	msgAndArgs ...any,
) bool {
	tt.Helper()

	rv := reflect.ValueOf(container)
	switch rv.Kind() {
	case reflect.Slice:
		if rv.Len() == 0 {
			return fail(tt, fmt.Sprintf("Slice is empty so can not contain item:\n"+
				"slice: %v\n"+
				"item: %v", container, item), msgAndArgs...)
		}
		if name, bad := uncomparable(item); bad {
			return failUncomparable(tt, name, msgAndArgs...)
		}
		if sliceHasItem(rv, item) {
			return true
		}
		return fail(tt, fmt.Sprintf("Slice does not contain item:\n"+
			"slice: %v\n"+
			"item: %v", container, item), msgAndArgs...)

	case reflect.String:
		// ~string is part of Containable for API compatibility only; string
		// containment is not an item lookup, see ContainsString.
		return fail(tt, "use ContainsString instead", msgAndArgs...)

	case reflect.Map:
		if name, bad := uncomparable(item); bad {
			return failUncomparable(tt, name, msgAndArgs...)
		}
		if mapHasKey(rv, item) {
			return true
		}
		return fail(tt, fmt.Sprintf("Map does not contain key:\n"+
			"map keys: %v\n"+
			"key: %v", mapKeys(rv), item), msgAndArgs...)

	default:
		return fail(tt, fmt.Sprintf("Unsupported container type for Contains: %T", container), msgAndArgs...)
	}
}

// ContainsFunc provides functional matching for slices (can't be unified easily)
func ContainsFunc[T any](tt TestingIface, container []T, predicate func(T) bool, msgAndArgs ...any) bool {
	tt.Helper()
	if slices.ContainsFunc(container, predicate) {
		return true
	}
	return fail(tt, fmt.Sprintf("Slice does not contain element matching predicate:\n"+
		"slice: %v", container), msgAndArgs...)
}

// ContainsValue for checking map values (separate since it's a different operation)
func ContainsValue[K comparable, V comparable](tt TestingIface, m map[K]V, value V, msgAndArgs ...any) bool {
	tt.Helper()
	if name, bad := uncomparable(value); bad {
		return failUncomparable(tt, name, msgAndArgs...)
	}
	for _, v := range m {
		if v == value {
			return true
		}
	}
	return fail(tt, fmt.Sprintf("Map does not contain value:\n"+
		"map: %v\n"+
		"value: %v", m, value), msgAndArgs...)
}

// ContainsSlice asserts that slice contains item. It is the slice-only form of
// Contains, for call sites where naming the container type adds clarity.
func ContainsSlice[T comparable](tt TestingIface, slice []T, item T, msgAndArgs ...any) bool {
	tt.Helper()
	return contains(tt, slice, item, msgAndArgs...)
}

// ContainsString asserts that str contains substr. An empty str always fails,
// even when substr is empty.
func ContainsString(tt TestingIface, str, substr string, msgAndArgs ...any) bool {
	tt.Helper()
	if str == "" {
		return fail(tt, fmt.Sprintf("String is empty so can not contain substring:\n"+
			"string: %q\n"+
			"substring: %s", truncateStr(str), truncateV(substr)), msgAndArgs...)
	}
	if strings.Contains(str, substr) {
		return true
	}
	return fail(tt, fmt.Sprintf("String does not contain substring:\n"+
		"string: %q\n"+
		"substring: %s", truncateStr(str), truncateV(substr)), msgAndArgs...)
}

// ContainsKey asserts that map m has an entry for key, whatever its value.
func ContainsKey[K comparable, V any](tt TestingIface, m map[K]V, key K, msgAndArgs ...any) bool {
	tt.Helper()
	// Convert to map[K]any for the generic Contains
	anyMap := make(map[K]any, len(m))
	for k, v := range m {
		anyMap[k] = v
	}
	return Contains(tt, anyMap, key, msgAndArgs...)
}

// ContainsWithEq asserts that container has an element v for which
// eq(v, item) is true.
func ContainsWithEq[T any](tt TestingIface, container []T, item T, eq func(T, T) bool, msgAndArgs ...any) bool {
	tt.Helper()
	for _, v := range container {
		if eq(v, item) {
			return true
		}
	}
	return fail(tt, fmt.Sprintf("Slice does not contain item with custom equality:\n"+
		"slice: %v\n"+
		"item: %v", container, item), msgAndArgs...)
}

// IsType asserts that the given value is of the expected type. If the value is
// not of the expected type, the test fails with a descriptive message.
//
// Example:
//
//	var x interface{} = 42
//	testutils.IsType(t, 0, x, "Expected int type")
//	// Fails if x is not an int
func IsType(tt TestingIface, expectedType any, got any, msgAndArgs ...any) bool {
	tt.Helper()
	expected := reflect.TypeOf(expectedType)
	if expected == nil {
		if got != nil {
			fail(tt, fmt.Sprintf("expected nil type, got %T", got), msgAndArgs...)
			return false
		}
		return true
	}
	gotType := reflect.TypeOf(got)
	if gotType != expected {
		fail(tt, fmt.Sprintf("expected type %v, got %v", expected, gotType), msgAndArgs...)
	}
	return gotType == expected
}
