// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package textfmt

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestRemoveNonPrintableChars(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"plain text unchanged", "hello world", "hello world"},
		{"tabs stripped", "hello\tworld", "helloworld"},
		{"newlines stripped", "hello\nworld", "helloworld"},
		{"control chars stripped", "hello\x00\x01world", "helloworld"},
		{"unicode letters preserved", "héllo wörld", "héllo wörld"},
		{"empty string", "", ""},
		{"only control chars", "\t\n\r", ""},
		{"no-break space becomes space", "a\u00a0b", "a b"},
		{"em space becomes space", "a\u2003b", "a b"},
		{"ideographic space becomes space", "c\u3000d", "c d"},
		{"line and paragraph separators stripped", "a\u2028b\u2029c", "abc"},
		{"zwj keeps family emoji joined", "\U0001F468\u200D\U0001F469\u200D\U0001F467", "\U0001F468\u200D\U0001F469\u200D\U0001F467"},
		{"zwnj kept", "\u0645\u06CC\u200C\u062E\u0648\u0627\u0647\u0645", "\u0645\u06CC\u200C\u062E\u0648\u0627\u0647\u0645"},
		{"variation selector kept", "\u2764\uFE0F", "\u2764\uFE0F"},
		{"other format chars stripped", "a\u200Bb\u202Ec", "abc"},
		{"mixed", "a\u00a0b \U0001F468\u200D\U0001F469\u200D\U0001F467 c\u3000d\t\n", "a b \U0001F468\u200D\U0001F469\u200D\U0001F467 c d"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := RemoveNonPrintableChars(test.input)
			testutils.Equal(t, test.want, got, "RemoveNonPrintableChars(%q)", test.input)
		})
	}
}
