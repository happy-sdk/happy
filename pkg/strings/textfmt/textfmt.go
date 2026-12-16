// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

// Package textfmt offers a collection of utils for plain text formatting.
package textfmt

import (
	"strings"
	"unicode"
)

// RemoveNonPrintableChars removes characters that do not print.
//
//   - Unicode space separators (category Zs, e.g. NBSP U+00A0, U+2003,
//     U+3000) are converted to a plain space (U+0020), so words separated by
//     them stay separated.
//   - Zero width joiner (U+200D) and non-joiner (U+200C) are kept, so
//     multi-person emoji and scripts that depend on them are not altered.
//     Variation selectors are marks and are kept as well.
//   - Control characters such as tabs and newlines, line and paragraph
//     separators (U+2028, U+2029) and all other runes for which
//     unicode.IsPrint is false are stripped, not converted to spaces. This
//     differs from wordwrap.go, which treats tab as meaningful whitespace
//     for column alignment.
func RemoveNonPrintableChars(s string) string {
	var result strings.Builder
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Zs, r):
			result.WriteByte(' ')
		case r == '\u200c' || r == '\u200d' || unicode.IsPrint(r):
			result.WriteRune(r)
		}
	}
	return result.String()
}
