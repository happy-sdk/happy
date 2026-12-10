// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/happy-sdk/happy/pkg/vars"
)

func TestConfigRowSlice(t *testing.T) {
	// Slice values are stored joined by \x1f, as settings do.
	val := sliceVar(t, "k", "a", "b")
	def := sliceVar(t, "d", "x", "y")
	row := configRow("config.k", val, val.Kind(), true, def)
	if len(row) != 5 {
		t.Fatalf("expected 5 columns, got %d", len(row))
	}
	if row[1] != "a b" {
		t.Errorf("value = %q, want %q", row[1], "a b")
	}
	if row[4] != "x y" {
		t.Errorf("default = %q, want %q", row[4], "x y")
	}
	for _, c := range row {
		if strings.Contains(c, "\x1f") {
			t.Errorf("column %q contains \\x1f", c)
		}
	}
}

func TestTruncateRunes(t *testing.T) {
	in := "ééééééééééééé"
	for _, n := range []int{0, 1, 2, 3, 4, 5, 12, 13, 14} {
		got := truncate(in, n)
		if !utf8.ValidString(got) {
			t.Errorf("truncate(%d) = %q invalid UTF-8", n, got)
		}
		if utf8.RuneCountInString(got) > n && n < 13 {
			t.Errorf("truncate(%d) = %q too long", n, got)
		}
	}
	if got := truncate(in, 12); got != "ééééééééé..." {
		t.Errorf("got %q", got)
	}
}

func sliceVar(t *testing.T, name string, items ...string) vars.Variable {
	t.Helper()
	v, err := vars.ParseValueAs(strings.Join(items, "\x1f"), vars.KindSlice)
	if err != nil {
		t.Fatal(err)
	}
	variable, err := vars.New(name, v, false)
	if err != nil {
		t.Fatal(err)
	}
	return variable
}

func TestDisableReasons(t *testing.T) {
	s := &state{}
	if err := s.disableUnlessProject(); err == nil || !strings.Contains(err.Error(), "not inside a happy project") {
		t.Errorf("expected project-not-found reason, got %v", err)
	}
	s.markFound(t.TempDir())
	if err := s.disableUnlessProject(); err != nil {
		t.Errorf("unexpected error %v", err)
	}
}

func TestCheckWorkDir(t *testing.T) {
	dir := t.TempDir()
	if err := checkWorkDir(dir); err != nil {
		t.Errorf("dir: %v", err)
	}
	if err := checkWorkDir(dir + "/nonexistent"); err == nil || !strings.Contains(err.Error(), "--wd") {
		t.Errorf("missing dir: got %v", err)
	}
	f := dir + "/file"
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkWorkDir(f); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("file: got %v", err)
	}
}
