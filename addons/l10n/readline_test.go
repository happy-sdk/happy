// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"io"
	"os"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// setStdin replaces os.Stdin with a pipe pre-filled with input and closed.
func setStdin(t *testing.T, input string) {
	t.Helper()
	r, w, err := os.Pipe()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if _, err := io.WriteString(w, input); !testutils.NoError(t, err) {
		t.FailNow()
	}
	if err := w.Close(); !testutils.NoError(t, err) {
		t.FailNow()
	}
	old := os.Stdin
	os.Stdin = r
	t.Cleanup(func() {
		os.Stdin = old
		_ = r.Close()
	})
}

func TestReadLine(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{"multiple lines", "one\ntwo\nthree\n", []string{"one", "two", "three"}},
		{"no trailing newline", "one\ntwo", []string{"one", "two", ""}},
		{"empty line", "a\n\nb\n", []string{"a", "", "b"}},
		{"crlf", "a\r\nb\r\n", []string{"a", "b"}},
		{"eof", "", []string{"", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setStdin(t, tt.input)
			for i, want := range tt.want {
				got, err := readLine()
				if !testutils.NoError(t, err, "call %d: unexpected error", i) {
					return
				}
				testutils.Equal(t, want, got, "call %d", i)
			}
		})
	}
}
