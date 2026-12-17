// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"encoding/json"
	"fmt"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/i18n"
	"github.com/happy-sdk/happy/sdk/session"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/text/language"
)

func TestExtractRootKey(t *testing.T) {
	tests := []struct {
		key  string
		want string
	}{
		{"a.b.c", "a.b.c"}, // too short (< 5 parts), returned as-is
		{"com.github.happy-sdk.happy.cli", "com.github.happy-sdk.happy.cli"},
		{"com.github.happy-sdk.happy.sdk.cli.flags.version", "com.github.happy-sdk.happy.sdk.cli"},
		{"com.github.happy-sdk.happy.pkg.vars.varflag.foo", "com.github.happy-sdk.happy.pkg.vars"},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			got := extractRootKey(tt.key)
			testutils.Equal(t, tt.want, got, "extractRootKey(%q)", tt.key)
		})
	}
}

func TestExtractRootKeyFromDeps(t *testing.T) {
	deps := map[string]bool{
		"com.github.vendor.lib":              true,
		"com.github.happy-sdk.happy":         true,
		"com.github.happy-sdk.happy.sdk.cli": true,
	}
	tests := []struct {
		key  string
		want string
	}{
		{"com.github.vendor.lib.flags.version", "com.github.vendor.lib"},
		{"com.github.vendor.lib.a.b.c.d", "com.github.vendor.lib"},
		// longest matching dependency wins
		{"com.github.happy-sdk.happy.sdk.cli.flags.version", "com.github.happy-sdk.happy.sdk.cli"},
		{"com.github.happy-sdk.happy.pkg.vars.foo", "com.github.happy-sdk.happy"},
		// no match: fall back to the segment heuristic
		{"org.other.a.b.c.d", "org.other.a.b.c"},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			testutils.Equal(t, tt.want, extractRootKeyFromDeps(tt.key, deps), "extractRootKeyFromDeps(%q)", tt.key)
		})
	}
}

func TestSetNestedValue(t *testing.T) {
	t.Run("creates nested structure", func(t *testing.T) {
		m := map[string]any{}
		testutils.NoError(t, setNestedValue(m, "cmd.help.description", "value"))

		want := map[string]any{
			"cmd": map[string]any{
				"help": map[string]any{
					"description": "value",
				},
			},
		}
		testutils.EqualAny(t, want, m, "setNestedValue result")
	})

	t.Run("reuses existing nested map", func(t *testing.T) {
		m := map[string]any{
			"cmd": map[string]any{
				"existing": "other",
			},
		}
		testutils.NoError(t, setNestedValue(m, "cmd.help", "value"))

		cmd, ok := m["cmd"].(map[string]any)
		if !testutils.Assert(t, ok, "expected cmd to remain a map") {
			return
		}
		testutils.Equal[any](t, "other", cmd["existing"], "expected existing sibling key to be preserved")
		testutils.Equal[any](t, "value", cmd["help"], "expected help to be set to value")
	})

	t.Run("single-level key", func(t *testing.T) {
		m := map[string]any{}
		testutils.NoError(t, setNestedValue(m, "key", "value"))
		testutils.Equal[any](t, "value", m["key"], "m[key]")
	})

	t.Run("overwrites existing leaf with leaf", func(t *testing.T) {
		m := map[string]any{"a": map[string]any{"b": "old"}}
		testutils.NoError(t, setNestedValue(m, "a.b", "new"))
		testutils.Equal[any](t, "new", m["a"].(map[string]any)["b"], "a.b")
	})

	t.Run("rejects string in the way of a subtree", func(t *testing.T) {
		m := map[string]any{"a": "leaf"}
		testutils.Error(t, setNestedValue(m, "a.b", "v"), "a is a string")
		testutils.Equal[any](t, "leaf", m["a"], "m[a] must be untouched")
	})

	t.Run("rejects leaf replacing a subtree", func(t *testing.T) {
		sub := map[string]any{"b": "x"}
		m := map[string]any{"a": sub}
		testutils.Error(t, setNestedValue(m, "a", "v"), "a is a subtree")
		testutils.EqualAny(t, map[string]any{"a": sub}, m, "m must be untouched")
	})
}

func readJSONFile(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if !testutils.NoError(t, err, "failed to read %s", path) {
		t.FailNow()
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); !testutils.NoError(t, err, "failed to parse %s", path) {
		t.FailNow()
	}
	return m
}

func TestWriteAppTranslationPerLang(t *testing.T) {
	dir := t.TempDir()
	l10nDir := filepath.Join(dir, "l10n")
	cnf := defaultL10nFileConfig()

	path, err := writeAppTranslation(l10nDir, cnf, language.Estonian, "help.description", "Abi")
	if !testutils.NoError(t, err, "unexpected error") {
		return
	}
	testutils.Equal(t, filepath.Join(l10nDir, "et.json"), path, "path")

	m := readJSONFile(t, path)
	help, ok := m["help"].(map[string]any)
	if !testutils.Assert(t, ok, "expected nested help map, got %#v", m) {
		return
	}
	testutils.Equal[any](t, "Abi", help["description"], "help.description")
}

func TestWriteAppTranslationPerLangPreservesSiblingKeys(t *testing.T) {
	dir := t.TempDir()
	l10nDir := filepath.Join(dir, "l10n")
	cnf := defaultL10nFileConfig()

	if _, err := writeAppTranslation(l10nDir, cnf, language.German, "help.description", "Hilfe"); !testutils.NoError(t, err, "unexpected error") {
		return
	}
	path, err := writeAppTranslation(l10nDir, cnf, language.German, "help.usage", "Verwendung")
	if !testutils.NoError(t, err, "unexpected error") {
		return
	}

	m := readJSONFile(t, path)
	help := m["help"].(map[string]any)
	testutils.Equal[any](t, "Hilfe", help["description"], "expected earlier sibling key help.description to survive")
	testutils.Equal[any](t, "Verwendung", help["usage"], "help.usage")
}

func TestWriteAppTranslationUnifiedPreservesOtherLanguages(t *testing.T) {
	dir := t.TempDir()
	l10nDir := filepath.Join(dir, "l10n")
	cnf := l10nFileConfig{Layout: string(layoutUnified)}

	if _, err := writeAppTranslation(l10nDir, cnf, language.German, "help.description", "Hilfe"); !testutils.NoError(t, err, "unexpected error") {
		return
	}
	path, err := writeAppTranslation(l10nDir, cnf, language.Estonian, "help.description", "Abi")
	if !testutils.NoError(t, err, "unexpected error") {
		return
	}
	testutils.Equal(t, filepath.Join(l10nDir, defaultUnifiedFilename), path, "path")

	m := readJSONFile(t, path)

	de, ok := m["de"].(map[string]any)
	if !testutils.Assert(t, ok, "expected the earlier-saved German entry to still be present, got %#v", m) {
		return
	}
	deHelp := de["help"].(map[string]any)
	testutils.Equal[any](t, "Hilfe", deHelp["description"], "expected German translation saved first to survive the Estonian save")

	et := m["et"].(map[string]any)
	etHelp := et["help"].(map[string]any)
	testutils.Equal[any](t, "Abi", etHelp["description"], "et.help.description")
}

func TestWriteAppTranslationUnifiedCustomFilename(t *testing.T) {
	dir := t.TempDir()
	l10nDir := filepath.Join(dir, "l10n")
	cnf := l10nFileConfig{Layout: string(layoutUnified), Filename: "strings.json"}

	path, err := writeAppTranslation(l10nDir, cnf, language.French, "greeting", "Bonjour")
	if !testutils.NoError(t, err, "unexpected error") {
		return
	}
	testutils.Equal(t, filepath.Join(l10nDir, "strings.json"), path, "path")
}

func TestWriteDependencyTranslationPreservesOtherEntries(t *testing.T) {
	dir := t.TempDir()
	l10nDir := filepath.Join(dir, "l10n")

	// Root keys deliberately contain no dots here: setNestedValue (exercised
	// separately in TestSetNestedValue) splits the whole "rootKey.lang.key"
	// path on ".", so a dotted root key like a real reverse-DNS module
	// identifier nests one map level per segment rather than staying a
	// single top-level key. That's existing, unchanged behavior - this test
	// is only about writeDependencyTranslation's read-modify-write, so it
	// sidesteps that by using single-segment root keys.
	rootA := "vendorone"
	rootB := "vendortwo"

	if _, err := writeDependencyTranslation(l10nDir, rootA, language.German, "flags.version", "Version"); !testutils.NoError(t, err, "unexpected error") {
		return
	}
	path, err := writeDependencyTranslation(l10nDir, rootB, language.German, "greeting", "Hallo")
	if !testutils.NoError(t, err, "unexpected error") {
		return
	}
	testutils.Equal(t, filepath.Join(l10nDir, "dependencies.json"), path, "path")

	m := readJSONFile(t, path)
	a := m[rootA].(map[string]any)["de"].(map[string]any)
	testutils.Equal[any](t, "Version", a["flags"].(map[string]any)["version"], "expected earlier dependency entry for %s to survive", rootA)
	b := m[rootB].(map[string]any)["de"].(map[string]any)
	testutils.Equal[any](t, "Hallo", b["greeting"], "greeting")
}

func TestSaveTranslationRejectsNonBoundaryPrefix(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/acme/app")
	defer cleanup()

	prefix, err := getAppModulePrefix(sess)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	root, err := findModuleRoot(sess)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}

	for _, key := range []string{
		prefix + "2.foo",
		prefix + "lication.help.x",
		prefix,
	} {
		t.Run(key, func(t *testing.T) {
			path, err := saveTranslation(sess, language.English, key, "v")
			if !testutils.Error(t, err, "expected error for key %q, got path %q", key, path) {
				return
			}
			_, serr := os.Stat(filepath.Join(root, "l10n"))
			testutils.Assert(t, os.IsNotExist(serr), "l10n dir should not exist after rejected key, stat err: %v", serr)
		})
	}
}

// captureStdout runs fn and returns what it wrote to os.Stdout.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()
	// Drain concurrently: output larger than the pipe buffer would otherwise
	// block fn forever.
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	fn()
	_ = w.Close()
	return <-done
}

func TestTranslateSpecificKeyInteractive(t *testing.T) {
	setup := func(t *testing.T) (*session.Context, string, string) {
		t.Helper()
		// i18n keeps registered translations across Initialize calls, so each
		// setup gets its own key namespace to stay independent of earlier runs.
		sess, cleanup := newTestSessionInModule(t, uniqueTestModule())
		t.Cleanup(cleanup)
		prefix, err := getAppModulePrefix(sess)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		root, err := findModuleRoot(sess)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		i18n.Initialize(language.English)
		reg := func(tag language.Tag, key, v string) {
			if err := i18n.RegisterTranslation(tag, key, v); !testutils.NoError(t, err) {
				t.FailNow()
			}
		}
		// every built-in language but the fallback lacks ".missing".
		reg(language.English, prefix+".missing", "Hello")
		reg(language.English, prefix+".complete", "Bye")
		for _, l := range i18n.GetLanguages() {
			if l != language.English {
				reg(l, prefix+".complete", "Nägemist")
			}
		}
		return sess, prefix, root
	}

	t.Run("missing in other language is prompted and saved", func(t *testing.T) {
		sess, prefix, root := setup(t)
		setStdin(t, "x\n")
		out := captureStdout(t, func() {
			if err := translateSpecificKeyInteractive(sess, prefix+".missing"); !testutils.NoError(t, err, "unexpected error") {
				t.FailNow()
			}
		})
		testutils.Assert(t, !strings.Contains(out, "already fully translated"), "key reported as fully translated:\n%s", out)
		var found bool
		_ = filepath.WalkDir(filepath.Join(root, "l10n"), func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if b, _ := os.ReadFile(p); strings.Contains(string(b), `"x"`) {
					found = true
				}
			}
			return nil
		})
		testutils.Assert(t, found, "et translation was not written under %s", root)
	})

	t.Run("complete key writes nothing", func(t *testing.T) {
		sess, prefix, root := setup(t)
		setStdin(t, "x\n")
		out := captureStdout(t, func() {
			if err := translateSpecificKeyInteractive(sess, prefix+".complete"); !testutils.NoError(t, err, "unexpected error") {
				t.FailNow()
			}
		})
		testutils.ContainsString(t, out, "already fully translated", "expected fully translated message, got:\n%s", out)
		_, err := os.Stat(filepath.Join(root, "l10n"))
		testutils.Assert(t, os.IsNotExist(err), "l10n dir should not exist, stat err: %v", err)
	})

	t.Run("unknown key errors", func(t *testing.T) {
		sess, prefix, _ := setup(t)
		captureStdout(t, func() {
			if err := translateSpecificKeyInteractive(sess, prefix+".nope"); !testutils.Error(t, err, "expected error for unknown key") {
				t.FailNow()
			}
		})
	})
}

func TestWriteTranslationRejectsKeyConflicts(t *testing.T) {
	l10nDir := filepath.Join(t.TempDir(), "l10n")
	cnf := defaultL10nFileConfig()

	path, err := writeAppTranslation(l10nDir, cnf, language.Estonian, "a", "leaf")
	if !testutils.NoError(t, err) {
		return
	}
	before, err := os.ReadFile(path)
	if !testutils.NoError(t, err) {
		return
	}
	_, err = writeAppTranslation(l10nDir, cnf, language.Estonian, "a.b", "x")
	testutils.Error(t, err, "app: subtree under leaf must be rejected")
	after, _ := os.ReadFile(path)
	testutils.Equal(t, string(before), string(after), "file must be unchanged")

	_, err = writeDependencyTranslation(l10nDir, "root", language.Estonian, "k", "v")
	if !testutils.NoError(t, err) {
		return
	}
	_, err = writeDependencyTranslation(l10nDir, "root", language.Estonian, "k.sub", "v")
	testutils.Error(t, err, "dep: subtree under leaf must be rejected")
}

var testModuleSeq atomic.Int64

// uniqueTestModule returns a module path whose translation keys no other test
// run has registered (i18n state is process-global).
func uniqueTestModule() string {
	return fmt.Sprintf("github.com/acme/app%d", testModuleSeq.Add(1))
}

func TestSetTranslationRejectsUnknownKey(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, uniqueTestModule())
	defer cleanup()
	prefix, err := getAppModulePrefix(sess)
	if !testutils.NoError(t, err) {
		return
	}
	root, err := findModuleRoot(sess)
	if !testutils.NoError(t, err) {
		return
	}
	i18n.Initialize(language.English)
	if err := i18n.RegisterTranslation(language.English, prefix+".known", "Hello"); !testutils.NoError(t, err) {
		return
	}

	typo := prefix + ".typo"
	var serr error
	captureStdout(t, func() { serr = setTranslation(sess, language.Estonian, typo, "x") })
	if testutils.Error(t, serr, "unknown key must be rejected") {
		testutils.ContainsString(t, serr.Error(), typo, "error must name the key")
	}
	_, statErr := os.Stat(filepath.Join(root, "l10n"))
	testutils.Assert(t, os.IsNotExist(statErr), "l10n dir must not exist after rejected key, stat err: %v", statErr)
	for _, e := range i18n.GetAllTranslations() {
		testutils.Assert(t, e.Key != typo, "typo key must not be registered")
	}

	captureStdout(t, func() { serr = setTranslation(sess, language.Estonian, prefix+".known", "Tere") })
	if !testutils.NoError(t, serr, "known key must save") {
		return
	}
	_, statErr = os.Stat(filepath.Join(root, "l10n"))
	testutils.NoError(t, statErr, "l10n dir must exist after saving a known key")
}

func TestSaveTranslationRejectsDependencyRootKey(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/acme/app", "github.com/acme/dep v1.0.0")
	defer cleanup()
	root, err := findModuleRoot(sess)
	if !testutils.NoError(t, err) {
		return
	}
	deps, err := getDependencyIdentifiers(sess)
	if !testutils.NoError(t, err) {
		return
	}
	var rootKey string
	for id, isDep := range deps {
		if isDep && (rootKey == "" || id < rootKey) {
			rootKey = id
		}
	}
	if !testutils.Assert(t, rootKey != "", "test module has no dependency identifiers") {
		return
	}
	_, err = saveTranslation(sess, language.Estonian, rootKey, "v")
	testutils.Error(t, err, "dependency root key must be rejected")
	_, statErr := os.Stat(filepath.Join(root, "l10n"))
	testutils.Assert(t, os.IsNotExist(statErr), "l10n dir must not exist, stat err: %v", statErr)
}
