// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"strings"
	"testing"

	json "encoding/json/v2"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/i18n"
	"golang.org/x/text/language"
)

func TestProcessEntriesForDisplay(t *testing.T) {
	entries := []i18n.TranslationEntry{
		{
			Key:      "app.fully.translated",
			Fallback: "Hello",
			Translations: map[language.Tag]string{
				language.French: "Bonjour",
			},
		},
		{
			Key:      "app.missing.french",
			Fallback: "World",
			Translations: map[language.Tag]string{
				language.German: "Welt",
			},
		},
	}
	langs := []language.Tag{language.French, language.German}

	t.Run("all languages, not missing-only", func(t *testing.T) {
		got := processEntriesForDisplay(entries, langs, language.Und, language.English, false)
		if !testutils.Equal(t, 2, len(got), "expected 2 entries, got %d", len(got)) {
			t.FailNow()
		}
		// Sorted by key: "app.fully.translated" < "app.missing.french"
		// app.fully.translated is missing German, so still "missing" overall
		testutils.Equal(t, "app.fully.translated", got[0].Key, "entry 0 = %+v", got[0])
		testutils.Equal(t, "missing", got[0].Status, "entry 0 = %+v", got[0])
	})

	t.Run("missing-only filters fully-translated entries", func(t *testing.T) {
		allTranslated := []i18n.TranslationEntry{
			{
				Key:      "app.complete",
				Fallback: "Hi",
				Translations: map[language.Tag]string{
					language.French: "Salut",
					language.German: "Hallo",
				},
			},
		}
		got := processEntriesForDisplay(allTranslated, langs, language.Und, language.English, true)
		if !testutils.Equal(t, 0, len(got), "expected fully-translated entry to be filtered out, got %d entries", len(got)) {
			return
		}
	})

	t.Run("target language narrows the check to one language", func(t *testing.T) {
		got := processEntriesForDisplay(entries, langs, language.French, language.English, false)
		if !testutils.Equal(t, 2, len(got), "expected 2 entries, got %d", len(got)) {
			t.FailNow()
		}
		for _, ks := range got {
			if !testutils.Equal(t, 1, len(ks.MissingLangs)+len(ks.TranslatedLangs), "expected exactly 1 language checked for key %q, got missing=%v translated=%v",
				ks.Key, ks.MissingLangs, ks.TranslatedLangs) {
				return
			}
		}
	})

	t.Run("fallback language checked via Fallback field", func(t *testing.T) {
		got := processEntriesForDisplay(entries, []language.Tag{language.English}, language.Und, language.English, false)
		for _, ks := range got {
			if !testutils.Equal(t, "ok", ks.Status, "expected fallback language to always be translated (Fallback is non-empty), got %+v", ks) {
				return
			}
		}
	})

	t.Run("results sorted by key", func(t *testing.T) {
		got := processEntriesForDisplay(entries, langs, language.Und, language.English, false)
		for i := 1; i < len(got); i++ {
			if !testutils.Assert(t, got[i-1].Key <= got[i].Key, "expected sorted keys, got %q before %q", got[i-1].Key, got[i].Key) {
				return
			}
		}
	})
}

func TestIsDependencyKeyForEntry(t *testing.T) {
	deps := map[string]bool{
		"com.github.some-dep": true,
	}

	tests := []struct {
		key  string
		want bool
	}{
		{"com.github.some-dep.feature.key", true},
		{"com.github.some-dep", true},
		{"com.github.other.feature.key", false},
		{"app.own.key", false},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			got, err := isDependencyKeyForEntry(tt.key, deps)
			if !testutils.NoError(t, err) {
				t.FailNow()
			}
			if !testutils.Equal(t, tt.want, got, "isDependencyKeyForEntry(%q) = %v, want %v", tt.key, got, tt.want) {
				return
			}
		})
	}
}

type listJSONOut struct {
	Keys           []listJSONKey  `json:"keys"`
	DependencyKeys *[]listJSONKey `json:"dependency_keys"`
}

func runListJSON(t *testing.T, module string, register func(prefix string), args ...string) listJSONOut {
	t.Helper()
	ensureI18nInitialized(t)
	sess, cleanup := newTestSessionInModule(t, module, "github.com/other/dep v1.0.0")
	t.Cleanup(cleanup)
	prefix, err := getAppModulePrefix(sess)
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if register != nil {
		register(prefix)
	}
	var rerr error
	out := captureStdout(t, func() {
		rerr = execL10n(t, sess, "list", append([]string{"--json"}, args...)...)
	})
	if !testutils.NoError(t, rerr) {
		t.FailNow()
	}
	var got listJSONOut
	if !testutils.NoError(t, json.Unmarshal([]byte(out), &got), "stdout is not JSON: %q", out) {
		t.FailNow()
	}
	return got
}

func TestListJSONMissingNothingMissing(t *testing.T) {
	// Keys other tests left in the process-global registry may lack English;
	// complete them so that nothing is missing for en whatever ran before.
	register := func(string) {
		for _, e := range i18n.GetAllTranslations() {
			if e.Fallback == "" {
				if _, ok := e.Translations[language.English]; !ok {
					if !testutils.NoError(t, i18n.RegisterTranslation(language.English, e.Key, "x")) {
						t.FailNow()
					}
				}
			}
		}
	}
	got := runListJSON(t, "keys.test/listjsonempty", register, "--missing", "--lang", "en")
	testutils.Assert(t, got.Keys != nil, "keys must be an empty array, not null")
	testutils.Equal(t, 0, len(got.Keys), "%+v", got.Keys)
	testutils.Assert(t, got.DependencyKeys == nil, "dependency_keys only with --with-deps")
}

func TestListJSONWithDeps(t *testing.T) {
	const depKey = "com.github.other.dep.listjson.k"
	register := func(prefix string) {
		for key, val := range map[string]string{prefix + ".k": "A", depKey: "D"} {
			if !testutils.NoError(t, i18n.RegisterTranslation(language.English, key, val)) {
				t.FailNow()
			}
		}
	}
	has := func(keys []listJSONKey, key string) bool {
		for _, k := range keys {
			if k.Key == key {
				return true
			}
		}
		return false
	}

	got := runListJSON(t, "keys.test/listjsondeps", register, "--with-deps")
	if !testutils.Assert(t, got.DependencyKeys != nil, "dependency_keys missing") {
		return
	}
	testutils.Assert(t, has(*got.DependencyKeys, depKey), "dependency key not in dependency_keys")
	testutils.Assert(t, !has(got.Keys, depKey), "dependency key leaked into keys")
	appHas := false
	for _, k := range got.Keys {
		appHas = appHas || strings.HasSuffix(k.Key, ".k")
	}
	testutils.Assert(t, appHas, "app key not in keys")

	got = runListJSON(t, "keys.test/listjsondeps", register)
	testutils.Assert(t, got.DependencyKeys == nil, "dependency_keys must be absent without --with-deps")
}
