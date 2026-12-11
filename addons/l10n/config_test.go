// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"golang.org/x/text/language"
)

func TestLoadL10nFileConfigNoFile(t *testing.T) {
	dir := t.TempDir()

	cnf, err := loadL10nFileConfig(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cnf.isUnified() {
		t.Error("expected per-lang layout by default")
	}
	if got := cnf.filenamePattern(); got != defaultPerLangFilenamePattern {
		t.Errorf("filenamePattern() = %q, want %q", got, defaultPerLangFilenamePattern)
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
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cnf.isUnified() {
		t.Error("expected per-lang layout when l10n: key is absent")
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
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cnf.isUnified() {
		t.Error("expected unified layout")
	}
	if got := cnf.filenamePattern(); got != defaultUnifiedFilename {
		t.Errorf("filenamePattern() = %q, want %q", got, defaultUnifiedFilename)
	}
	want := filepath.Join(dir, "l10n", defaultUnifiedFilename)
	if got, err := cnf.appFilePath(filepath.Join(dir, "l10n"), language.German); err != nil || got != want {
		t.Errorf("appFilePath() = %q, want %q", got, want)
	}
}

func TestLoadL10nFileConfigCustomFilename(t *testing.T) {
	dir := t.TempDir()
	writeHappyYAML(t, dir, `
l10n:
  layout: per-lang
  filename: "app.{lang}.strings.json"
`)

	cnf, err := loadL10nFileConfig(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := filepath.Join(dir, "l10n", "app.et.strings.json")
	if got, err := cnf.appFilePath(filepath.Join(dir, "l10n"), language.Estonian); err != nil || got != want {
		t.Errorf("appFilePath() = %q, want %q", got, want)
	}
}

func TestAppFilePathPerLangDefault(t *testing.T) {
	cnf := defaultL10nFileConfig()
	want := filepath.Join("l10n", "fr.json")
	if got, err := cnf.appFilePath("l10n", language.French); err != nil || got != want {
		t.Errorf("appFilePath() = %q, want %q", got, want)
	}
}

func writeHappyYAML(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ".happy.yaml"), []byte(content), 0644); err != nil {
		t.Fatalf("failed to write .happy.yaml: %v", err)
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
