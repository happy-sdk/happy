// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package initializer_test

import (
	"bytes"
	"encoding/gob"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/app"
	"github.com/happy-sdk/happy/sdk/session"
)

// rulesSeen is what a booted application's settings held for the rules list.
type rulesSeen struct {
	ids      []string
	versions []string
	saved    []byte
	path     string
	slug     string
}

func bootRules(t *testing.T, home string) (*result, *rulesSeen) {
	t.Helper()
	seen := &rulesSeen{}
	res := runIn(t, home, &happy.Settings{}, nil, func(a *app.Main) {
		a.WithSettings(listSettings{}).
			BeforeAlways(func(sess *session.Context, _ action.Args) error {
				seen.slug = sess.Get("app.slug").String()
				seen.path = filepath.Join(sess.Get("app.fs.path.profile.config").String(), "profile.preferences")
				s := sess.Settings().Get(seen.slug + ".rules")
				for _, it := range s.Items() {
					seen.ids = append(seen.ids, it.ID())
					v, _ := it.Field("version")
					seen.versions = append(seen.versions, v.String())
				}
				var err error
				seen.saved, err = sess.Settings().Preferences().GobEncode()
				return err
			})
	})
	return res, seen
}

func TestPreferencesLoadListWrittenByCurrentVersion(t *testing.T) {
	home := t.TempDir()
	first, seen := bootRules(t, home)
	if !testutils.Assert(t, first.did, "first run must succeed: %s", first.logs) {
		return
	}

	prefs := settings.NewPreferences(version.Version("v1.0.0"))
	err := prefs.SetValue(seen.slug+".rules", []any{
		map[string]any{"name": "acme/x", "version": "2.0"},
		map[string]any{"name": "acme/y"},
	})
	if !testutils.NoError(t, err) {
		return
	}
	data, err := prefs.GobEncode()
	if !testutils.NoError(t, err) ||
		!testutils.NoError(t, os.WriteFile(seen.path, data, 0o600)) {
		return
	}

	res, got := bootRules(t, home)
	if !testutils.Assert(t, res.did, "second run must succeed: %s", res.logs) {
		return
	}
	testutils.Equal(t, strings.Join([]string{"acme/x", "acme/y"}, ","), strings.Join(got.ids, ","))
	testutils.Equal(t, strings.Join([]string{`"2.0"`, `"latest"`}, ","), strings.Join(got.versions, ","))
}

// legacyPreferences writes the key=value gob of the version before typed
// preferences: a []string with a version entry, every value a string, a list
// held as its JSON text.
func legacyPreferences(t *testing.T, entries ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(append([]string{"version=v1.0.0"}, entries...)); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPreferencesLoadLegacyListAndMigrateOnSave(t *testing.T) {
	home := t.TempDir()
	first, seen := bootRules(t, home)
	if !testutils.Assert(t, first.did, "first run must succeed: %s", first.logs) {
		return
	}
	legacy := legacyPreferences(t,
		seen.slug+`.rules=[{"name":"acme/x","version":"2.0"},{"name":"acme/y"}]`)
	if !testutils.NoError(t, os.WriteFile(seen.path, legacy, 0o600)) {
		return
	}

	res, got := bootRules(t, home)
	if !testutils.Assert(t, res.did, "legacy run must succeed: %s", res.logs) {
		return
	}
	testutils.Equal(t, strings.Join([]string{"acme/x", "acme/y"}, ","), strings.Join(got.ids, ","))
	testutils.Equal(t, strings.Join([]string{`"2.0"`, `"latest"`}, ","), strings.Join(got.versions, ","))

	// saving writes the typed format, which loads to the same values
	testutils.Assert(t, bytes.HasPrefix(got.saved, []byte("\x00happy-preferences\n")),
		"saved preferences must be in the typed format")
	if !testutils.NoError(t, os.WriteFile(got.path, got.saved, 0o600)) {
		return
	}
	res, again := bootRules(t, home)
	if !testutils.Assert(t, res.did, "run after migration must succeed: %s", res.logs) {
		return
	}
	testutils.Equal(t, strings.Join(got.ids, ","), strings.Join(again.ids, ","))
	testutils.Equal(t, strings.Join(got.versions, ","), strings.Join(again.versions, ","))
}
