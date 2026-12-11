// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package varflag

import (
	"errors"
	"strings"
	"testing"
)

// TestExtraArgErrorMessage: exceeding argn used to render a malformed message
// ("app does not accept command or argument %!s(MISSING)" / EXTRA) because
// WithArgs was given key/value pairs for positional %s verbs.
func TestExtraArgErrorMessage(t *testing.T) {
	set, err := NewFlagSet("app", 0)
	if err != nil {
		t.Fatal(err)
	}
	err = set.Parse([]string{"app", "x"})
	if !errors.Is(err, ErrInvalidCommandOrArgs) {
		t.Fatalf("expected ErrInvalidCommandOrArgs, got %v", err)
	}
	want := "app does not accept command or argument x"
	if !strings.Contains(err.Error(), want) {
		t.Errorf("message %q does not contain %q", err.Error(), want)
	}
}
