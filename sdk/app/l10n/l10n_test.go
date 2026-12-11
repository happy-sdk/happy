// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"encoding/json"
	"io/fs"
	"path"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// The package embeds its bundles in init (MustEmbed panics on a broken
// bundle), so importing it successfully is already a check; here we verify
// the embedded files are what the loader expects.
func TestEmbeddedLocales(t *testing.T) {
	entries, err := fs.ReadDir(locales, "locales")
	if !testutils.NoError(t, err) {
		t.FailNow()
	}
	if !testutils.Assert(t, len(entries) != 0, "no embedded locales") {
		t.FailNow()
	}
	var haveEN bool
	for _, e := range entries {
		if e.Name() == "en.json" {
			haveEN = true
		}
		b, err := fs.ReadFile(locales, path.Join("locales", e.Name()))
		if !testutils.NoError(t, err) {
			t.FailNow()
		}
		testutils.Assert(t, json.Valid(b), "%s is not valid JSON", e.Name())
	}
	testutils.Assert(t, haveEN, "en.json missing")
}
