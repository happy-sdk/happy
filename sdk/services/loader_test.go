// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package services

import (
	"testing"
	"time"

	"github.com/happy-sdk/happy/sdk/services/service"
)

func TestLoadTimeCountsDependenciesOnce(t *testing.T) {
	sl := &ServiceLoader{}
	api := service.NewInfo("api", "api", nil, 5*time.Second)
	counted := make(map[*service.Info]bool)
	if got := sl.loadTime(api, time.Minute, counted); got != 5*time.Second {
		t.Fatalf("its own timeout: %s", got)
	}
	if got := sl.loadTime(api, time.Minute, counted); got != 0 {
		t.Fatalf("counted twice: %s", got)
	}
	if got := sl.loadTime(service.NewInfo("db", "db", nil, 0), time.Minute, counted); got != time.Minute {
		t.Fatalf("the default: %s", got)
	}
}
