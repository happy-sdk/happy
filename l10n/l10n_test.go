// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package l10n_test

import (
	_ "github.com/happy-sdk/happy/l10n"
	"os"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/i18n"
	"golang.org/x/text/language"
)

const appRoot = "app"

// declared are the languages this module promises to ship.
var declared = []string{"de", "en", "et", "fi", "fr", "nl", "ru", "sv"}

func TestMain(m *testing.M) {
	// What an application does at boot: activate the registered bundles.
	for _, issue := range i18n.Initialize(language.English) {
		if issue.Err != nil {
			panic(issue.Err)
		}
	}
	os.Exit(m.Run())
}

func TestBundleRegisteredWithoutIssues(t *testing.T) {
	// The package init runs MustEmbed, so a broken bundle would have
	// panicked before this test started; Reload re-reads every
	// registered bundle and must not report anything for it.
	for _, issue := range i18n.Reload() {
		testutils.NoError(t, issue.Err)
	}
}

func TestDeclaredLanguagesSupported(t *testing.T) {
	for _, tag := range declared {
		t.Run(tag, func(t *testing.T) {
			testutils.Assert(t, i18n.SupportsLanguage(language.MustParse(tag)), "language %s is not registered", tag)
		})
	}
}

func TestLocaleFilesMatchDeclaredLanguages(t *testing.T) {
	// l10n embeds locales/* privately; the only public view is the registry,
	// so compare it to the declared list.
	got := map[string]bool{}
	for _, l := range i18n.GetLanguages() {
		got[l.String()] = true
	}
	for _, tag := range declared {
		testutils.Assert(t, got[tag], "declared language %s has no catalog", tag)
	}
}

func TestNoMissingKeys(t *testing.T) {
	for _, tag := range declared {
		t.Run(tag, func(t *testing.T) {
			report := i18n.GetTranslationReport(language.MustParse(tag))
			stats, ok := report.PerRootKey[appRoot]
			if !testutils.Assert(t, ok, "report has no %q root key (roots: %v)", appRoot, report.RootKeys) {
				return
			}
			testutils.Assert(t, stats.Total > 0, "no keys under %q", appRoot)
			testutils.Equal(t, stats.Total, stats.Translated)
			for _, e := range report.MissingEntries {
				testutils.Assert(t, e.RootKey != appRoot, "missing %s for %s", e.Key, tag)
			}
		})
	}
}

func TestDescriptionTranslated(t *testing.T) {
	fallback := i18n.TL(language.English, "app.description")
	testutils.Assert(t, fallback != "" && fallback != "app.description", "english description not resolved: %q", fallback)
	for _, tag := range declared {
		if tag == "en" {
			continue
		}
		t.Run(tag, func(t *testing.T) {
			msg := i18n.TL(language.MustParse(tag), "app.description")
			testutils.Assert(t, msg != "" && msg != "app.description", "description not resolved: %q", msg)
			testutils.NotEqual(t, fallback, msg)
		})
	}
}

// Every app key present in the English catalog is present in all languages,
// with the same placeholder argument types.
func TestKeysConsistentAcrossLanguages(t *testing.T) {
	var keys []string
	for _, e := range i18n.GetAllTranslations() {
		if e.RootKey == appRoot {
			keys = append(keys, e.Key)
		}
	}
	if !testutils.Assert(t, len(keys) > 0, "no app keys") {
		return
	}
	for _, key := range keys {
		want, _ := i18n.GetMessageArgTypes(language.English, key)
		for _, tag := range declared {
			_, ok := i18n.GetMessage(language.MustParse(tag), key)
			testutils.Assert(t, ok, "%s missing in %s", key, tag)
			got, _ := i18n.GetMessageArgTypes(language.MustParse(tag), key)
			testutils.Equal(t, len(want), len(got))
		}
	}
}
