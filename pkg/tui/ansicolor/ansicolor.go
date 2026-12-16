// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2017 The Happy Authors

// Package ansicolor builds ANSI SGR escape sequences for colouring and styling
// terminal text, and strips escape sequences from text again.
//
//	theme := ansicolor.New()
//	fmt.Println(ansicolor.Text("done", theme.Success, ansicolor.InvalidColor, ansicolor.Bold))
//	fmt.Println(ansicolor.Format("note", ansicolor.Underline))
//	fmt.Println(ansicolor.StrippedString(ansicolor.Style{FG: ansicolor.HEX("#f00")}.String("plain")))
package ansicolor

import (
	"errors"
	"fmt"
	"image/color"
	"regexp"
	"sync"
	"unicode/utf8"
)

var (
	// ErrInvalidHex is the error carried by a Color built from a malformed HEX code.
	ErrInvalidHex = errors.New("invalid HEX color code")
	// InvalidColor is the zero Color; it is not valid and renders no colour.
	InvalidColor = Color{valid: false}
)

// Flag is a bit set of SGR text attributes. Flags are combined with bitwise OR.
// Reset is not special: it is just another flag, rendered as SGR parameter 0
// at its position in the sequence, not a way to clear other flags.
type Flag uint32

// Text attribute flags.
const (
	// Reset is SGR 0.
	Reset Flag = 1 << iota
	// Bold SGR 1.
	Bold
	// Faint SGR 2.
	Faint
	// Italic SGR 3.
	Italic
	// Underline SGR 4.
	Underline
	// Reverse SGR 7, swaps foreground and background.
	Reverse
	// Conceal SGR 8, hides the text.
	Conceal
	// Strike is SGR 9 (crossed out).
	Strike
	// Overlined is SGR 53.
	Overlined
	// BrightForeground is SGR 97; see Text for when it applies.
	BrightForeground
	// BrightBackground is SGR 107; see Text for when it applies.
	BrightBackground
)

const (
	semi    = ';'
	m       = 'm'
	control = '\033'
	lsqb    = '['
)

var flagOrder = []Flag{
	Reset,
	Bold,
	Faint,
	Italic,
	Underline,
	Reverse,
	Conceal,
	Strike,
	Overlined,
	BrightForeground,
	BrightBackground,
}

// ansiflags maps each flag to its SGR parameter. Parameters can have several
// digits, so they are strings.
var ansiflags = map[Flag]string{
	Reset:     "0",
	Bold:      "1",
	Faint:     "2",
	Italic:    "3",
	Underline: "4",
	Reverse:   "7",
	Conceal:   "8",
	Strike:    "9",
	Overlined: "53",
	// Bright white, used only when no explicit colour is given.
	BrightForeground: "97",
	BrightBackground: "107",
}

// New returns the default Theme.
func New() Theme {
	return Theme{
		Primary:        RGB(255, 237, 86),
		Secondary:      RGB(221, 199, 89),
		Accent:         RGB(221, 199, 89),
		Success:        RGB(76, 175, 80),
		Info:           RGB(173, 216, 230),
		Warning:        RGB(255, 152, 0),
		Error:          RGB(213, 0, 0),
		Debug:          RGB(177, 188, 199),
		Notice:         RGB(33, 150, 243),
		NotImplemented: RGB(156, 39, 176),
		Deprecated:     RGB(150, 115, 19),
		BUG:            RGB(244, 67, 54),
		Light:          RGB(245, 245, 245),
		Dark:           RGB(28, 28, 28),
		Muted:          RGB(150, 150, 150),
	}
}

// Text wraps text in an SGR escape sequence built from fg, bg and flags.
//
// BrightForeground and BrightBackground select the bright (high intensity)
// white as the foreground or background colour (SGR 97 and 107). They apply
// only while the matching colour is not valid; an explicit fg or bg colour
// takes precedence and the flag is then ignored.
func Text(text string, fg, bg Color, flags Flag) string {
	// Capacity hint only; append grows the buffer if it is too small.
	size := len(text) + 7 // \033[ + m + \033[0m

	if flags > 0 {
		for _, flag := range flagOrder {
			if flags&flag != 0 {
				size += len(ansiflags[flag]) + 1 // parameter + semicolon
			}
		}
	}

	if fg.valid {
		size += len(fg.fg) + 1 // +1 for semicolon
	}
	if bg.valid {
		size += len(bg.bg) + 1 // +1 for semicolon
	}

	// Single allocation
	result := make([]byte, 0, size)
	result = append(result, control, lsqb)

	// Build the sequence
	needsSemi := false

	if flags > 0 {
		for _, flag := range flagOrder {
			if flags&flag != 0 {
				if (flag == BrightForeground && fg.valid) || (flag == BrightBackground && bg.valid) {
					continue
				}
				if needsSemi {
					result = append(result, semi)
				}
				result = append(result, ansiflags[flag]...)
				needsSemi = true
			}
		}
	}

	if fg.valid {
		// A semicolon is only needed here if something preceding (a flag
		// digit) didn't already leave a trailing separator; fg.fg itself
		// always ends with its own trailing semicolon (see toAnsi), so it
		// doesn't need needsSemi set afterwards.
		if needsSemi {
			result = append(result, semi)
		}
		result = append(result, fg.fg...)
		needsSemi = false
	}

	if bg.valid {
		if needsSemi {
			result = append(result, semi)
		}
		result = append(result, bg.bg...)
	}
	lastIndex := len(result) - 1
	if result[lastIndex] == semi {
		result[lastIndex] = m
	} else {
		result = append(result, m)
	}

	result = append(result, text...)
	result = append(result, control, lsqb, '0', m)

	return string(result)
}

// Format wraps text in an SGR sequence for the given flags only.
func Format(text string, fmtf Flag) string {
	return Style{Format: fmtf}.String(text)
}

// HEX converts a hex color code to an Color.
func HEX(hex string) (c Color) {
	if len(hex) == 0 || hex[0] != '#' {
		c = InvalidColor
		c.err = fmt.Errorf("%w: %s", ErrInvalidHex, hex)
		return
	}

	hex2b := func(i int) byte {
		b := hex[i]
		if c.err != nil {
			return 0
		}
		switch {
		case b >= '0' && b <= '9':
			return b - '0'
		case b >= 'a' && b <= 'f':
			return b - 'a' + 10
		case b >= 'A' && b <= 'F':
			return b - 'A' + 10
		}
		c = InvalidColor
		// Report the whole character, not its first byte.
		r, _ := utf8.DecodeRuneInString(hex[i:])
		c.err = fmt.Errorf("%w: %c found in %s", ErrInvalidHex, r, hex)
		return 0
	}

	var rgb [3]byte

	switch len(hex) {
	case 4:
		for i := range 3 {
			rgb[i] = hex2b(i+1) * 0x11
		}
	case 7:
		for i := range 3 {
			rgb[i] = hex2b(i*2+1)<<4 + hex2b(i*2+2)
		}
	default:
		c = InvalidColor
		c.err = fmt.Errorf("%w: %s", ErrInvalidHex, hex)
	}
	if c.err != nil {
		return
	}
	c = RGB(rgb[0], rgb[1], rgb[2])
	return
}

// RGB returns a valid Color with the given red, green and blue components.
func RGB(r, g, b byte) Color {
	c := Color{rgb: color.RGBA{r, g, b, 0xff}}
	c.fg = toAnsi(c.rgb, '3')
	c.bg = toAnsi(c.rgb, '4')
	c.valid = true
	return c
}

// Style combines a foreground, a background and flags.
type Style struct {
	FG     Color
	BG     Color
	Format Flag
}

// String renders text with the style, see Text.
func (s Style) String(text string) string {
	return Text(text, s.FG, s.BG, s.Format)
}

// Color is a 24-bit colour usable as foreground or background. The zero value
// is not valid.
type Color struct {
	valid bool
	rgb   color.RGBA
	fg    []byte
	bg    []byte
	err   error
}

// RGB returns the colour components.
func (c Color) RGB() color.RGBA {
	return c.rgb
}

// Err returns the error from parsing, if any.
func (c Color) Err() error {
	return c.err
}

// Valid reports whether the colour can be rendered.
func (c Color) Valid() bool {
	return c.valid
}

// Theme is a named set of colours for common message kinds.
type Theme struct {
	Primary        Color // Primary color for standard text
	Secondary      Color // Secondary color for accentuating text
	Accent         Color // Accent color for highlighting text
	Success        Color // Color for success messages
	Info           Color // Color for informational messages
	Warning        Color // Color for warning messages
	Error          Color // Color for error messages
	Debug          Color // Color for debugging messages
	Notice         Color // Color for notice messages
	NotImplemented Color // Color for not implemented features
	Deprecated     Color // Color for deprecated features or elements
	BUG            Color // Color for bug reports or critical issues
	Light          Color // Light color
	Dark           Color // Dark color
	Muted          Color // Muted color
}

// toAnsi returns an SGR parameter fragment (e.g. "38;2;255;237;86;"), not a
// standalone escape sequence: it is meant to be embedded inside the single
// "\033[...m" sequence that Text builds, which already supplies the
// "\033[" prefix and the parameter list's "m" terminator.
func toAnsi(rgba color.RGBA, base byte) []byte {
	ansi := []byte{base}
	ansi = append(ansi, "8;2;"...)
	ansi = append(ansi, coloritoa[rgba.R]...)
	ansi = append(ansi, semi)
	ansi = append(ansi, coloritoa[rgba.G]...)
	ansi = append(ansi, semi)
	ansi = append(ansi, coloritoa[rgba.B]...)
	ansi = append(ansi, semi)
	return ansi
}

// coloritoa converts a byte to a string. Used in constructing ANSI color codes.

var coloritoa [256][]byte

func init() {
	coloritoa = sync.OnceValue(func() [256][]byte {
		fn := func(t byte) []byte {
			var (
				a [3]byte
				j = 2
			)
			for i := 0; i < 3; i, j = i+1, j-1 {
				a[j] = '0' + t%10
				if t = t / 10; t == 0 {
					break
				}
			}
			return a[j:]
		}
		var res [256][]byte
		for i := range 256 {
			res[i] = fn(byte(i))
		}
		return res
	})()
}

// StringHEX returns the hexadecimal encoding of str, useful to inspect escapes.
func StringHEX(str string) (hex string) {
	return fmt.Sprintf("%x", []byte(str))
}

// ansiRegex matches CSI sequences (ESC [ params intermediates final, which
// includes SGR, cursor movement and erase) and OSC sequences (ESC ] ... ended
// by BEL or ESC \, such as hyperlinks). Compiled once at package init since
// StrippedString is meant to be called on every line of terminal output.
var ansiRegex = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)

// StrippedString returns str with CSI sequences (SGR colour/style, cursor
// movement, erase and so on) and OSC sequences (such as hyperlinks) removed.
// Other escape sequences, and an unterminated OSC, are left untouched.
func StrippedString(str string) (stripped string) {
	return ansiRegex.ReplaceAllString(str, "")
}
