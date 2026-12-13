// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package i18n

import (
	"errors"
	"slices"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"golang.org/x/text/language"
)

func TestRegisterTranslationRejectsInvalid(t *testing.T) {
	restoreState(t)

	tests := []struct {
		name string
		lang language.Tag
		key  string
		want error
	}{
		{"undetermined language", language.Und, "zz.u", ErrLanguageNotSupported},
		{"empty key", language.English, "", ErrInvalidMessage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := slices.Clone(GetLanguages())
			err := RegisterTranslation(tt.lang, tt.key, "x")
			testutils.Assert(t, errors.Is(err, tt.want), "expected %v, got %v", tt.want, err)
			testutils.Assert(t, slices.Equal(before, GetLanguages()), "languages changed: %v -> %v", before, GetLanguages())
			testutils.Assert(t, !SupportsLanguage(language.Und), "und must not be supported")
		})
	}
}
