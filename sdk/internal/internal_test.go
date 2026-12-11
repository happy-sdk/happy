// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package internal

import (
	"strings"
	"testing"
)

func TestRuntimeCallerStr(t *testing.T) {
	s, ok := RuntimeCallerStr(1)
	if !ok {
		t.Fatal("expected ok")
	}
	if !strings.Contains(s, "internal_test.go:") {
		t.Errorf("got %q, want caller file:line", s)
	}
	if _, ok := RuntimeCallerStr(1000); ok {
		t.Error("absurd depth must report !ok")
	}
}

func TestLogLevels(t *testing.T) {
	if LogLevelHappyInit != LogLevelHappy+1 {
		t.Error("init level must directly follow happy level")
	}
	if TerminateSessionEvent.Scope() != "session" || TerminateSessionEvent.Key() != "terminate" {
		t.Error("unexpected terminate event")
	}
}
