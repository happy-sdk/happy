// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/i18n"
	"golang.org/x/text/language"
)

func TestTranslateWorklistMatchesInteractiveModeFiltering(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/translateworklisttest",
		"github.com/some/dependency v1.0.0",
	)
	defer cleanup()
	ensureI18nInitialized(t)

	nonce := time.Now().UnixNano()
	appKey := fmt.Sprintf("com.github.happy-sdk.translateworklisttest.unique.app%d", nonce)
	depKey := fmt.Sprintf("com.github.some.dependency.unique.dep%d", nonce)
	if err := i18n.RegisterTranslation(language.English, appKey, "App"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}
	if err := i18n.RegisterTranslation(language.English, depKey, "Dep"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}

	appOnly, err := translateWorklist(sess, language.French, false)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.Assert(t, !containsEntryKey(appOnly, depKey), "expected dependency key to be excluded when withDeps is false") {
		return
	}
	if !testutils.Assert(t, containsEntryKey(appOnly, appKey), "expected app key (missing in French) to be present") {
		return
	}

	withDeps, err := translateWorklist(sess, language.French, true)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.Assert(t, containsEntryKey(withDeps, depKey), "expected dependency key to be present when withDeps is true") {
		return
	}
}

func containsEntryKey(entries []i18n.TranslationEntry, key string) bool {
	for _, e := range entries {
		if e.Key == key {
			return true
		}
	}
	return false
}

func TestTranslateModelCycleLang(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/translatecycletest")
	defer cleanup()

	m := newTranslateModel(sess, language.French, false)
	m.langs = []language.Tag{language.French, language.German, language.Estonian}

	m.cycleLang(1)
	if !testutils.Equal(t, language.German, m.lang, "expected German after cycling forward from French, got %s", m.lang) {
		return
	}
	m.cycleLang(1)
	if !testutils.Equal(t, language.Estonian, m.lang, "expected Estonian, got %s", m.lang) {
		return
	}
	m.cycleLang(1)
	if !testutils.Equal(t, language.French, m.lang, "expected wraparound back to French, got %s", m.lang) {
		return
	}
	m.cycleLang(-1)
	if !testutils.Equal(t, language.Estonian, m.lang, "expected wraparound backward to Estonian, got %s", m.lang) {
		return
	}
}

func TestTranslateModelJumpToKeyAndEsc(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/translatejumptest")
	defer cleanup()
	ensureI18nInitialized(t)

	nonce := time.Now().UnixNano()
	key := fmt.Sprintf("com.github.happy-sdk.translatejumptest.unique.k%d", nonce)
	if err := i18n.RegisterTranslation(language.English, key, "Hello"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}
	if err := i18n.RegisterTranslation(language.French, key, "Bonjour"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}

	m := newTranslateModel(sess, language.French, false)
	m.jumpToKey(key)

	if !testutils.NotNil(t, m.manualEntry, "expected manualEntry to be set after jumpToKey") {
		t.FailNow()
	}
	if !testutils.Assert(t, m.manualEntry.Key == key, "manualEntry.Key = %q, want %q", m.manualEntry.Key, key) {
		return
	}
	// Regression: jumpToKey must default to the key's own source locale
	// (English here, since this is an unbundled key with no declared
	// source - see entrySourceLang), not whatever language was selected
	// before the jump (French) - see this function's own doc comment.
	if !testutils.Equal(t, language.English, m.lang, "expected jumpToKey to default to the source locale (English), got %s", m.lang) {
		return
	}
	if !testutils.Assert(t, strings.Contains(m.viewport.View(), "Hello"), "expected inspector content to show the source (English) text by default, got:\n%s", m.viewport.View()) {
		return
	}

	// The French translation is still reachable by cycling - source locale
	// is added to the cycle, it doesn't replace the target languages. Other
	// tests in this package register other languages globally too, so the
	// exact number of cycleLang(1) steps to reach French isn't fixed -
	// cycle until it's found (bounded by the cycle's own length, so this
	// can't loop forever if French were somehow unreachable).
	found := false
	for range m.languagesToCycle() {
		m.cycleLang(1)
		if m.lang == language.French {
			found = true
			break
		}
	}
	if !testutils.Assert(t, found, "expected French to be reachable by cycling") {
		t.FailNow()
	}
	if !testutils.Assert(t, strings.Contains(m.viewport.View(), "Bonjour"), "expected inspector content to show the French translation, got:\n%s", m.viewport.View()) {
		return
	}

	newM, _ := m.Update(tea.KeyPressMsg{Text: "esc", Code: tea.KeyEscape})
	if !testutils.Equal(t, nil, newM.manualEntry, "expected esc to clear manualEntry") {
		return
	}
}

func TestTranslateModelNoWorklistShowsPlaceholder(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/translateemptyworklisttest")
	defer cleanup()

	m := newTranslateModel(sess, language.French, false)
	content := m.View().Content
	if !testutils.Assert(t, strings.Contains(strings.ToLower(content), "language"), "expected view to render, got:\n%s", content) {
		return
	}
}

// TestTranslateModelHasNoSaveKeys is a regression test: this tab used to
// save an edited value on enter/ctrl+s. It's read-only for now (see
// translateModel's doc comment) - neither key should do anything besides
// whatever the viewport itself does with them (nothing, since viewport's
// own keymap doesn't bind either), and in particular must never dispatch a
// tea.Cmd (a save would have).
func TestTranslateModelHasNoSaveKeys(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/translatenosavetest")
	defer cleanup()
	ensureI18nInitialized(t)

	nonce := time.Now().UnixNano()
	key := fmt.Sprintf("com.github.happy-sdk.translatenosavetest.unique.k%d", nonce)
	if err := i18n.RegisterTranslation(language.English, key, "Hello"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}

	m := newTranslateModel(sess, language.French, false)
	for _, key := range []string{"enter", "ctrl+s"} {
		_, cmd := m.Update(tea.KeyPressMsg{Text: key})
		if !testutils.Nil(t, cmd, "expected no command for key %q on a read-only view", key) {
			return
		}
	}
}

func TestBuildInspectContentPlainString(t *testing.T) {
	ensureI18nInitialized(t)

	nonce := time.Now().UnixNano()
	key := fmt.Sprintf("com.github.happy-sdk.inspectplaintest.unique.k%d", nonce)
	if err := i18n.RegisterTranslation(language.English, key, "Hello {name}"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}
	if err := i18n.RegisterTranslation(language.French, key, "Bonjour {name}"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}

	var entries []i18n.TranslationEntry
	for _, e := range i18n.GetAllTranslations() {
		if e.Key == key {
			entries = append(entries, e)
		}
	}
	if !testutils.Equal(t, 1, len(entries), "expected exactly one entry for %q, got %d", key, len(entries)) {
		t.FailNow()
	}
	entry := entries[0]

	content := buildInspectContent(language.French, func() (i18n.TranslationEntry, bool) { return entry, true })
	if !testutils.Assert(t, strings.Contains(content, key), "expected content to mention the key, got:\n%s", content) {
		return
	}
	testutils.Assert(t, strings.Contains(content, "Bonjour {name}"), "expected content to show the French text, got:\n%s", content)
	testutils.Assert(t, strings.Contains(content, "Hello {name}"), "expected content to show the fallback text, got:\n%s", content)
	if !testutils.Assert(t, strings.Contains(content, "Arguments:") && strings.Contains(content, "name"), "expected content to list the \"name\" argument, got:\n%s", content) {
		return
	}
	if !testutils.Assert(t, !strings.Contains(content, "Message schema"), "did not expect a Message schema section for a plain string, got:\n%s", content) {
		return
	}
}

func TestBuildInspectContentRichMessageShowsFragmentsAndDescriptions(t *testing.T) {
	ensureI18nInitialized(t)

	nonce := time.Now().UnixNano()
	bundle := fmt.Sprintf("com.github.happy-sdk.inspectmessagetest.bundle%d", nonce)
	err := i18n.RegisterTranslations(language.Und, map[string]any{
		"version": float64(2),
		"bundle":  bundle,
		"locales": map[string]any{
			"en": map[string]any{
				"keys": map[string]any{
					"items": map[string]any{
						"$message": map[string]any{
							"msg": "{count_p}",
							"fragments": map[string]any{
								"count_p": map[string]any{
									"arg":   "count",
									"one":   "{count:d} item",
									"other": "{count:d} items",
								},
							},
							"description": map[string]any{
								"msg": "shown in the cart summary",
								"args": map[string]any{
									"count": map[string]any{"description": "number of items in the cart"},
								},
							},
						},
					},
				},
				"notes": "keep this short - shown in a narrow badge",
			},
		},
	})
	if !testutils.NoError(t, err, "RegisterTranslations failed") {
		t.FailNow()
	}

	key := bundle + ".items"
	var entry i18n.TranslationEntry
	found := false
	for _, e := range i18n.GetAllTranslations() {
		if e.Key == key {
			entry, found = e, true
		}
	}
	if !testutils.Assert(t, found, "expected %q to be registered", key) {
		t.FailNow()
	}

	content := buildInspectContent(language.English, func() (i18n.TranslationEntry, bool) { return entry, true })

	for _, want := range []string{
		"Message schema",
		"shown in the cart summary",
		"count_p",
		"one:",
		"{count:d} item",
		"other:",
		"{count:d} items",
		"Arguments:",
		"count",
		"number of items in the cart",
		"Translator note",
		"keep this short",
		"Bundle: " + bundle,
		"Source locale: en",
	} {
		if !testutils.Assert(t, strings.Contains(content, want), "expected content to contain %q, got:\n%s", want, content) {
			return
		}
	}
}

func TestBuildInspectContentMissingTranslationShowsPlaceholder(t *testing.T) {
	ensureI18nInitialized(t)

	nonce := time.Now().UnixNano()
	key := fmt.Sprintf("com.github.happy-sdk.inspectmissingtest.unique.k%d", nonce)
	if err := i18n.RegisterTranslation(language.English, key, "Hello"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}

	var entry i18n.TranslationEntry
	for _, e := range i18n.GetAllTranslations() {
		if e.Key == key {
			entry = e
		}
	}

	content := buildInspectContent(language.German, func() (i18n.TranslationEntry, bool) { return entry, true })
	if !testutils.Assert(t, strings.Contains(content, "de: (missing)"), "expected a (missing) placeholder for a locale with no translation, got:\n%s", content) {
		return
	}
}

func TestBuildInspectContentNoEntry(t *testing.T) {
	content := buildInspectContent(language.French, func() (i18n.TranslationEntry, bool) {
		return i18n.TranslationEntry{}, false
	})
	if !testutils.Assert(t, strings.Contains(strings.ToLower(content), "nothing to inspect"), "expected a placeholder message when there's nothing to inspect, got:\n%s", content) {
		return
	}
}

func TestTranslateModelRefreshWorklistClearsErrorOnSuccess(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/translaterefresherrtest")
	defer cleanup()
	ensureI18nInitialized(t)

	m := newTranslateModel(sess, language.French, false)
	if !testutils.Equal(t, "", m.errMsg, "unexpected initial error: %q", m.errMsg) {
		t.FailNow()
	}

	gomod := filepath.Join(sess.Opts().Get("app.fs.path.wd").String(), "go.mod")
	good, err := os.ReadFile(gomod)
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.NoError(t, os.Remove(gomod)) {
		return
	}

	m.cursor = 3
	m.refreshWorklist()
	if !testutils.Assert(t, m.errMsg != "", "expected errMsg to be set while go.mod is unreadable") {
		t.FailNow()
	}
	if !testutils.Equal(t, 0, m.cursor, "expected cursor reset on error, got %d", m.cursor) {
		return
	}
	if !testutils.Assert(t, strings.Contains(m.View().Content, "error:"), "expected View to show the error") {
		return
	}

	if !testutils.NoError(t, os.WriteFile(gomod, good, 0644)) {
		return
	}
	m.refreshWorklist()
	if !testutils.Equal(t, "", m.errMsg, "expected errMsg cleared after successful refresh, got %q", m.errMsg) {
		return
	}
	if !testutils.Assert(t, !strings.Contains(m.View().Content, "error:"), "View must not show a stale error, got:\n%s", m.View().Content) {
		return
	}
}

func TestTranslateModelUpdateNavigationAndDepsToggle(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/translatenavtest",
		"github.com/some/navdependency v1.0.0",
	)
	defer cleanup()
	ensureI18nInitialized(t)

	nonce := time.Now().UnixNano()
	depKey := fmt.Sprintf("com.github.some.navdependency.unique.dep%d", nonce)
	if err := i18n.RegisterTranslation(language.English, depKey, "Dep"); !testutils.NoError(t, err) {
		return
	}
	for i := 0; i < 3; i++ {
		key := fmt.Sprintf("com.github.happy-sdk.translatenavtest.unique.k%d.%d", nonce, i)
		if err := i18n.RegisterTranslation(language.English, key, "App"); !testutils.NoError(t, err) {
			return
		}
	}

	m := newTranslateModel(sess, language.French, false)
	n := len(m.worklist)
	if !testutils.Assert(t, n >= 3, "expected at least 3 worklist entries, got %d", n) {
		t.FailNow()
	}
	if !testutils.Assert(t, !containsEntryKey(m.worklist, depKey), "dependency key must be hidden without deps") {
		t.FailNow()
	}

	ctrl := func(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl} }

	m, _ = m.Update(ctrl('n'))
	if !testutils.Equal(t, 1, m.cursor, "ctrl+n: cursor = %d, want 1", m.cursor) {
		return
	}
	m, _ = m.Update(ctrl('p'))
	m, _ = m.Update(ctrl('p'))
	if !testutils.Assert(t, m.cursor == n-1, "ctrl+p from 0 should wrap to %d, got %d", n-1, m.cursor) {
		return
	}
	m, _ = m.Update(ctrl('n'))
	if !testutils.Equal(t, 0, m.cursor, "ctrl+n from last should wrap to 0, got %d", m.cursor) {
		return
	}

	m, _ = m.Update(ctrl('d'))
	if !testutils.Assert(t, m.withDeps, "ctrl+d should enable withDeps") {
		return
	}
	if !testutils.Assert(t, containsEntryKey(m.worklist, depKey), "ctrl+d should add dependency keys to the worklist") {
		return
	}
	m, _ = m.Update(ctrl('d'))
	if !testutils.Assert(t, !(m.withDeps || containsEntryKey(m.worklist, depKey)), "second ctrl+d should hide dependency keys again") {
		return
	}

	// esc with an active jump returns to the worklist and clears any error.
	m.jumpToKey(depKey)
	m.errMsg = "stale"
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if !testutils.Assert(t, !(m.manualEntry != nil || m.errMsg != ""), "esc should clear manualEntry and errMsg, got %v %q", m.manualEntry, m.errMsg) {
		return
	}
}
