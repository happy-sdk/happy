// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package services_test

import (
	"errors"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/services"
)

func TestLoaderErrBeforeLoadFinished(t *testing.T) {
	h := newHarness(t)
	c := h.container(newService("db"))
	l := services.NewLoader(h.sess, "db")
	done := l.Load()

	err := l.Err()
	testutils.Error(t, err)
	testutils.Assert(t, errors.Is(err, services.Error), "wraps services.Error")
	// Load while loading hands out the same channel
	testutils.Assert(t, l.Load() == done, "the same channel")

	testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
	waitFor(t, done, "the loader")
	testutils.NoError(t, l.Err())
}

// Load is idempotent also once the loader failed: it hands out the channel
// which is closed already instead of closing it again.
func TestLoaderLoadAfterFailure(t *testing.T) {
	h := newHarness(t)
	l := services.NewLoader(h.sess, "missing")
	first := l.Load()
	waitFor(t, first, "the loader")
	testutils.Error(t, l.Err())
	noPanic(t, func() {
		testutils.Assert(t, l.Load() == first, "the same channel")
	})
}

// Load again after it succeeded: not an error, nor does it ask for anything.
func TestLoaderLoadAfterSuccess(t *testing.T) {
	h := newHarness(t)
	c := h.container(newService("db"))
	l := services.NewLoader(h.sess, "db")
	first := l.Load()
	testutils.NoError(t, c.Start(h.sess.Context(), h.sess))
	waitFor(t, first, "the loader")
	h.drain()
	noPanic(t, func() {
		testutils.Assert(t, l.Load() == first, "the same channel")
	})
	testutils.NoError(t, l.Err())
	testutils.Equal(t, 0, len(h.drain()))
}
