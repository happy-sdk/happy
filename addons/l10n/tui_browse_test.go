// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/i18n"
	"golang.org/x/text/language"
)

func TestBuildBrowseItemsExcludesDepsByDefault(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/browseitemstest",
		"github.com/some/dependency v1.0.0",
	)
	defer cleanup()
	ensureI18nInitialized(t)

	nonce := time.Now().UnixNano()
	appKey := fmt.Sprintf("com.github.happy-sdk.browseitemstest.unique.app%d", nonce)
	depKey := fmt.Sprintf("com.github.some.dependency.unique.dep%d", nonce)
	if err := i18n.RegisterTranslation(language.English, appKey, "App"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}
	if err := i18n.RegisterTranslation(language.English, depKey, "Dep"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}

	appOnly := buildBrowseItems(sess, false, false, browseSearchByKey, i18n.GetFallbackLanguage())
	if !testutils.Assert(t, !containsBrowseKey(appOnly, depKey), "expected dependency key to be excluded when withDeps is false") {
		return
	}
	if !testutils.Assert(t, containsBrowseKey(appOnly, appKey), "expected app key to be present when withDeps is false") {
		return
	}

	withDeps := buildBrowseItems(sess, true, false, browseSearchByKey, i18n.GetFallbackLanguage())
	if !testutils.Assert(t, containsBrowseKey(withDeps, depKey), "expected dependency key to be present when withDeps is true") {
		return
	}
}

func containsBrowseKey(items []list.Item, key string) bool {
	for _, item := range items {
		if item.FilterValue() == key {
			return true
		}
	}
	return false
}

func TestBrowseModelToggleKeysIgnoredWhileFiltering(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/browsefiltertest")
	defer cleanup()
	ensureI18nInitialized(t)

	// The list's "/" filter keybinding is only enabled when it has items
	// (see bubbles/v2/list's updateKeybindings), so this test needs at
	// least one registered translation to actually exercise filter mode.
	key := fmt.Sprintf("com.github.happy-sdk.browsefiltertest.unique.k%d", time.Now().UnixNano())
	if err := i18n.RegisterTranslation(language.English, key, "Value"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}

	m := newBrowseModel(sess, false)
	m.list.SetSize(80, 20)
	m.Invalidate()

	// Enter filtering mode.
	newM, _ := m.Update(tea.KeyPressMsg{Text: "/", Code: '/'})
	if !testutils.Assert(t, newM.list.SettingFilter(), "expected '/' to enter filter mode") {
		t.FailNow()
	}

	before := newM.withDeps
	newM, _ = newM.Update(tea.KeyPressMsg{Text: "d", Code: 'd'})
	if !testutils.Assert(t, newM.withDeps == before, "expected 'd' typed while filtering to be treated as filter text, not a toggle") {
		return
	}
}

func TestBrowseModelDToggleOutsideFilter(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/browsetoggletest")
	defer cleanup()

	m := newBrowseModel(sess, false)
	m.list.SetSize(80, 20)

	newM, cmd := m.Update(tea.KeyPressMsg{Text: "d", Code: 'd'})
	if !testutils.Nil(t, cmd, "expected no command from toggling deps") {
		return
	}
	if !testutils.Assert(t, newM.withDeps, "expected 'd' to toggle withDeps on") {
		return
	}
}

func TestBrowseModelEnterSendsSelectKeyMsg(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/browseentertest")
	defer cleanup()
	ensureI18nInitialized(t)

	nonce := time.Now().UnixNano()
	key := fmt.Sprintf("com.github.happy-sdk.browseentertest.unique.k%d", nonce)
	if err := i18n.RegisterTranslation(language.English, key, "Value"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}

	m := newBrowseModel(sess, false)
	m.list.SetSize(80, 20)
	m.Invalidate()

	// Select the item we just registered so enter's message is deterministic.
	for i, item := range m.list.Items() {
		if bi, ok := item.(browseItem); ok && bi.key == key {
			m.list.Select(i)
		}
	}

	_, cmd := m.Update(tea.KeyPressMsg{Text: "enter", Code: tea.KeyEnter})
	if !testutils.NotNil(t, cmd, "expected enter to produce a command") {
		t.FailNow()
	}
	msg, ok := cmd().(browseSelectKeyMsg)
	if !testutils.Assert(t, ok, "expected browseSelectKeyMsg, got %T", msg) {
		t.FailNow()
	}
	if !testutils.Assert(t, msg.Key == key, "Key = %q, want %q", msg.Key, key) {
		return
	}
}

func TestBrowseModelSToggleSearchMode(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/browsesearchmodetest")
	defer cleanup()

	m := newBrowseModel(sess, false)
	m.list.SetSize(80, 20)

	if !testutils.Equal(t, browseSearchByKey, m.searchMode, "initial searchMode = %v, want browseSearchByKey", m.searchMode) {
		t.FailNow()
	}
	keyTitle := m.list.Title

	newM, cmd := m.Update(tea.KeyPressMsg{Text: "s", Code: 's'})
	if !testutils.Nil(t, cmd, "expected no command from toggling search mode") {
		return
	}
	if !testutils.Equal(t, browseSearchByContent, newM.searchMode, "expected 's' to switch searchMode to browseSearchByContent") {
		return
	}
	if !testutils.Assert(t, newM.list.Title != keyTitle, "expected list.Title to change after switching search mode") {
		return
	}

	backM, _ := newM.Update(tea.KeyPressMsg{Text: "s", Code: 's'})
	if !testutils.Equal(t, browseSearchByKey, backM.searchMode, "expected a second 's' to switch searchMode back to browseSearchByKey") {
		return
	}
	if !testutils.Assert(t, backM.list.Title == keyTitle, "expected list.Title to be restored after switching back to key mode") {
		return
	}
}

func TestBrowseModelSToggleIgnoredWhileFiltering(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/browsesearchmodefiltertest")
	defer cleanup()
	ensureI18nInitialized(t)

	key := fmt.Sprintf("com.github.happy-sdk.browsesearchmodefiltertest.unique.k%d", time.Now().UnixNano())
	if err := i18n.RegisterTranslation(language.English, key, "Value"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}

	m := newBrowseModel(sess, false)
	m.list.SetSize(80, 20)
	m.Invalidate()

	newM, _ := m.Update(tea.KeyPressMsg{Text: "/", Code: '/'})
	if !testutils.Assert(t, newM.list.SettingFilter(), "expected '/' to enter filter mode") {
		t.FailNow()
	}

	before := newM.searchMode
	newM, _ = newM.Update(tea.KeyPressMsg{Text: "s", Code: 's'})
	if !testutils.Assert(t, newM.searchMode == before, "expected 's' typed while filtering to be treated as filter text, not a mode toggle") {
		return
	}
}

func TestBrowseModelCycleContentLangWrapsBothDirections(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/browsecyclelangtest")
	defer cleanup()
	ensureI18nInitialized(t)

	nonce := time.Now().UnixNano()
	key := fmt.Sprintf("com.github.happy-sdk.browsecyclelangtest.unique.k%d", nonce)
	if err := i18n.RegisterTranslation(language.English, key, "Value"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}
	if err := i18n.RegisterTranslation(language.Estonian, key, "Väärtus"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}

	langs := browseContentLanguages()
	if !testutils.Assert(t, len(langs) >= 2, "expected at least 2 registered languages for a meaningful wrap test, got %d (%v)", len(langs), langs) {
		t.FailNow()
	}

	m := newBrowseModel(sess, false)
	m.list.SetSize(80, 20)

	// Cycling backward from the first language should wrap to the last.
	m.contentLang = langs[0]
	m.cycleContentLang(-1)
	if !testutils.Assert(t, m.contentLang == langs[len(langs)-1], "cycleContentLang(-1) from first = %v, want wrap to last %v", m.contentLang, langs[len(langs)-1]) {
		return
	}

	// Cycling forward from the last language should wrap to the first.
	m.contentLang = langs[len(langs)-1]
	m.cycleContentLang(1)
	if !testutils.Assert(t, m.contentLang == langs[0], "cycleContentLang(1) from last = %v, want wrap to first %v", m.contentLang, langs[0]) {
		return
	}

	// A middle step (not wrapping) should just move by one.
	if len(langs) >= 3 {
		m.contentLang = langs[1]
		m.cycleContentLang(1)
		if !testutils.Assert(t, m.contentLang == langs[2], "cycleContentLang(1) from middle = %v, want %v", m.contentLang, langs[2]) {
			return
		}
	}
}

func TestBrowseModelCycleContentLangKeysOutsideFilter(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/browsecyclelangkeystest")
	defer cleanup()
	ensureI18nInitialized(t)

	nonce := time.Now().UnixNano()
	key := fmt.Sprintf("com.github.happy-sdk.browsecyclelangkeystest.unique.k%d", nonce)
	if err := i18n.RegisterTranslation(language.English, key, "Value"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}
	if err := i18n.RegisterTranslation(language.Estonian, key, "Väärtus"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}

	m := newBrowseModel(sess, false)
	m.list.SetSize(80, 20)
	before := m.contentLang

	newM, cmd := m.Update(tea.KeyPressMsg{Text: "]", Code: ']'})
	if !testutils.Nil(t, cmd, "expected no command from cycling contentLang") {
		return
	}
	if !testutils.Assert(t, newM.contentLang != before, "expected ']' to change contentLang when at least 2 languages are registered") {
		return
	}

	backM, _ := newM.Update(tea.KeyPressMsg{Text: "[", Code: '['})
	if !testutils.Assert(t, backM.contentLang == before, "expected '[' to undo the ']' cycle: got %v, want %v", backM.contentLang, before) {
		return
	}
}

func TestBuildBrowseItemsContentModeUsesRawTranslationText(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/browsecontentmodetest")
	defer cleanup()
	ensureI18nInitialized(t)

	nonce := time.Now().UnixNano()
	withEstonian := fmt.Sprintf("com.github.happy-sdk.browsecontentmodetest.unique.with%d", nonce)
	withoutEstonian := fmt.Sprintf("com.github.happy-sdk.browsecontentmodetest.unique.without%d", nonce)

	if err := i18n.RegisterTranslation(language.English, withEstonian, "Hello"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}
	if err := i18n.RegisterTranslation(language.Estonian, withEstonian, "Tere"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}
	if err := i18n.RegisterTranslation(language.English, withoutEstonian, "Goodbye"); !testutils.NoError(t, err, "RegisterTranslation failed") {
		t.FailNow()
	}

	items := buildBrowseItems(sess, false, false, browseSearchByContent, language.Estonian)

	var found, foundWithout bool
	for _, it := range items {
		bi, ok := it.(browseItem)
		if !ok {
			continue
		}
		switch bi.key {
		case withEstonian:
			found = true
			if !testutils.Equal(t, "Tere", bi.FilterValue(), "FilterValue() = %q, want the raw registered text %q", bi.FilterValue(), "Tere") {
				return
			}
			if !testutils.Assert(t, !strings.Contains(bi.FilterValue(), "MISSING"), "FilterValue() contains rendered-missing-arg noise: %q", bi.FilterValue()) {
				return
			}
		case withoutEstonian:
			foundWithout = true
			if !testutils.Equal(t, "", bi.FilterValue(), "FilterValue() for a key with no Estonian translation = %q, want empty", bi.FilterValue()) {
				return
			}
			if !testutils.Assert(t, strings.Contains(bi.Description(), "no translation for"), "Description() = %q, want a no-translation placeholder", bi.Description()) {
				return
			}
		}
	}
	if !testutils.Assert(t, found, "expected the Estonian-translated key to be present in content-mode items") {
		t.FailNow()
	}
	if !testutils.Assert(t, foundWithout, "expected the key with no Estonian translation to still be LISTED in content-mode items, not hidden") {
		t.FailNow()
	}
}

func TestDescribeContentPreviewTruncatesLongContent(t *testing.T) {
	long := strings.Repeat("a", browseContentPreviewRunes+10)
	preview := describeContentPreview(long, language.English)
	runes := []rune(preview)
	if !testutils.Assert(t, len(runes) == browseContentPreviewRunes+1, "preview length = %d, want %d (truncated text + ellipsis)", len(runes), browseContentPreviewRunes+1) {
		t.FailNow()
	}
	if !testutils.Equal(t, '…', runes[len(runes)-1], "expected preview to end with an ellipsis, got %q", preview) {
		return
	}

	short := "short text"
	if !testutils.Assert(t, describeContentPreview(short, language.English) == short, "expected short content to be returned unchanged, without truncation") {
		return
	}

	if got := describeContentPreview("", language.Estonian); !testutils.Equal(t, "(no translation for et)", got, "describeContentPreview(\"\", et) = %q, want %q", got, "(no translation for et)") {
		return
	}
}

func TestBrowseModelWindowSizeMsg(t *testing.T) {
	sess, cleanup := newTestSessionInModule(t, "github.com/happy-sdk/browsesizetest")
	defer cleanup()

	m := newBrowseModel(sess, false)
	newM, cmd := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if !testutils.Nil(t, cmd, "expected no command from a resize") {
		return
	}
	if !testutils.Equal(t, 100, newM.list.Width(), "list width = %d, want 100", newM.list.Width()) {
		return
	}
}
