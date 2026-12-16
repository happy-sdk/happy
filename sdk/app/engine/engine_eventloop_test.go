// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package engine_test

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// The session closes the event channel when it terminates. The dispatcher has
// nothing left to read then and ends, instead of spinning on the closed
// channel until the engine is stopped.
func TestEngineEventDispatcherEndsWithTheEventChannel(t *testing.T) {
	h := newHarness(t)
	e := h.newEngine(nil, nil)
	startEngine(h, e)
	close(h.evch)
	h.waitLog("engine event dispatcher stopped")
	testutils.NoError(t, e.Stop(h.sess))
}
