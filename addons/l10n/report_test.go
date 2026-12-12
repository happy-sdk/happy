// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/i18n"
	"golang.org/x/text/language"
)

func TestBelowThreshold(t *testing.T) {
	tests := []struct {
		name      string
		report    i18n.TranslationReport
		threshold float64
		want      bool
	}{
		{"below", i18n.TranslationReport{Total: 4, Percentage: 50}, 95, true},
		{"at threshold", i18n.TranslationReport{Total: 4, Percentage: 95}, 95, false},
		{"above", i18n.TranslationReport{Total: 4, Percentage: 100}, 95, false},
		{"zero keys pass", i18n.TranslationReport{Total: 0, Percentage: 0}, 100, false},
		{"gate disabled", i18n.TranslationReport{Total: 4, Percentage: 0}, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutils.Equal(t, tt.want, belowThreshold(tt.report, tt.threshold))
		})
	}
}

func TestThresholdError(t *testing.T) {
	testutils.NoError(t, thresholdError(95, nil))
	err := thresholdError(95, []string{"et (50.0%)", "de (90.0%)"})
	if !testutils.Error(t, err) {
		return
	}
	for _, want := range []string{"95.0%", "et (50.0%)", "de (90.0%)"} {
		testutils.ContainsString(t, err.Error(), want)
	}
}

// The keys other tests leave in the process-global i18n registry make exact
// percentages unstable here; these assert only what holds regardless.
func TestReportThresholdCommand(t *testing.T) {
	run := func(t *testing.T, lang, threshold string) error {
		t.Helper()
		ensureI18nInitialized(t)
		module := "keys.test/" + strings.ReplaceAll(strings.ToLower(t.Name()), "/", "-")
		sess, cleanup := newTestSessionInModule(t, module, "github.com/happy-sdk/happy v1.0.0")
		t.Cleanup(cleanup)
		prefix, err := getAppModulePrefix(sess)
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		// Two keys; Estonian translates only one of them.
		for k, v := range map[string]string{".a": "A", ".b": "B"} {
			if !testutils.NoError(t, i18n.RegisterTranslation(language.English, prefix+k, v)) {
				t.FailNow()
			}
		}
		if !testutils.NoError(t, i18n.RegisterTranslation(language.Estonian, prefix+".a", "A")) {
			t.FailNow()
		}
		var rerr error
		captureStdout(t, func() {
			rerr = execL10n(t, sess, "report", "--lang", lang, "-t", threshold)
		})
		return rerr
	}

	t.Run("below threshold errors naming the language", func(t *testing.T) {
		err := run(t, "et", "100")
		if !testutils.Error(t, err) {
			return
		}
		testutils.ContainsString(t, err.Error(), "et (")
	})
	t.Run("fallback language at 100 passes a 100 threshold", func(t *testing.T) {
		testutils.NoError(t, run(t, "en", "100"))
	})
	t.Run("no threshold never fails", func(t *testing.T) {
		testutils.NoError(t, run(t, "et", "0"))
	})
}

// An app with no keys of its own has nothing untranslated: the filtered
// report is 0 keys at 0.0%, and it must still pass any threshold.
func TestReportThresholdZeroOwnKeys(t *testing.T) {
	ensureI18nInitialized(t)
	sess, cleanup := newTestSessionInModule(t, "zero.test/app")
	t.Cleanup(cleanup)
	// The registry is process-global; treat every registered key as a
	// dependency's so the app owns none, whatever other tests registered.
	deps := map[string]bool{}
	for _, e := range i18n.GetAllTranslations() {
		deps[e.Key] = true
	}
	r := filterReportByDependencies(sess, i18n.GetTranslationReport(language.Estonian), deps, false)
	testutils.Equal(t, 0, r.Total, "own keys")
	testutils.Equal(t, 0.0, r.Percentage, "percentage")
	testutils.Assert(t, !belowThreshold(r, 100), "zero-key report must pass a 100%% threshold")
}
