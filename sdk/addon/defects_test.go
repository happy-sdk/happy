// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package addon

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestManagerAddDuplicateMessage(t *testing.T) {
	m := NewManager()
	a1 := helloAddon("Dup").WithConfig(Config{Slug: "dup"})
	a2 := helloAddon("Dup").WithConfig(Config{Slug: "dup"})
	if !testutils.NoError(t, m.Add(a1)) {
		return
	}
	err := m.Add(a2)
	if !testutils.ErrorIs(t, err, Error) {
		return
	}
	testutils.Equal(t, `addon: "dup" addon already attached`, err.Error())
}

func TestProvideAfterAttachedIsRejected(t *testing.T) {
	m := NewManager()
	a := helloAddon("Late")
	if !testutils.NoError(t, m.Add(a)) {
		return
	}
	before := len(a.errs)

	a.ProvideCommands(newTestCommand(t, "late"))
	a.ProvideServices(newTestService("late"))

	testutils.Equal(t, 0, len(m.Commands()), "command added after attach")
	testutils.Equal(t, 0, len(m.Services()), "service added after attach")
	testutils.Equal(t, before+2, len(a.errs), "each rejected call records an error")
}

func TestAddRecordsNoErrorForValidAddon(t *testing.T) {
	m := NewManager()
	a := helloAddon("Fine")
	if !testutils.NoError(t, m.Add(a)) {
		return
	}
	testutils.Equal(t, 0, len(a.errs), "a valid addon has no pending errors")
}
