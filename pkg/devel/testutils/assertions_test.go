// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package testutils

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// recorder is a TestingIface that records failures instead of failing.
type recorder struct {
	calls int
	msgs  []string
}

func (r *recorder) Errorf(format string, args ...any) {
	r.calls++
	r.msgs = append(r.msgs, fmt.Sprintf(format, args...))
}
func (r *recorder) Name() string { return "recorder" }
func (r *recorder) Helper()      {}

func (r *recorder) msg() string { return strings.Join(r.msgs, "\n") }

// expectPass asserts that fn returned true and recorded nothing.
func expectPass(t *testing.T, r *recorder, got bool) {
	t.Helper()
	if !got {
		t.Errorf("assertion returned false, want true; recorded: %s", r.msg())
	}
	if r.calls != 0 {
		t.Errorf("assertion recorded %d failures on success: %s", r.calls, r.msg())
	}
}

// expectFail asserts that fn returned false and recorded exactly one message
// containing every substring in contains.
func expectFail(t *testing.T, r *recorder, got bool, contains ...string) {
	t.Helper()
	if got {
		t.Error("assertion returned true, want false")
	}
	if r.calls != 1 {
		t.Fatalf("assertion recorded %d failures, want exactly 1", r.calls)
	}
	for _, c := range contains {
		if !strings.Contains(r.msg(), c) {
			t.Errorf("message missing %q; message:\n%s", c, r.msg())
		}
	}
}

type lenType struct{ n int }

func (l lenType) Len() int { return l.n }

type myErr struct{}

func (*myErr) Error() string { return "my error" }

func TestRecorderAssertions(t *testing.T) {
	boom := errors.New("boom")
	type tc struct {
		name     string
		run      func(r *recorder) bool
		wantPass bool
		contains []string
	}
	var nilPtr *myErr
	var nilErrIface error = nilPtr
	var nilSlice []int
	var nilMap map[string]int
	tests := []tc{
		{"NoError ok", func(r *recorder) bool { return NoError(r, nil) }, true, nil},
		{"NoError fail", func(r *recorder) bool { return NoError(r, boom, "ctx %d", 7) }, false, []string{"unexpected error", "boom", "ctx 7"}},
		{"Error ok", func(r *recorder) bool { return Error(r, boom) }, true, nil},
		{"Error fail", func(r *recorder) bool { return Error(r, nil, "custom") }, false, []string{"error is expected", "custom"}},
		{"ErrorIs ok wrapped", func(r *recorder) bool { return ErrorIs(r, fmt.Errorf("w: %w", boom), boom) }, true, nil},
		{"ErrorIs ok nil nil", func(r *recorder) bool { return ErrorIs(r, nil, nil) }, true, nil},
		{"ErrorIs fail", func(r *recorder) bool { return ErrorIs(r, fmt.Errorf("outer: %w", errors.New("inner")), boom) }, false,
			[]string{"Target error should be in err chain", `expected: "boom"`, "outer: inner", "inner"}},
		{"ErrorIs fail nil target", func(r *recorder) bool { return ErrorIs(r, boom, nil) }, false, []string{`expected: "<nil>"`, "boom"}},
		{"ErrorIs fail nil err", func(r *recorder) bool { return ErrorIs(r, nil, boom) }, false, []string{"got chain: <nil>", `"boom"`}},
		{"ErrorIs fail with msg", func(r *recorder) bool { return ErrorIs(r, boom, errors.New("x"), "while %s", "testing") }, false, []string{"while testing", `expected: "x"`}},
		{"Equal ok", func(r *recorder) bool { return Equal(r, 1, 1) }, true, nil},
		{"Equal fail", func(r *recorder) bool { return Equal(r, "a", "b") }, false, []string{"Not equal", "want: a", "got  : b"}},
		{"NotEqual ok", func(r *recorder) bool { return NotEqual(r, 1, 2) }, true, nil},
		{"NotEqual fail", func(r *recorder) bool { return NotEqual(r, 5, 5, "same") }, false, []string{"Equal", "5", "same"}},
		{"HasPrefix ok", func(r *recorder) bool { return HasPrefix(r, "hello", "he") }, true, nil},
		{"HasPrefix fail", func(r *recorder) bool { return HasPrefix(r, "hello", "lo") }, false, []string{"prefix", "expected: lo", "actual  : hello"}},
		{"HasSuffix ok", func(r *recorder) bool { return HasSuffix(r, "hello", "lo") }, true, nil},
		{"HasSuffix fail", func(r *recorder) bool { return HasSuffix(r, "hello", "he") }, false, []string{"suffix", "expected: he", "actual  : hello"}},
		{"EqualAny ok", func(r *recorder) bool { return EqualAny(r, []int{1}, []int{1}) }, true, nil},
		{"EqualAny ok nil nil", func(r *recorder) bool { return EqualAny(r, nil, nil) }, true, nil},
		{"EqualAny fail same type", func(r *recorder) bool { return EqualAny(r, []int{1}, []int{2}) }, false, []string{"Not equal", "[]int{1}", "[]int{2}"}},
		{"EqualAny fail diff type", func(r *recorder) bool { return EqualAny(r, 1, int64(1)) }, false, []string{"int(1)", "int64(1)"}},
		{"EqualAny fail durations", func(r *recorder) bool { return EqualAny(r, time.Second, 2*time.Second) }, false, []string{"expected: 1s", "actual  : 2s"}},
		{"EqualAny func want", func(r *recorder) bool { return EqualAny(r, func() {}, 1) }, false, []string{"Invalid operation", "cannot take func type"}},
		{"EqualAny func got", func(r *recorder) bool { return EqualAny(r, 1, func() {}) }, false, []string{"cannot take func type"}},
		{"EqualAny func both", func(r *recorder) bool { f := func() {}; return EqualAny(r, f, f) }, false, []string{"cannot take func type"}},
		{"EqualAnyf ok", func(r *recorder) bool { return EqualAnyf(r, 1, 1, "m %d", 1) }, true, nil},
		{"EqualAnyf fail", func(r *recorder) bool { return EqualAnyf(r, 1, 2, "ctx %s", "x") }, false, []string{"ctx x", "expected: 1", "actual  : 2"}},
		{"Assert ok", func(r *recorder) bool { return Assert(r, true) }, true, nil},
		{"Assert fail", func(r *recorder) bool { return Assert(r, false, "x=%d", 3) }, false, []string{"Assertion failed", "x=3"}},
		{"True ok", func(r *recorder) bool { return True(r, true) }, true, nil},
		{"True fail", func(r *recorder) bool { return True(r, false) }, false, []string{"Assertion failed"}},
		{"False ok", func(r *recorder) bool { return False(r, false) }, true, nil},
		{"False fail", func(r *recorder) bool { return False(r, true) }, false, []string{"Assertion failed"}},
		{"Nil untyped", func(r *recorder) bool { return Nil(r, nil) }, true, nil},
		{"Nil typed nil ptr", func(r *recorder) bool { return Nil(r, nilPtr) }, true, nil},
		{"Nil typed nil in error iface", func(r *recorder) bool { return Nil(r, nilErrIface) }, true, nil},
		{"Nil nil slice", func(r *recorder) bool { return Nil(r, nilSlice) }, true, nil},
		{"Nil nil map", func(r *recorder) bool { return Nil(r, nilMap) }, true, nil},
		{"Nil fail non-nil ptr", func(r *recorder) bool { return Nil(r, &myErr{}) }, false, []string{"Should be <nil>"}},
		{"Nil fail int zero", func(r *recorder) bool { return Nil(r, 0) }, false, []string{"Should be <nil>"}},
		{"Nil fail empty slice", func(r *recorder) bool { return Nil(r, []int{}) }, false, []string{"Should be <nil>"}},
		{"NotNil ok", func(r *recorder) bool { return NotNil(r, &myErr{}) }, true, nil},
		{"NotNil ok int zero", func(r *recorder) bool { return NotNil(r, 0) }, true, nil},
		{"NotNil fail untyped", func(r *recorder) bool { return NotNil(r, nil, "need it") }, false, []string{"Should not be <nil>", "need it"}},
		{"NotNil fail typed nil", func(r *recorder) bool { return NotNil(r, nilPtr) }, false, []string{"Should not be <nil>"}},
		{"Len slice ok", func(r *recorder) bool { return Len(r, []int{1, 2}, 2) }, true, nil},
		{"Len map ok", func(r *recorder) bool { return Len(r, map[string]int{"a": 1}, 1) }, true, nil},
		{"Len string ok", func(r *recorder) bool { return Len(r, "abc", 3) }, true, nil},
		{"Len array ok", func(r *recorder) bool { return Len(r, [4]int{}, 4) }, true, nil},
		{"Len Len() ok", func(r *recorder) bool { return Len(r, lenType{5}, 5) }, true, nil},
		{"Len nil slice zero ok", func(r *recorder) bool { return Len(r, nilSlice, 0) }, true, nil},
		{"Len slice fail", func(r *recorder) bool { return Len(r, []int{1}, 3, "ctx") }, false, []string{"Expected length 3, got 1", "ctx"}},
		{"Len Len() fail", func(r *recorder) bool { return Len(r, lenType{2}, 1) }, false, []string{"Expected length 1, got 2"}},
		{"Len unsupported", func(r *recorder) bool { return Len(r, 42, 1) }, false, []string{"Type int does not support length checking"}},
		{"Len nil", func(r *recorder) bool { return Len(r, nil, 0) }, false, []string{"Value should not be nil"}},
		{"IsType ok", func(r *recorder) bool { return IsType(r, 0, 42) }, true, nil},
		{"IsType ok nil nil", func(r *recorder) bool { return IsType(r, nil, nil) }, true, nil},
		{"IsType fail", func(r *recorder) bool { return IsType(r, 0, "s", "ctx") }, false, []string{"expected type int, got string", "ctx"}},
		{"IsType fail got nil", func(r *recorder) bool { return IsType(r, 0, nil) }, false, []string{"expected type int, got <nil>"}},
		{"IsType fail expected nil", func(r *recorder) bool { return IsType(r, nil, 1) }, false, []string{"expected nil type, got int"}},
		{"Contains slice ok", func(r *recorder) bool { return Contains(r, []string{"a", "b"}, "b") }, true, nil},
		{"Contains slice fail", func(r *recorder) bool { return Contains(r, []string{"a"}, "z") }, false, []string{"Slice does not contain item", "item: z"}},
		{"Contains empty slice", func(r *recorder) bool { return Contains(r, []int{}, 1) }, false, []string{"Slice is empty"}},
		{"Contains map ok", func(r *recorder) bool { return Contains(r, map[string]any{"k": 1}, "k") }, true, nil},
		{"Contains map fail", func(r *recorder) bool { return Contains(r, map[string]any{"k": 1}, "z") }, false, []string{"Map does not contain key", "key: z"}},
		{"Contains string redirects", func(r *recorder) bool { return Contains(r, "abc", "a") }, false, []string{"use ContainsString"}},
		{"ContainsSlice ok", func(r *recorder) bool { return ContainsSlice(r, []int{1, 2}, 2) }, true, nil},
		{"ContainsSlice fail", func(r *recorder) bool { return ContainsSlice(r, []int{1, 2}, 3) }, false, []string{"Slice does not contain item"}},
		{"ContainsExact slice ok", func(r *recorder) bool { return ContainsExact(r, []int{1, 2}, 1) }, true, nil},
		{"ContainsExact slice fail", func(r *recorder) bool { return ContainsExact(r, []int{1, 2}, 9) }, false, []string{"Slice does not contain item", "item: 9"}},
		{"ContainsExact map ok", func(r *recorder) bool { return ContainsExact(r, map[string]any{"a": 1}, "a") }, true, nil},
		{"ContainsExact map fail", func(r *recorder) bool { return ContainsExact(r, map[string]any{"a": 1}, "b") }, false, []string{"Map does not contain key", "key: b"}},
		{"ContainsExact empty slice fail", func(r *recorder) bool { return ContainsExact(r, []int{}, 1) }, false, []string{"does not contain"}},
		{"ContainsFunc ok", func(r *recorder) bool {
			return ContainsFunc(r, []int{1, 2, 3}, func(i int) bool { return i > 2 })
		}, true, nil},
		{"ContainsFunc fail", func(r *recorder) bool {
			return ContainsFunc(r, []int{1, 2}, func(i int) bool { return i > 5 }, "ctx")
		}, false, []string{"matching predicate", "[1 2]", "ctx"}},
		{"ContainsValue ok", func(r *recorder) bool { return ContainsValue(r, map[string]int{"a": 1, "b": 2}, 2) }, true, nil},
		{"ContainsValue fail", func(r *recorder) bool { return ContainsValue(r, map[string]int{"a": 1}, 7) }, false, []string{"Map does not contain value", "value: 7"}},
		{"ContainsString ok", func(r *recorder) bool { return ContainsString(r, "hello world", "lo w") }, true, nil},
		{"ContainsString fail", func(r *recorder) bool { return ContainsString(r, "hello", "xyz") }, false, []string{"does not contain substring", `"hello"`, "xyz"}},
		{"ContainsString empty str", func(r *recorder) bool { return ContainsString(r, "", "x") }, false, []string{"String is empty"}},
		{"ContainsKey ok", func(r *recorder) bool { return ContainsKey(r, map[string]int{"a": 1}, "a") }, true, nil},
		{"ContainsKey fail", func(r *recorder) bool { return ContainsKey(r, map[string]int{"a": 1}, "b") }, false, []string{"Map does not contain key", "key: b"}},
		{"ContainsKey empty map", func(r *recorder) bool { return ContainsKey(r, map[string]int{}, "b") }, false, []string{"does not contain key"}},
		{"ContainsWithEq ok", func(r *recorder) bool {
			return ContainsWithEq(r, []string{"A", "B"}, "b", strings.EqualFold)
		}, true, nil},
		{"ContainsWithEq fail", func(r *recorder) bool {
			return ContainsWithEq(r, []string{"A"}, "z", strings.EqualFold)
		}, false, []string{"custom equality", "item: z"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &recorder{}
			got := tt.run(r)
			if tt.wantPass {
				expectPass(t, r, got)
				return
			}
			expectFail(t, r, got, tt.contains...)
		})
	}
}

func TestFailMessageFormat(t *testing.T) {
	r := &recorder{}
	got := Equal(r, 1, 2, "title %s", "x")
	expectFail(t, r, got, "Error Trace:", "Error:", "Test:", "recorder", "Messages:", "title x")

	// no custom message => no Messages section
	r = &recorder{}
	got = Equal(r, 1, 2)
	expectFail(t, r, got)
	if strings.Contains(r.msg(), "Messages:") {
		t.Errorf("unexpected Messages section: %s", r.msg())
	}

	// non-string single message arg is formatted with %+v
	r = &recorder{}
	got = Assert(r, false, 42)
	expectFail(t, r, got, "Messages:", "42")
}

func TestObjectsAreEqual(t *testing.T) {
	tests := []struct {
		name string
		a, b any
		want bool
	}{
		{"nil nil", nil, nil, true},
		{"nil vs value", nil, 1, false},
		{"value vs nil", 1, nil, false},
		{"equal ints", 1, 1, true},
		{"different types", 1, int64(1), false},
		{"deep slices", []int{1, 2}, []int{1, 2}, true},
		{"bytes equal", []byte("ab"), []byte("ab"), true},
		{"bytes differ", []byte("ab"), []byte("ac"), false},
		{"bytes vs string", []byte("ab"), "ab", false},
		{"bytes nil vs nil bytes", []byte(nil), []byte(nil), true},
		{"bytes nil vs empty", []byte(nil), []byte{}, false},
		{"bytes empty vs nil", []byte{}, []byte(nil), false},
		{"bytes empty vs empty", []byte{}, []byte{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ObjectsAreEqual(tt.a, tt.b); got != tt.want {
				t.Errorf("ObjectsAreEqual(%#v, %#v) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestEqualAnyBytes(t *testing.T) {
	r := &recorder{}
	expectPass(t, r, EqualAny(r, []byte("x"), []byte("x")))
	r = &recorder{}
	expectFail(t, r, EqualAny(r, []byte("x"), []byte("y")), "Not equal")
}

func TestBuildErrorChainString(t *testing.T) {
	if got := buildErrorChainString(nil); got != "<nil>" {
		t.Errorf("got %q", got)
	}
	if got := buildErrorChainString(errors.New("solo")); got != `"solo"` {
		t.Errorf("got %q", got)
	}
	inner := errors.New("inner")
	mid := fmt.Errorf("mid: %w", inner)
	outer := fmt.Errorf("outer: %w", mid)
	want := "\"outer: mid: inner\"\n\t\"mid: inner\"\n\t\"inner\""
	if got := buildErrorChainString(outer); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestKeyValErrorMsg(t *testing.T) {
	if got := KeyValErrorMsg("k", 5); got != "key(k) = val(5)" {
		t.Errorf("got %q", got)
	}
	if got := KeyValErrorMsg("k", nil); got != "key(k) = val(<nil>)" {
		t.Errorf("got %q", got)
	}
}

func TestFormatUnequalValues(t *testing.T) {
	e, a := formatUnequalValues(1, "1")
	if e != "int(1)" || a != `string("1")` {
		t.Errorf("different types: got %q, %q", e, a)
	}
	e, a = formatUnequalValues(time.Second, time.Minute)
	if e != "1s" || a != "1m0s" {
		t.Errorf("durations: got %q, %q", e, a)
	}
	e, a = formatUnequalValues("a", "b")
	if e != `"a"` || a != `"b"` {
		t.Errorf("strings: got %q, %q", e, a)
	}
}

func TestTruncatingFormat(t *testing.T) {
	if got := truncatingFormat("short"); got != `"short"` {
		t.Errorf("got %q", got)
	}
	long := strings.Repeat("x", 70000)
	got := truncatingFormat(long)
	if !strings.HasSuffix(got, "<... truncated>") {
		t.Errorf("long value not marked truncated")
	}
	if len(got) >= len(long) {
		t.Errorf("long value not truncated: len %d", len(got))
	}
}

func TestResults(t *testing.T) {
	rs := NewResults[string]()
	if len(rs) != 0 {
		t.Fatalf("NewResults not empty: %d", len(rs))
	}
	rs.Add("one", "a", "a")
	rs.Add("two", "b", "b")
	if len(rs) != 2 || rs[1].Title != "two" || rs[1].Want != "b" || rs[1].Got != "b" {
		t.Fatalf("Add stored wrong data: %#v", rs)
	}
	r := &recorder{}
	rs.Test(r)
	if r.calls != 0 {
		t.Errorf("passing results recorded failures: %s", r.msg())
	}

	rs.Add("bad one", "want-x", "got-y")
	rs.Add("bad two", "p", "q")
	r = &recorder{}
	rs.Test(r)
	if r.calls != 2 {
		t.Fatalf("got %d failures, want 2: %s", r.calls, r.msg())
	}
	for _, s := range []string{"bad one", "want-x", "got-y", "bad two"} {
		if !strings.Contains(r.msg(), s) {
			t.Errorf("message missing %q: %s", s, r.msg())
		}
	}
}

func TestPercentInTitles(t *testing.T) {
	// A single message argument is used verbatim: '%' must not be
	// interpreted as a format verb.
	rs := NewResults[int]()
	rs.Add("100% sure %d %s", 1, 2)
	r := &recorder{}
	rs.Test(r)
	expectFail(t, r, false, "100% sure %d %s")
	if strings.Contains(r.msg(), "%!") {
		t.Errorf("mangled format verbs in message: %s", r.msg())
	}

	r = &recorder{}
	expectFail(t, r, Equal(r, 1, 2, "50%% done"), "50%% done")

	// With args the message is a format string.
	r = &recorder{}
	expectFail(t, r, Equal(r, 1, 2, "%d%% done", 50), "50% done")
}

func TestLargeValuesKeepWantAndGot(t *testing.T) {
	a := strings.Repeat("a", 70000)
	b := strings.Repeat("b", 70000)
	t.Run("Equal", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, Equal(r, a, b), "want: aaaa", "got  : bbbb", "truncated")
	})
	t.Run("NotEqual", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, NotEqual(r, a, a), "aaaa")
	})
	t.Run("HasPrefix", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, HasPrefix(r, b, a), "expected: aaaa", "actual  : bbbb")
	})
	t.Run("HasSuffix", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, HasSuffix(r, b, a), "expected: aaaa", "actual  : bbbb")
	})
	t.Run("ContainsString", func(t *testing.T) {
		r := &recorder{}
		expectFail(t, r, ContainsString(r, b, a), "aaaa", "bbbb")
	})
}

func TestIndentMessageLinesKeepsEmptyLines(t *testing.T) {
	got := indentMessageLines("a\n\nb\n", 3)
	want := "a\n\t    \t\n\t    \tb\n\t    \t"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	long := strings.Repeat("x", 70000) + "\nsecond"
	if got := indentMessageLines(long, 3); !strings.HasSuffix(got, "second") || !strings.HasPrefix(got, "xxxx") {
		t.Error("long first line lost content")
	}
}

func TestNonStringMessageArgs(t *testing.T) {
	t.Run("Equal", func(t *testing.T) {
		r := &recorder{}
		got := func() (ok bool) {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("Equal panicked: %v", p)
				}
			}()
			return Equal(r, 1, 2, 5, 6)
		}()
		expectFail(t, r, got, "5 6")
	})
	t.Run("ErrorIs", func(t *testing.T) {
		r := &recorder{}
		got := func() (ok bool) {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("ErrorIs panicked: %v", p)
				}
			}()
			return ErrorIs(r, errors.New("a"), errors.New("b"), 5, 6)
		}()
		expectFail(t, r, got, "5 6", "Target error should be in err chain")
	})
}

func TestErrorIsChainNotDoubleQuoted(t *testing.T) {
	r := &recorder{}
	got := ErrorIs(r, fmt.Errorf("outer: %w", errors.New("inner")), errors.New("x"))
	expectFail(t, r, got, `got chain: "outer: inner"`)
	if strings.Contains(r.msg(), `\"`) {
		t.Errorf("chain is quoted twice: %s", r.msg())
	}
}

func TestFailureTraceIsCallerOnly(t *testing.T) {
	trace := func(r *recorder) string {
		t.Helper()
		if len(r.msgs) != 1 {
			t.Fatalf("expected 1 failure, got %d", len(r.msgs))
		}
		return r.msgs[0]
	}
	cases := map[string]func(r *recorder){
		"Equal":         func(r *recorder) { Equal(r, 1, 2) },
		"ContainsSlice": func(r *recorder) { ContainsSlice(r, []int{1}, 2) },
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			r := &recorder{}
			fn(r)
			msg := trace(r)
			if !strings.Contains(msg, "assertions_test.go:") {
				t.Errorf("trace lacks calling test file:\n%s", msg)
			}
			if strings.Contains(msg, "testutils.go:") {
				t.Errorf("trace contains testutils.go frame:\n%s", msg)
			}
		})
	}
}

type helperCounter struct {
	recorder
	helpers int
}

func (h *helperCounter) Helper() { h.helpers++ }

func TestContainsSliceMarksHelper(t *testing.T) {
	h := &helperCounter{}
	ContainsSlice(h, []int{1}, 2)
	if h.helpers == 0 {
		t.Error("ContainsSlice did not call Helper")
	}
}

func TestFailureMessageIsValidUTF8WhenTruncated(t *testing.T) {
	long := "a" + strings.Repeat("é", 40000)
	other := long + "x"
	for _, tc := range []struct {
		name string
		run  func(r *recorder) bool
	}{
		{"Equal", func(r *recorder) bool { return Equal(r, long, other) }},
		{"EqualAny", func(r *recorder) bool { return EqualAny(r, long, other) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &recorder{}
			expectFail(t, r, tc.run(r), "<... truncated>")
			if !utf8.ValidString(r.msg()) {
				t.Error("failure message is not valid UTF-8")
			}
		})
	}
}

func TestContainsStringTruncatesOnRuneBoundary(t *testing.T) {
	// The ASCII prefix makes the byte cut land in the middle of a rune.
	long := "a" + strings.Repeat("é", 40000)
	r := &recorder{}
	expectFail(t, r, ContainsString(r, long, "zzz"), "<... truncated>")
	// %q escapes invalid bytes as \x.., so a split rune shows up as an escape.
	if strings.Contains(r.msg(), `\x`) {
		t.Error("failure message contains a split rune")
	}
}

func TestErrorIsListsJoinedMembers(t *testing.T) {
	a, b, c := errors.New("member-a"), errors.New("member-b"), errors.New("member-c")
	err := fmt.Errorf("w: %w", errors.Join(a, fmt.Errorf("wrap: %w", b)))
	r := &recorder{}
	expectFail(t, r, ErrorIs(r, err, c), `"member-a"`, `"member-b"`, `"wrap: member-b"`)
}

func TestLenChan(t *testing.T) {
	ch := make(chan int, 3)
	ch <- 1
	r := &recorder{}
	expectPass(t, r, Len(r, ch, 1))
	r = &recorder{}
	expectFail(t, r, Len(r, ch, 0), "Expected length 0, got 1")
}
