// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
)

func TestConfigRowSlice(t *testing.T) {
	// Slice values are stored joined by \x1f, as settings do.
	val := sliceVar(t, "k", "a", "b")
	def := sliceVar(t, "d", "x", "y")
	row := configRow("config.k", val, val.Kind(), true, def)
	if !testutils.Equal(t, 5, len(row), "expected 5 columns") {
		return
	}
	testutils.Equal(t, "a b", row[1], "value")
	testutils.Equal(t, "x y", row[4], "default")
	for _, c := range row {
		testutils.Assert(t, !strings.Contains(c, "\x1f"), "column %q contains \\x1f", c)
	}
}

func TestTruncateRunes(t *testing.T) {
	in := "ééééééééééééé"
	for _, n := range []int{0, 1, 2, 3, 4, 5, 12, 13, 14} {
		got := truncate(in, n)
		testutils.Assert(t, utf8.ValidString(got), "truncate(%d) = %q invalid UTF-8", n, got)
		testutils.Assert(t, !(utf8.RuneCountInString(got) > n && n < 13), "truncate(%d) = %q too long", n, got)
	}
	testutils.Equal(t, "ééééééééé...", truncate(in, 12))
}

func sliceVar(t *testing.T, name string, items ...string) vars.Variable {
	t.Helper()
	v, err := vars.ParseValueAs(strings.Join(items, "\x1f"), vars.KindSlice)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	variable, err := vars.New(name, v, false)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	return variable
}

func TestDisableReasons(t *testing.T) {
	s := &state{}
	if err := s.disableUnlessProject(); testutils.Error(t, err, "expected project-not-found reason") {
		testutils.ContainsString(t, err.Error(), "not inside a happy project")
	}
	s.markFound(t.TempDir())
	testutils.NoError(t, s.disableUnlessProject())
}

func TestCheckWorkDir(t *testing.T) {
	dir := t.TempDir()
	testutils.NoError(t, checkWorkDir(dir), "dir")
	if err := checkWorkDir(dir + "/nonexistent"); testutils.Error(t, err, "missing dir") {
		testutils.ContainsString(t, err.Error(), "--wd")
	}
	f := dir + "/file"
	if !testutils.NoError(t, os.WriteFile(f, nil, 0o600)) {
		t.FailNow()
	}
	if err := checkWorkDir(f); testutils.Error(t, err, "file") {
		testutils.ContainsString(t, err.Error(), "not a directory")
	}
}
