// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package services_test

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/sdk/services"
	"github.com/happy-sdk/happy/sdk/services/service"
	"github.com/happy-sdk/happy/sdk/session"
)

// A retry with no backoff (the setting is not positive) waits for nothing and starts at once.
func TestContainerRetryWithoutBackoff(t *testing.T) {
	h := newHarness(t)
	var attempts atomic.Int32
	svc := services.New(service.Config{Name: "quick", RetryOnError: true, MaxRetries: 3, RetryBackoff: settings.Duration(-1)}).
		OnStart(func(*session.Context) error {
			if attempts.Add(1) == 1 {
				return errBoom
			}
			return nil
		})
	c := h.container(svc)

	testutils.Assert(t, errors.Is(c.Start(h.sess.Context(), h.sess), errBoom), "first attempt")
	done := make(chan error, 1)
	go func() { done <- c.Start(h.sess.Context(), h.sess) }()
	testutils.NoError(t, waitFor(t, done, "the retry"))
	testutils.Assert(t, c.Info().Running(), "running after the retry")
}
