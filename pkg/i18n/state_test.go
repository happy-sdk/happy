// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package i18n

import (
	"maps"
	"slices"
	"testing"

	"golang.org/x/text/language"
)

// restoreState snapshots the package-level translation state (the manager,
// the published snapshot and the current language) and restores it with
// t.Cleanup, so a test that registers translations or switches language does
// not leak into the next test or the next -count iteration.
func restoreState(t *testing.T) {
	t.Helper()

	// Initialize is a one-shot; snapshot only after it has run, or the
	// cleanup would roll back the bundle it loads.
	Initialize(language.English)

	m := mngr
	m.mu.Lock()
	langs := slices.Clone(m.langs)
	fallbackLang := m.fallbackLang
	currentLang := m.currentLang
	currentPrinter := m.currentPrinter
	fallbackPrinter := m.fallbackPrinter
	printerCache := maps.Clone(m.printerCache)
	dictionaries := cloneNested(m.dictionaries)
	queue := cloneNested(m.queue)
	initialized := m.initialized
	rootKeys := maps.Clone(m.rootKeys)
	keyToRoot := maps.Clone(m.keyToRoot)
	bundleSource := maps.Clone(m.bundleSource)
	bundleNotes := make(map[string]map[language.Tag]string, len(m.bundleNotes))
	for k, v := range m.bundleNotes {
		bundleNotes[k] = maps.Clone(v)
	}
	m.mu.Unlock()
	snap := loadSnapshot()
	cur := loadCurrentLang()

	t.Cleanup(func() {
		m.mu.Lock()
		m.langs = langs
		m.fallbackLang = fallbackLang
		m.currentLang = currentLang
		m.currentPrinter = currentPrinter
		m.fallbackPrinter = fallbackPrinter
		m.printerCache = printerCache
		m.dictionaries = dictionaries
		m.queue = queue
		m.initialized = initialized
		m.rootKeys = rootKeys
		m.keyToRoot = keyToRoot
		m.bundleSource = bundleSource
		m.bundleNotes = bundleNotes
		m.mu.Unlock()
		storeSnapshot(snap)
		storeCurrentLang(cur)
	})
}

func cloneNested(src map[language.Tag]map[string]any) map[language.Tag]map[string]any {
	if src == nil {
		return nil
	}
	dst := make(map[language.Tag]map[string]any, len(src))
	for lang, m := range src {
		dst[lang] = maps.Clone(m)
	}
	return dst
}
