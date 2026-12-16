// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package services_test

import (
	"testing"
)

func TestContainerCancelBeforeStart(t *testing.T) {
	h := newHarness(t)
	c := h.container(newService("a"))
	noPanic(t, func() { c.Cancel(errBoom) })
}
