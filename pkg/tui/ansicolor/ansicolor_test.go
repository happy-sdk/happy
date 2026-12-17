// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2017 The Happy Authors

package ansicolor

import (
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestHEX(t *testing.T) {
	tests := []struct {
		name    string
		hex     string
		wantErr bool
		want    Color
	}{
		{"Valid HEX Short #000", "#000", false, RGB(0, 0, 0)},
		{"Valid HEX Short #FFF", "#FFF", false, RGB(255, 255, 255)},
		{"Valid HEX Long #FFFFFF", "#FFFFFF", false, RGB(255, 255, 255)},
		{"Invalid HEX No #", "FFFFFF", true, InvalidColor},
		{"Invalid HEX Wrong Length", "#FFFF", true, InvalidColor},
		{"Invalid HEX Non-Hex Characters", "#ZZZZZZ", true, InvalidColor},
		{"Invalid HEX Short Non-Hex Characters", "#GGG", true, InvalidColor},
		{"Valid HEX Lowercase", "#ffffff", false, RGB(255, 255, 255)},
		{"Valid HEX Short Lowercase", "#fff", false, RGB(255, 255, 255)},
		{"Valid HEX Mixed Case", "#FfFfFf", false, RGB(255, 255, 255)},
		{"Invalid HEX Too Long", "#FFFFFFFF", true, InvalidColor},
		{"Valid HEX Digits", "#012345", false, RGB(1, 35, 69)},
		{"Valid HEX Digit and Letter Combo", "#0A1B2C", false, RGB(10, 27, 44)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := HEX(tt.hex)
			if tt.wantErr {
				testutils.ErrorIs(t, got.Err(), ErrInvalidHex)
				testutils.Assert(t, !got.Valid(), "HEX(%q) must not be valid", tt.hex)
				return
			}
			if !testutils.NoError(t, got.Err()) {
				return
			}
			testutils.Assert(t, got.Valid(), "HEX(%q) must be valid", tt.hex)
			testutils.Equal(t, tt.want.RGB(), got.RGB())
		})
	}
}

// TestHEXEmptyStringDoesNotPanic is a regression test: HEX("") panicked
// with an index-out-of-range error instead of returning InvalidColor, since
// it indexed hex[0] without checking the string was non-empty.
func TestHEXEmptyStringDoesNotPanic(t *testing.T) {
	got := HEX("")
	testutils.ErrorIs(t, got.Err(), ErrInvalidHex)
	testutils.Assert(t, !got.Valid(), "HEX(\"\") expected an invalid color")
}

// TestTextColorIsNotDoubleEscaped is a regression test: Text() prepends its
// own "\033[" prefix, but toAnsi() also used to prepend its own "\033["
// before the fg/bg color's SGR parameters, producing a malformed,
// double-escaped sequence like "\x1b[\x1b[38;2;255;237;86mhello\x1b[0m"
// instead of the well-formed "\x1b[38;2;255;237;86mhello\x1b[0m".
func TestTextColorIsNotDoubleEscaped(t *testing.T) {
	got := Text("hi", RGB(255, 237, 86), Color{}, 0)
	testutils.Equal(t, "\x1b[38;2;255;237;86mhi\x1b[0m", got)
	testutils.Equal(t, 2, strings.Count(got, "\x1b["), "expected exactly 2 escape sequences (open + reset) in %q", got)
}

// TestTextColorAndFlagsIsNotDoubleEscaped covers the combined fg+bg+flags
// path through the same bug.
func TestTextColorAndFlagsIsNotDoubleEscaped(t *testing.T) {
	got := Text("hi", RGB(255, 237, 86), RGB(0, 0, 0), Bold)
	testutils.Equal(t, "\x1b[1;38;2;255;237;86;48;2;0;0;0mhi\x1b[0m", got)
}

func TestRGB(t *testing.T) {
	c := RGB(10, 20, 30)
	testutils.Assert(t, c.Valid(), "RGB() should create a valid color")
	testutils.NoError(t, c.Err())
	testutils.Equal(t, byte(10), c.RGB().R)
	testutils.Equal(t, byte(20), c.RGB().G)
	testutils.Equal(t, byte(30), c.RGB().B)
	testutils.Equal(t, byte(255), c.RGB().A)

	// The fg and bg fragments show up in the rendered text.
	testutils.Equal(t, "\x1b[38;2;10;20;30mx\x1b[0m", Text("x", c, Color{}, 0))
	testutils.Equal(t, "\x1b[48;2;10;20;30mx\x1b[0m", Text("x", Color{}, c, 0))
}

func TestText(t *testing.T) {
	fg := RGB(1, 2, 3)
	bg := RGB(4, 5, 6)
	tests := []struct {
		name  string
		fg    Color
		bg    Color
		flags Flag
		want  string
	}{
		{"no colour no flags", InvalidColor, InvalidColor, 0, "\x1b[mTest\x1b[0m"},
		{"zero value colours", Color{}, Color{}, 0, "\x1b[mTest\x1b[0m"},
		{"fg only", fg, InvalidColor, 0, "\x1b[38;2;1;2;3mTest\x1b[0m"},
		{"bg only", InvalidColor, bg, 0, "\x1b[48;2;4;5;6mTest\x1b[0m"},
		{"fg and bg", fg, bg, 0, "\x1b[38;2;1;2;3;48;2;4;5;6mTest\x1b[0m"},
		{"fg bg and flags", fg, bg, Bold | Underline, "\x1b[1;4;38;2;1;2;3;48;2;4;5;6mTest\x1b[0m"},
		{"flags only", InvalidColor, InvalidColor, Italic, "\x1b[3mTest\x1b[0m"},
		{"reset only", InvalidColor, InvalidColor, Reset, "\x1b[0mTest\x1b[0m"},
		{"reset with fg and bg", fg, bg, Reset, "\x1b[0;38;2;1;2;3;48;2;4;5;6mTest\x1b[0m"},
		{"reset with other flags", fg, bg, Reset | Bold | Italic, "\x1b[0;1;3;38;2;1;2;3;48;2;4;5;6mTest\x1b[0m"},
		{"bright fg without colour", InvalidColor, InvalidColor, BrightForeground, "\x1b[97mTest\x1b[0m"},
		{"bright bg without colour", InvalidColor, InvalidColor, BrightBackground, "\x1b[107mTest\x1b[0m"},
		{"bright fg ignored with valid fg", fg, InvalidColor, BrightForeground, "\x1b[38;2;1;2;3mTest\x1b[0m"},
		{"bright bg ignored with valid bg", InvalidColor, bg, BrightBackground, "\x1b[48;2;4;5;6mTest\x1b[0m"},
		{"bright fg kept when only bg valid", InvalidColor, bg, BrightForeground, "\x1b[97;48;2;4;5;6mTest\x1b[0m"},
		{"bright bg kept when only fg valid", fg, InvalidColor, BrightBackground, "\x1b[107;38;2;1;2;3mTest\x1b[0m"},
		{"bright both ignored with both colours", fg, bg, BrightForeground | BrightBackground, "\x1b[38;2;1;2;3;48;2;4;5;6mTest\x1b[0m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutils.Equal(t, tt.want, Text("Test", tt.fg, tt.bg, tt.flags))
		})
	}
}

func TestFormat(t *testing.T) {
	tests := []struct {
		Text   string
		Flag   Flag
		Result string
	}{
		{"Bold", Bold, "\x1b[1mTest\x1b[0m"},
		{"Italic", Italic, "\x1b[3mTest\x1b[0m"},
		{"Underline", Underline, "\x1b[4mTest\x1b[0m"},
		{"CrossedOut", Strike, "\x1b[9mTest\x1b[0m"},
		{"Bold and Italic", Bold | Italic, "\x1b[1;3mTest\x1b[0m"},
		{"Bold and Underline", Bold | Underline, "\x1b[1;4mTest\x1b[0m"},
		{"Bold and Strike", Bold | Strike, "\x1b[1;9mTest\x1b[0m"},
		{"Italic and Underline", Italic | Underline, "\x1b[3;4mTest\x1b[0m"},
		{"Italic and Strike", Italic | Strike, "\x1b[3;9mTest\x1b[0m"},
		{"Underline and Strike", Underline | Strike, "\x1b[4;9mTest\x1b[0m"},
		{"Bold, Italic, Underline, and Strike", Bold | Italic | Underline | Strike, "\x1b[1;3;4;9mTest\x1b[0m"},
	}

	for _, tt := range tests {
		t.Run(tt.Text, func(t *testing.T) {
			testutils.Equal(t, tt.Result, Format("Test", tt.Flag))
		})
	}
}

var (
	redColor  = RGB(255, 0, 0)
	blueColor = RGB(0, 0, 255)
)

func BenchmarkText_ShortString(b *testing.B) {
	text := "Hello"
	b.ResetTimer()
	b.ReportAllocs()

	for b.Loop() {
		_ = Text(text, redColor, blueColor, Bold|Underline)
	}
}

func BenchmarkText_MediumString(b *testing.B) {
	text := "This is a medium length string for benchmarking purposes"
	b.ResetTimer()
	b.ReportAllocs()

	for b.Loop() {
		_ = Text(text, redColor, blueColor, Bold|Underline)
	}
}

func BenchmarkText_LongString(b *testing.B) {
	text := strings.Repeat("This is a long string used for benchmarking memory allocations and performance. ", 10)
	b.ResetTimer()
	b.ReportAllocs()

	for b.Loop() {
		_ = Text(text, redColor, blueColor, Bold|Underline)
	}
}

// Benchmark different scenarios
func BenchmarkText_NoColors(b *testing.B) {
	text := "Hello World"
	emptyColor := Color{}
	b.ResetTimer()
	b.ReportAllocs()

	for b.Loop() {
		_ = Text(text, emptyColor, emptyColor, Bold)
	}
}

func BenchmarkText_OnlyForeground(b *testing.B) {
	text := "Hello World"
	emptyColor := Color{}
	b.ResetTimer()
	b.ReportAllocs()

	for b.Loop() {
		_ = Text(text, redColor, emptyColor, Bold)
	}
}

func BenchmarkText_OnlyBackground(b *testing.B) {
	text := "Hello World"
	emptyColor := Color{}
	b.ResetTimer()
	b.ReportAllocs()

	for b.Loop() {
		_ = Text(text, emptyColor, blueColor, Bold)
	}
}

func BenchmarkText_NoFlags(b *testing.B) {
	text := "Hello World"
	b.ResetTimer()
	b.ReportAllocs()

	for b.Loop() {
		_ = Text(text, redColor, blueColor, 0)
	}
}

func BenchmarkText_ManyFlags(b *testing.B) {
	text := "Hello World"
	flags := Bold | Italic | Underline | Strike | Reverse
	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_ = Text(text, redColor, blueColor, flags)
	}
}

func BenchmarkText_Parallel(b *testing.B) {
	text := "Hello World"
	b.ResetTimer()
	b.ReportAllocs()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_ = Text(text, redColor, blueColor, Bold|Underline)
		}
	})
}

func TestTextMultiDigitFlags(t *testing.T) {
	red := RGB(1, 2, 3)
	tests := []struct {
		name  string
		fg    Color
		bg    Color
		flags Flag
		want  string
	}{
		{"overlined", InvalidColor, InvalidColor, Overlined, "\x1b[53ma\x1b[0m"},
		{"bold overlined", InvalidColor, InvalidColor, Bold | Overlined, "\x1b[1;53ma\x1b[0m"},
		{"overlined fg", red, InvalidColor, Overlined, "\x1b[53;38;2;1;2;3ma\x1b[0m"},
		{"bright fg", InvalidColor, InvalidColor, BrightForeground, "\x1b[97ma\x1b[0m"},
		{"bright bg", InvalidColor, InvalidColor, BrightBackground, "\x1b[107ma\x1b[0m"},
		{"bright bg bold", InvalidColor, InvalidColor, BrightBackground | Bold, "\x1b[1;107ma\x1b[0m"},
		{"bright both", InvalidColor, InvalidColor, BrightForeground | BrightBackground, "\x1b[97;107ma\x1b[0m"},
		{"bright fg ignored with colour", red, red, BrightForeground | BrightBackground, "\x1b[38;2;1;2;3;48;2;1;2;3ma\x1b[0m"},
		{"bright fg with bg only", InvalidColor, red, BrightForeground, "\x1b[97;48;2;1;2;3ma\x1b[0m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutils.Equal(t, tt.want, Text("a", tt.fg, tt.bg, tt.flags))
		})
	}
}

func TestStrippedStringCSIAndOSC(t *testing.T) {
	tests := map[string]struct{ in, want string }{
		"sgr":        {"\x1b[38;2;1;2;3mx\x1b[0m", "x"},
		"erase":      {"a\x1b[1Kb\x1b[2Jc", "abc"},
		"cursor":     {"\x1b[10;5Hx\x1b[?25l", "x"},
		"osc bel":    {"\x1b]8;;http://u\x07link\x1b]8;;\x07", "link"},
		"osc st":     {"\x1b]0;title\x1b\\x", "x"},
		"plain":      {"plain", "plain"},
		"unfinished": {"x\x1b]8;;u", "x\x1b]8;;u"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			testutils.Equal(t, tt.want, StrippedString(tt.in))
		})
	}
}

func TestHEXMultiByteErrorNamesCharacter(t *testing.T) {
	for _, in := range []string{"#ééé", "#0é", "#ffffé"} {
		err := HEX(in).Err()
		if !testutils.Error(t, err) {
			return
		}
		testutils.Assert(t, strings.Contains(err.Error(), "é found in "+in), "error %q should name é", err)
		testutils.Assert(t, !strings.Contains(err.Error(), "Ã"), "error %q must not contain Ã", err)
	}
}

func TestStringHEX(t *testing.T) {
	testutils.Equal(t, "1b5b306d", StringHEX("\x1b[0m"))
	testutils.Equal(t, "", StringHEX(""))
}

func TestNewThemeColoursAreValid(t *testing.T) {
	theme := New()
	for name, c := range map[string]Color{
		"Primary": theme.Primary, "Error": theme.Error, "Dark": theme.Dark, "Light": theme.Light,
	} {
		testutils.Assert(t, c.Valid(), "theme colour %s must be valid", name)
	}
	testutils.Equal(t, "\x1b[38;2;213;0;0mx\x1b[0m", Text("x", theme.Error, Color{}, 0))
}
