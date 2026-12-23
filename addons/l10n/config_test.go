// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"golang.org/x/text/language"
)

func TestLoadL10nFileConfigNoFile(t *testing.T) {
	dir := t.TempDir()

	cnf, err := loadL10nFileConfig(dir)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.Assert(t, !cnf.isUnified(), "expected per-lang layout by default") {
		return
	}
	if got := cnf.filenamePattern(); !testutils.Equal(t, defaultPerLangFilenamePattern, got, "filenamePattern() = %q, want %q", got, defaultPerLangFilenamePattern) {
		return
	}
}

func TestLoadL10nFileConfigNoL10nKey(t *testing.T) {
	dir := t.TempDir()
	writeHappyYAML(t, dir, `
releaser:
  enabled: true
linter:
  golangci-lint:
    disable:
      - staticcheck
`)

	cnf, err := loadL10nFileConfig(dir)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.Assert(t, !cnf.isUnified(), "expected per-lang layout when l10n: key is absent") {
		return
	}
}

func TestLoadL10nFileConfigUnifiedLayout(t *testing.T) {
	dir := t.TempDir()
	writeHappyYAML(t, dir, `
releaser:
  enabled: true

l10n:
  layout: unified
`)

	cnf, err := loadL10nFileConfig(dir)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.Assert(t, cnf.isUnified(), "expected unified layout") {
		return
	}
	if got := cnf.filenamePattern(); !testutils.Equal(t, defaultUnifiedFilename, got, "filenamePattern() = %q, want %q", got, defaultUnifiedFilename) {
		return
	}
	want := filepath.Join(dir, "l10n", defaultUnifiedFilename)
	got, err := cnf.appFilePath(filepath.Join(dir, "l10n"), language.German)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	testutils.Equal(t, want, got, "appFilePath()")
}

func TestLoadL10nFileConfigCustomFilename(t *testing.T) {
	dir := t.TempDir()
	writeHappyYAML(t, dir, `
l10n:
  layout: per-lang
  filename: "app.{lang}.strings.json"
`)

	cnf, err := loadL10nFileConfig(dir)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	want := filepath.Join(dir, "l10n", "app.et.strings.json")
	got, err := cnf.appFilePath(filepath.Join(dir, "l10n"), language.Estonian)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	testutils.Equal(t, want, got, "appFilePath()")
}

func TestAppFilePathPerLangDefault(t *testing.T) {
	cnf := defaultL10nFileConfig()
	want := filepath.Join("l10n", "fr.json")
	got, err := cnf.appFilePath("l10n", language.French)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	testutils.Equal(t, want, got, "appFilePath()")
}

func writeHappyYAML(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ".happy.yaml"), []byte(content), 0644); !testutils.NoError(t, err, "failed to write .happy.yaml") {
		t.FailNow()
	}
}

func TestWriteAppTranslationRejectsPatternWithoutLang(t *testing.T) {
	l10nDir := filepath.Join(t.TempDir(), "l10n")
	cnf := l10nFileConfig{Layout: string(layoutPerLang), Filename: "t.json"}

	_, err := writeAppTranslation(l10nDir, cnf, language.Estonian, "a.b", "x")
	if !testutils.Error(t, err, "per-lang filename without {lang} must be rejected") {
		return
	}
	_, err = os.Stat(filepath.Join(l10nDir, "t.json"))
	testutils.Assert(t, os.IsNotExist(err), "no file must be written, stat err: %v", err)
}

func TestWriteAppTranslationRejectsPathOutsideL10nDir(t *testing.T) {
	root := t.TempDir()
	l10nDir := filepath.Join(root, "l10n")
	for _, layout := range []l10nLayout{layoutPerLang, layoutUnified} {
		for _, fn := range []string{"../x.{lang}.json", "../../x.json", "/tmp/abs.{lang}.json"} {
			cnf := l10nFileConfig{Layout: string(layout), Filename: fn}
			_, err := writeAppTranslation(l10nDir, cnf, language.Estonian, "a", "x")
			testutils.Error(t, err, "layout %s filename %q must be rejected", layout, fn)
		}
	}
	_, err := os.Stat(filepath.Join(root, "x.et.json"))
	testutils.Assert(t, os.IsNotExist(err), "file escaped l10n dir, stat err: %v", err)
}

func TestLoadL10nFileConfigMalformedFileReturnsError(t *testing.T) {
	dir := t.TempDir()
	writeHappyYAML(t, dir, "l10n: [this is not: a valid: mapping")

	_, err := loadL10nFileConfig(dir)
	testutils.Error(t, err, "malformed .happy.yaml must be reported")
}

func TestWriteJSONMapAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "et.json")
	if !testutils.NoError(t, writeJSONMap(path, map[string]any{"a": "1"})) {
		return
	}
	if !testutils.NoError(t, writeJSONMap(path, map[string]any{"a": "2"})) {
		return
	}
	entries, err := os.ReadDir(dir)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, 1, len(entries), "no temp files may be left behind")
	testutils.EqualAny(t, map[string]any{"a": "2"}, readJSONFile(t, path), "content")
}

func TestWriteJSONMapFailureKeepsOriginal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "et.json")
	if !testutils.NoError(t, writeJSONMap(path, map[string]any{"a": "1"})) {
		return
	}
	// Unmarshalable value: marshal fails, original must be untouched.
	err := writeJSONMap(path, map[string]any{"a": make(chan int)})
	testutils.Error(t, err)
	testutils.EqualAny(t, map[string]any{"a": "1"}, readJSONFile(t, path), "content")
}

func TestWriteJSONMapDeterministic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "et.json")
	m := map[string]any{
		"zulu": "z", "alpha": "a", "mike": "m", "echo": "e",
		"nested": map[string]any{"y": "1", "b": "2", "q": "3", "a": "4", "k": "5"},
		"kilo":   "k", "bravo": "b", "delta": "d",
	}
	outputs := map[string]struct{}{}
	var last []byte
	for range 30 {
		if !testutils.NoError(t, writeJSONMap(path, m)) {
			return
		}
		data, err := os.ReadFile(path)
		if !testutils.NoError(t, err) {
			return
		}
		outputs[string(data)] = struct{}{}
		last = data
	}
	testutils.Equal(t, 1, len(outputs), "same map must always produce identical bytes")

	out := string(last)
	order := []string{`"alpha"`, `"bravo"`, `"delta"`, `"echo"`, `"kilo"`, `"mike"`, `"nested"`, `"zulu"`}
	pos := -1
	for _, k := range order {
		i := strings.Index(out, k)
		if !testutils.Assert(t, i > pos, "top-level key %s out of order", k) {
			return
		}
		pos = i
	}
	nested := out[strings.Index(out, `"nested"`):strings.Index(out, `"zulu"`)]
	pos = -1
	for _, k := range []string{`"a"`, `"b"`, `"k"`, `"q"`, `"y"`} {
		i := strings.Index(nested, k)
		if !testutils.Assert(t, i > pos, "nested key %s out of order", k) {
			return
		}
		pos = i
	}
}

func TestLoadL10nFileConfigLayouts(t *testing.T) {
	for _, tc := range []struct {
		name, yaml string
		unified    bool
	}{
		{"per-lang", "l10n:\n  layout: per-lang\n", false},
		{"unified", "l10n:\n  layout: unified\n", true},
		{"empty", "l10n:\n  layout: \"\"\n", false},
		{"unset", "l10n:\n  filename: \"{lang}.json\"\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeHappyYAML(t, dir, tc.yaml)
			cnf, err := loadL10nFileConfig(dir)
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, tc.unified, cnf.isUnified())
		})
	}
}

func TestLoadL10nFileConfigInvalidLayout(t *testing.T) {
	for _, v := range []string{"Unified", "unifed", "perlang", "per_lang"} {
		t.Run(v, func(t *testing.T) {
			dir := t.TempDir()
			writeHappyYAML(t, dir, "l10n:\n  layout: "+v+"\n")
			_, err := loadL10nFileConfig(dir)
			if !testutils.Error(t, err) {
				return
			}
			for _, want := range []string{`"` + v + `"`, "per-lang", "unified"} {
				testutils.Assert(t, strings.Contains(err.Error(), want), "error %q must mention %s", err, want)
			}
		})
	}
}

func TestLoadL10nFileConfigUnreadableFile(t *testing.T) {
	dir := t.TempDir()
	// A directory named .happy.yaml exists but cannot be read as a file.
	if !testutils.NoError(t, os.Mkdir(filepath.Join(dir, ".happy.yaml"), 0o755)) {
		return
	}

	_, err := loadL10nFileConfig(dir)
	if !testutils.Error(t, err, "unreadable .happy.yaml must be an error") {
		return
	}
	testutils.Assert(t, strings.Contains(err.Error(), ".happy.yaml"), "error %q should mention .happy.yaml", err)
}
