// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package textfmt

import (
	"strings"
	"unicode/utf8"
)

// WordWrap wraps text to lineWidth display columns. See
// [WordWrapWithPrefixes] for the exact rules.
func WordWrap(text string, lineWidth int) string {
	return WordWrapWithPrefixes(text, lineWidth, "", "")
}

// WordWrapWithPrefix wraps text like [WordWrap] and puts prefix in front of
// every non-blank line; the prefix counts towards lineWidth.
func WordWrapWithPrefix(text string, lineWidth int, prefix string) string {
	return WordWrapWithPrefixes(text, lineWidth, prefix, prefix)
}

// WordWrapWithPrefixes wraps text to lineWidth display columns.
//
// Every line of text (separated by "\n") is a paragraph and is wrapped on its
// own; line breaks are never merged. Blank (empty or whitespace-only) lines
// are kept as empty lines without a prefix, so paragraph breaks and a
// trailing newline survive.
//
// Within a paragraph, runs of spaces and tabs between words collapse into a
// single space; a tab is a word separator, not preserved. The leading spaces
// and tabs of a paragraph are kept verbatim and repeated on each of its
// wrapped lines, after the prefix, and count towards lineWidth (a tab counts
// as 2 columns).
//
// firstPrefix is written before the first non-blank line of the output,
// contPrefix before every other non-blank line, including the first line of
// later paragraphs. Words wider than the available width are broken at
// character boundaries. If lineWidth <= 0, or a prefix plus indentation leaves
// no room for text, text is returned unchanged.
func WordWrapWithPrefixes(text string, lineWidth int, firstPrefix, contPrefix string) string {
	if lineWidth <= 0 || text == "" {
		return text
	}
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	first := true
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			out = append(out, "")
			continue
		}
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		fp, cp := contPrefix, contPrefix
		if first {
			fp = firstPrefix
		}
		wrapped, ok := wrapParagraph(line, lineWidth, fp+indent, cp+indent)
		if !ok {
			return text
		}
		first = false
		out = append(out, wrapped)
	}
	return strings.Join(out, "\n")
}

// wrapParagraph wraps a single line of text; ok is false when the prefixes
// leave no room for text.
func wrapParagraph(text string, lineWidth int, firstPrefix, contPrefix string) (string, bool) {
	firstPrefixWidth := displayWidth(firstPrefix)
	contPrefixWidth := displayWidth(contPrefix)

	var result strings.Builder
	result.Grow(len(text) + len(text)/lineWidth + len(contPrefix)*len(text)/lineWidth)

	currentLineLength := 0
	var currentWords []string
	linesWritten := 0

	// Helper function to get current effective width
	getCurrentEffectiveWidth := func() int {
		if linesWritten == 0 {
			return lineWidth - firstPrefixWidth
		}
		return lineWidth - contPrefixWidth
	}

	// Helper function to write current line
	writeCurrentLine := func() {
		if linesWritten > 0 {
			result.WriteByte('\n')
		}
		if linesWritten == 0 {
			result.WriteString(firstPrefix)
		} else {
			result.WriteString(contPrefix)
		}
		lineContent := strings.Join(currentWords, " ")
		result.WriteString(lineContent)
		linesWritten++
		currentWords = currentWords[:0]
		currentLineLength = 0
	}

	// Split on whitespace and process words
	for word := range strings.FieldsSeq(text) {
		wordWidth := displayWidth(word)
		effectiveWidth := getCurrentEffectiveWidth()

		if effectiveWidth <= 0 {
			return "", false
		}

		// If word is too long to fit on a line, break it at character boundaries
		if wordWidth > effectiveWidth {
			// Break long word into chunks that fit. Escape sequences are
			// atomic, zero width tokens, so a break never lands inside one.
			remaining := splitTokens(word)

			for len(remaining) > 0 {
				n := 0
				chunkWidth := 0

				// Build chunk token by token until it fits
				for _, tk := range remaining {
					tw := tokenWidth(tk)

					if chunkWidth+tw > effectiveWidth && chunkWidth > 0 {
						// Current chunk is full, start new line
						break
					}

					n++
					chunkWidth += tw
				}

				chunk := strings.Join(remaining[:n], "")
				remaining = remaining[n:]

				// Write current line if needed
				if currentLineLength > 0 {
					writeCurrentLine()
				}

				// Add chunk to new line
				currentWords = append(currentWords, chunk)
				currentLineLength = chunkWidth
			}
			continue
		}

		if currentLineLength == 0 {
			// First word on line
			currentWords = append(currentWords, word)
			currentLineLength = wordWidth
		} else if currentLineLength+1+wordWidth <= effectiveWidth {
			// Word fits on current line (1 is for the space)
			currentWords = append(currentWords, word)
			currentLineLength += 1 + wordWidth
		} else {
			// Word doesn't fit, write current line and start new one
			writeCurrentLine()
			currentWords = append(currentWords, word)
			currentLineLength = wordWidth
		}
	}

	// Write final line
	if len(currentWords) > 0 {
		writeCurrentLine()
	}

	return result.String(), true
}

// csiLen returns the byte length of the CSI sequence (ESC [, parameter bytes
// 0x30-0x3F, intermediate bytes 0x20-0x2F, final byte 0x40-0x7E) at the start
// of s, or 0 if s does not start with a complete one. Other escapes (OSC, ...)
// are not recognized.
func csiLen(s string) int {
	if len(s) < 3 || s[0] != 0x1b || s[1] != '[' {
		return 0
	}
	i := 2
	for i < len(s) && s[i] >= 0x30 && s[i] <= 0x3F {
		i++
	}
	for i < len(s) && s[i] >= 0x20 && s[i] <= 0x2F {
		i++
	}
	if i < len(s) && s[i] >= 0x40 && s[i] <= 0x7E {
		return i + 1
	}
	return 0
}

// splitTokens splits s into CSI sequences and single runes.
func splitTokens(s string) []string {
	var toks []string
	for i := 0; i < len(s); {
		if n := csiLen(s[i:]); n > 0 {
			toks = append(toks, s[i:i+n])
			i += n
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		toks = append(toks, s[i:i+size])
		i += size
	}
	return toks
}

// tokenWidth is the width of a token returned by splitTokens.
func tokenWidth(tk string) int {
	if csiLen(tk) > 0 {
		return 0
	}
	return displayWidth(tk)
}

// displayWidth calculates the visual/print width of a string
// accounting for tabs, wide characters (East Asian), and other special characters.
// Wide characters (CJK, emoji, etc.) take 2 display columns. CSI escape
// sequences (such as SGR colors) take none.
func displayWidth(s string) int {
	width := 0
	for i := 0; i < len(s); {
		if n := csiLen(s[i:]); n > 0 {
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch r {
		case '\t':
			width += 2
		default:
			width += runeWidth(r)
		}
	}
	return width
}

// runeWidth returns the number of terminal columns a rune occupies: 0 for
// combining marks, joiners and variation selectors, 2 for wide runes and 1
// for everything else.
func runeWidth(r rune) int {
	switch {
	case isZeroWidthRune(r):
		return 0
	case isWideRune(r):
		return 2
	default:
		return 1
	}
}

// isZeroWidthRune reports whether a rune takes no display columns of its own:
// combining marks, zero width space/joiners, and variation selectors.
func isZeroWidthRune(r rune) bool {
	return (r >= 0x0300 && r <= 0x036F) || // Combining Diacritical Marks
		(r >= 0x1AB0 && r <= 0x1AFF) || // Combining Diacritical Marks Extended
		(r >= 0x1DC0 && r <= 0x1DFF) || // Combining Diacritical Marks Supplement
		(r >= 0x200B && r <= 0x200F) || // Zero width space, ZWNJ, ZWJ, directional marks
		(r >= 0x20D0 && r <= 0x20FF) || // Combining Diacritical Marks for Symbols
		(r >= 0xFE00 && r <= 0xFE0F) || // Variation Selectors
		(r >= 0xFE20 && r <= 0xFE2F) || // Combining Half Marks
		(r >= 0xE0100 && r <= 0xE01EF) // Variation Selectors Supplement
}

// isWideRune determines if a rune takes 2 display columns: East Asian Wide
// and Fullwidth characters and emoji. Text-style symbols such as U+2600 or
// U+2713 are one column and are not included.
func isWideRune(r rune) bool {
	return (r >= 0x1100 && r <= 0x11FF) || // Hangul Jamo
		(r >= 0x2E80 && r <= 0x303F) || // CJK Radicals, Kangxi, CJK Symbols and Punctuation (incl. U+3000)
		(r >= 0x3040 && r <= 0x33FF) || // Hiragana, Katakana, Hangul Compat. Jamo, Bopomofo, CJK Strokes, Enclosed CJK
		(r >= 0x3400 && r <= 0x4DBF) || // CJK Extension A
		(r >= 0x4E00 && r <= 0xA4CF) || // CJK Unified Ideographs, Yi
		(r >= 0xA960 && r <= 0xA97F) || // Hangul Jamo Extended-A
		(r >= 0xAC00 && r <= 0xD7FF) || // Hangul Syllables, Jamo Extended-B
		(r >= 0xF900 && r <= 0xFAFF) || // CJK Compatibility Ideographs
		(r >= 0xFE30 && r <= 0xFE6F) || // CJK Compatibility Forms, Small Form Variants
		(r >= 0xFF01 && r <= 0xFF60) || // Fullwidth Forms
		(r >= 0xFFE0 && r <= 0xFFE6) || // Fullwidth signs
		(r >= 0x20000 && r <= 0x3FFFD) || // CJK Extensions B and beyond
		isEmojiWide(r)
}

// isEmojiWide checks if a rune is an emoji that takes 2 columns.
func isEmojiWide(r rune) bool {
	switch r {
	case 0x231A, 0x231B, 0x23E9, 0x23EA, 0x23EB, 0x23EC, 0x23F0, 0x23F3,
		0x25FD, 0x25FE, 0x2614, 0x2615, 0x267F, 0x2693, 0x26A1, 0x26AA, 0x26AB,
		0x26BD, 0x26BE, 0x26C4, 0x26C5, 0x26CE, 0x26D4, 0x26EA, 0x26F2, 0x26F3,
		0x26F5, 0x26FA, 0x26FD, 0x2705, 0x270A, 0x270B, 0x2728, 0x274C, 0x274E,
		0x2753, 0x2754, 0x2755, 0x2757, 0x2795, 0x2796, 0x2797, 0x27B0, 0x27BF,
		0x2B1B, 0x2B1C, 0x2B50, 0x2B55:
		return true // emoji with default emoji presentation
	}
	return (r >= 0x2648 && r <= 0x2653) || // Zodiac
		(r >= 0x1F300 && r <= 0x1FAFF) || // Pictographs through Symbols and Pictographs Extended-A
		(r >= 0x1F800 && r <= 0x1F8FF) // Supplemental Arrows-C
}
