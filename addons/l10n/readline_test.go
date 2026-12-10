// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"io"
	"os"
	"testing"
)

// setStdin replaces os.Stdin with a pipe pre-filled with input and closed.
func setStdin(t *testing.T, input string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, input); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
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
				if err != nil {
					t.Fatalf("call %d: unexpected error: %v", i, err)
				}
				if got != want {
					t.Errorf("call %d: got %q, want %q", i, got, want)
				}
			}
		})
	}
}
