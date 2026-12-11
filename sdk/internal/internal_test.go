// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package internal

import (
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestRuntimeCallerStr(t *testing.T) {
	s, ok := RuntimeCallerStr(1)
	if !testutils.Assert(t, ok, "expected ok") {
		t.FailNow()
	}
	testutils.Assert(t, strings.Contains(s, "internal_test.go:"), "got %q, want caller file:line", s)
	_, ok = RuntimeCallerStr(1000)
	testutils.Assert(t, !ok, "absurd depth must report !ok")
}

func TestLogLevels(t *testing.T) {
	testutils.Assert(t, LogLevelHappyInit == LogLevelHappy+1, "init level must directly follow happy level")
	testutils.Assert(t, TerminateSessionEvent.Scope() == "session" && TerminateSessionEvent.Key() == "terminate", "unexpected terminate event")
}
