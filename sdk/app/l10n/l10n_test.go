// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package l10n

import (
	"encoding/json"
	"io/fs"
	"path"
	"testing"
)

// The package embeds its bundles in init (MustEmbed panics on a broken
// bundle), so importing it successfully is already a check; here we verify
// the embedded files are what the loader expects.
func TestEmbeddedLocales(t *testing.T) {
	entries, err := fs.ReadDir(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("no embedded locales")
	}
	var haveEN bool
	for _, e := range entries {
		if e.Name() == "en.json" {
			haveEN = true
		}
		b, err := fs.ReadFile(locales, path.Join("locales", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if !json.Valid(b) {
			t.Errorf("%s is not valid JSON", e.Name())
		}
	}
	if !haveEN {
		t.Error("en.json missing")
	}
}
