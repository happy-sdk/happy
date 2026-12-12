// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package happy_test

import (
	"testing"

	"github.com/happy-sdk/happy"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/version"
)

func TestLoggingTimestampFormatKey(t *testing.T) {
	for _, key := range []string{
		"app.logging.timestamp_format",
		// saved profiles written before v1.300.0
		"app.logging.timeestamp_format",
	} {
		t.Run(key, func(t *testing.T) {
			b, err := (&happy.Settings{Slug: "test-app"}).Blueprint()
			if !testutils.NoError(t, err) {
				return
			}
			schema, err := b.Schema("test", version.Version("v1.0.0"))
			if !testutils.NoError(t, err) {
				return
			}
			prefs := settings.NewPreferences(version.Version("v1.0.0"))
			prefs.Set(key, "2006-01-02")
			profile, err := schema.Profile("test", prefs)
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, "2006-01-02", profile.Get("app.logging.timestamp_format").Value().String())
		})
	}
}
