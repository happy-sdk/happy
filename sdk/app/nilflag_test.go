// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package app_test

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/sdk/action"
	"github.com/happy-sdk/happy/sdk/session"
)

// A nil flag constructor is a configuration error, not a crash.
func TestRunNilFlagConstructor(t *testing.T) {
	m, tr := newApp(t, nil)
	m.Do(func(*session.Context, action.Args) error { tr.add("do"); return nil })
	m.WithFlags(nil)
	m.Run()
	testutils.Equal(t, "", tr.joined())
}
