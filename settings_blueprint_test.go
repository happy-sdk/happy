// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package happy_test

import (
	"strings"
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
)

var testVersion = version.Version("v1.0.0")

// profileOf compiles s and loads it with prefs set from kv pairs.
func profileOf(t *testing.T, s *happy.Settings, kv ...string) (*settings.Profile, error) {
	t.Helper()
	b, err := s.Blueprint()
	if err != nil {
		return nil, err
	}
	schema, err := b.Schema("test", testVersion)
	if err != nil {
		return nil, err
	}
	prefs := settings.NewPreferences(testVersion)
	for i := 0; i+1 < len(kv); i += 2 {
		prefs.Set(kv[i], kv[i+1])
	}
	return schema.Profile("test", prefs)
}

func TestSettingsSlugValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		slug    string
		wantErr string
	}{
		"valid":    {slug: "my-app"},
		"empty":    {slug: "", wantErr: "empty application slug"},
		"too long": {slug: strings.Repeat("a", 129), wantErr: "too long"},
		"invalid":  {slug: "Not A Slug!", wantErr: "invalid application slug"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := profileOf(t, &happy.Settings{Slug: settings.String(tc.slug)})
			if tc.wantErr == "" {
				testutils.NoError(t, err)
				return
			}
			if testutils.Error(t, err) {
				testutils.Assert(t, strings.Contains(err.Error(), tc.wantErr), "error %q lacks %q", err, tc.wantErr)
			}
		})
	}
}

func TestSettingsDefaults(t *testing.T) {
	p, err := profileOf(t, &happy.Settings{Slug: "my-app"})
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "Happy Prototype", p.Get("app.name").String())
	testutils.Equal(t, "en", p.Get("app.i18n.language").String())
	testutils.Equal(t, "info", p.Get("app.logging.level").String())
	testutils.Equal(t, "30s", p.Get("app.services.loader_timeout").Value().Duration().String())
	testutils.Equal(t, "1s", p.Get("app.engine.throttle_ticks").Value().Duration().String())
	testutils.Equal(t, uint64(0), p.Get("app.instance.max").Value().Uint64())
}

func TestSettingsMigrate(t *testing.T) {
	s := (&happy.Settings{Slug: "my-app"}).Migrate("app.logging.old_level", "app.logging.level")
	p, err := profileOf(t, s, "app.logging.old_level", "debug")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "debug", p.Get("app.logging.level").String())
}

func TestSettingsMigrateDuplicateSource(t *testing.T) {
	s := (&happy.Settings{Slug: "my-app"}).
		Migrate("app.old_name", "app.logging.level").
		Migrate("app.old_name", "app.description")
	_, err := s.Blueprint()
	if testutils.Error(t, err) {
		testutils.ErrorIs(t, err, settings.ErrSetting)
		testutils.Assert(t, strings.Contains(err.Error(), "already exists"), "unexpected error %q", err)
	}
}

func TestSettingsMigrateUnknownTarget(t *testing.T) {
	s := (&happy.Settings{Slug: "my-app"}).Migrate("app.old_name", "app.does_not_exist")
	_, err := profileOf(t, s, "app.old_name", "x")
	testutils.Error(t, err)
}

func TestSettingsLegacyTimestampKeyOverridden(t *testing.T) {
	// An explicit migration of the legacy key replaces the built-in one.
	s := (&happy.Settings{Slug: "my-app"}).Migrate("app.logging.timeestamp_format", "app.logging.level")
	p, err := profileOf(t, s, "app.logging.timeestamp_format", "debug")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "debug", p.Get("app.logging.level").String())
	testutils.Equal(t, "15:04:05.000", p.Get("app.logging.timestamp_format").String())
}

func TestSettingsGetFallbackLanguage(t *testing.T) {
	testutils.Equal(t, "", (&happy.Settings{}).GetFallbackLanguage())
	testutils.Equal(t, "fi", (&happy.Settings{I18n: happy.I18nSettings{Language: "fi"}}).GetFallbackLanguage())
}

func TestI18nLanguageValidator(t *testing.T) {
	_, err := profileOf(t, &happy.Settings{Slug: "my-app"}, "app.i18n.language", "not a language!")
	testutils.Error(t, err)

	// well-formed but not a registered language
	_, err = profileOf(t, &happy.Settings{Slug: "my-app"}, "app.i18n.language", "zu")
	testutils.Error(t, err)

	p, err := profileOf(t, &happy.Settings{Slug: "my-app"}, "app.i18n.language", "en")
	if testutils.NoError(t, err) {
		testutils.Equal(t, "en", p.Get("app.i18n.language").String())
	}
}

func TestBlueprintOfSettingsGroups(t *testing.T) {
	for name, s := range map[string]settings.Settings{
		"logging":  happy.LoggingSettings{},
		"profiles": happy.ProfileSettings{},
		"i18n":     happy.I18nSettings{},
		"cli":      happy.CliSettings{},
		"engine":   &happy.EngineSettings{},
		"datetime": happy.DateTimeSettings{},
		"instance": happy.InstanceSettings{},
		"services": happy.ServicesSettings{},
		"stats":    happy.StatsSettings{},
		"devel":    happy.DevelSettings{},
	} {
		t.Run(name, func(t *testing.T) {
			b, err := s.Blueprint()
			if !testutils.NoError(t, err) {
				return
			}
			_, err = b.Schema("test", testVersion)
			testutils.NoError(t, err)
		})
	}
}
