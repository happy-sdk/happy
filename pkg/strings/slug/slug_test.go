// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package slug

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

var createTests = []struct {
	name  string
	input string
	want  string
}{
	{"simple", "Hello World", "hello-world"},
	{"already slugified", "hello-world", "hello-world"},
	{"leading/trailing spaces", "  hello world  ", "hello-world"},
	{"multiple spaces", "hello    world", "hello-world"},
	{"multiple hyphens", "hello---world", "hello-world"},
	{"underscore separator", "hello_world", "hello-world"},
	{"multiple underscores", "hello___world", "hello-world"},
	{"mixed hyphen/underscore run", "hello-_world", "hello-world"},
	{"mixed underscore/hyphen run", "hello_-world", "hello-world"},
	{"separator joined by stripped char", "hello-!-world", "hello-world"},
	{"tabs and newlines", "hello\tworld\ncode", "hello-world-code"},
	{"no-break space", "x\u00a0y", "x-y"},
	{"em space", "x\u2003y", "x-y"},
	{"ideographic space", "x\u3000y", "x-y"},
	{"mixed unicode whitespace run", "x \u00a0\u2003\u3000 y", "x-y"},
	{"punctuation stripped", "hello, world!", "hello-world"},
	{"leading/trailing separators trimmed", "-hello-world-", "hello-world"},
	{"leading/trailing underscores trimmed", "_hello_world_", "hello-world"},
	{"digits preserved", "page 2 of 10", "page-2-of-10"},
	{"empty input", "", ""},
	{"only invalid chars", "!!!", ""},
	{"latin diacritics", "héllo wörld", "hello-world"},
	{"latin diacritics uppercase", "HÉLLO WÖRLD", "hello-world"},
	{"french", "Crème brûlée", "creme-brulee"},
	{"turkish dotted and dotless i", "Şişli İstanbul", "sisli-istanbul"},
	{"turkish dotless i", "kırmızı", "kirmizi"},
	{"turkish g breve", "Gödel Ğ ğ", "godel-g-g"},
	{"hungarian double acute", "Győr őű", "gyor-ou"},
	{"romanian comma below", "București Ț", "bucuresti-t"},
	{"breve letters", "Ŏ ŏ Ŭ ŭ", "o-o-u-u"},
	{"thorn", "Þór", "thor"},
	{"german eszett", "straße", "strasse"},
	{"vietnamese", "Việt Nam", "viet-nam"},
	{"vietnamese tone marks", "Nguyễn Thị Minh Khai, Đường Trường Sơn, Ấ ầ ẩ ẫ ậ ỳ ỷ ỹ ỵ", "nguyen-thi-minh-khai-duong-truong-son-a-a-a-a-a-y-y-y-y"},
	{"latin extended-b carons", "ǎǐǒǔ", "aiou"},
	{"digraph capital dz caron", "Ǆ", "dz"},
	{"schwa and open e", "Əə Ɛɛ", "ee-ee"},
	{"long s", "ſ", "s"},
	{"turned e", "ǝ", "e"},
	{"angstrom sign", "a\u212bb", "aab"},
	{"AE with macron", "Ǣǣ", "aeae"},
	{"AE with acute", "Ǽǽ", "aeae"},
	{"O stroke with acute", "Ǿǿ", "oo"},
	{"roman numeral upper", "Ⅷ Ⅻ Ⅿ", "viii-xii-m"},
	{"roman numeral lower", "a\u2177b", "aviiib"},
	{"roman numeral range ends", "\u2160\u217f", "im"},
	{"superscript digit", "m²", "m2"},
	{"subscript digits", "H₂O₁₀", "h2o10"},
	{"circled digit", "Room ①", "room-1"},
	{"circled two-digit number", "⑩", "10"},
	{"circled zero", "⓪", "0"},
	{"circled letters", "Ⓐⓑ", "ab"},
	{"feminine ordinal", "1ª", "1a"},
	{"masculine ordinal", "2º", "2o"},
	{"capital eszett", "ẞ", "ss"},
	{"fi ligature", "ﬁle", "file"},
	{"ffl ligature", "ﬄe", "ffle"},
	{"fullwidth latin", "Ａｂｃ", "abc"},
	{"fullwidth digits stay dropped or folded", "Ａ１", "a1"},
	{"combining marks decomposed input", "Vie\u0323\u0302t", "viet"},
	{"non-latin script dropped entirely", "日本語のテスト", ""},
	{"mixed latin and non-latin", "hello 日本語 world", "hello-world"},
}

func TestCreate(t *testing.T) {
	for _, test := range createTests {
		t.Run(test.name, func(t *testing.T) {
			testutils.Equal(t, test.want, Create(test.input), "Create(%q)", test.input)
		})
	}
}

// TestCreateOutputAlwaysValid is a consistency check between Create and
// IsValid: addon registration (sdk/addon) calls slug.Create to derive a
// slug and then validates it with slug.IsValid, so any non-empty slug
// Create produces must satisfy IsValid, or registration breaks for inputs
// that happen to trip up one function but not the other.
func TestCreateOutputAlwaysValid(t *testing.T) {
	inputs := []string{
		"Hello World", "hello-world", "hello_world", "hello-_world",
		"  spaced  ", "Tab\tSeparated", "MiXeD CaSe", "héllo wörld",
		"Việt Nam", "ſ", "ẞ", "ﬁle", "Ａｂｃ", "ǎǐǒǔ",
		"123", "a", "-", "_", "", "!!!", "日本語",
	}
	for _, in := range inputs {
		got := Create(in)
		if got == "" {
			continue
		}
		testutils.Assert(t, IsValid(got), "Create(%q) = %q, which IsValid rejects", in, got)
	}
}

// TestCreateIdempotent checks that re-slugging a slug is a no-op, which
// callers such as sdk/addon rely on, and that every non-empty result is valid.
func TestCreateIdempotent(t *testing.T) {
	for _, test := range createTests {
		t.Run(test.name, func(t *testing.T) {
			once := Create(test.input)
			testutils.Equal(t, once, Create(once), "Create(Create(%q))", test.input)
			if once != "" {
				testutils.Assert(t, IsValid(once), "Create(%q) = %q, which IsValid rejects", test.input, once)
			}
		})
	}
}

func TestIsValid(t *testing.T) {
	tests := []struct {
		slug string
		want bool
	}{
		{"hello-world", true},
		{"hello", true},
		{"hello123", true},
		{"", false},
		{"-hello", false},
		{"hello-", false},
		{"hello--world", false},
		{"hello_world", false},
		{"Hello-World", false},
		{"hello world", false},
		{"hello.world", false},
		{"日本語", false},
	}
	for _, test := range tests {
		t.Run(test.slug, func(t *testing.T) {
			testutils.Equal(t, test.want, IsValid(test.slug), "IsValid(%q)", test.slug)
		})
	}
}
