// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package service_test

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/services/service"
)

func TestConfigBlueprintSlugFromName(t *testing.T) {
	cfg := service.Config{Name: settings.String("My Service")}
	bp, err := cfg.Blueprint()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NotNil(t, bp)
	testutils.Equal(t, "my-service", cfg.Slug.String())
}

func TestConfigBlueprintKeepsGivenSlug(t *testing.T) {
	cfg := service.Config{Name: settings.String("My Service"), Slug: settings.String("custom")}
	_, err := cfg.Blueprint()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, "custom", cfg.Slug.String())
}
