// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package varflag

import (
	"errors"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/i18n"
	"golang.org/x/text/language"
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

// TestInvalidCommandOrArgsCatalogMessage renders the error through the
// initialized i18n catalog (not the Go-format fallback).
func TestInvalidCommandOrArgsCatalogMessage(t *testing.T) {
	i18n.Initialize(language.English)
	err := ErrInvalidCommandOrArgs.WithArgs("name", "happyctl", "arg", "help")
	testutils.ContainsString(t, err.Error(), "happyctl does not accept command or argument help")

	set, serr := NewFlagSet("app", 0)
	if !testutils.NoError(t, serr) {
		return
	}
	perr := set.Parse([]string{"app", "x"})
	if !testutils.Assert(t, perr != nil, "expected parse error") {
		return
	}
	testutils.ContainsString(t, perr.Error(), "app does not accept command or argument x")
}
