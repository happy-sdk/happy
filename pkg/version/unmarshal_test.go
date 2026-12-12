// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package version

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestVersionUnmarshalJSON(t *testing.T) {
	tests := []struct {
		in      string
		want    Version
		wantErr bool
	}{
		{`"1"`, "v1.0.0", false},
		{`"1.2"`, "v1.2.0", false},
		{`"1.2.3"`, "v1.2.3", false},
		{`"1.0-beta"`, "v1.0.0-beta", false},
		{`"1-beta"`, "v1.0.0-beta", false},
		{`"1.2-rc.1"`, "v1.2.0-rc.1", false},
		{`"v1.2.3+b.1"`, "v1.2.3+b.1", false},
		{`"1.2+b.1"`, "v1.2.0+b.1", false},
		{`""`, "", true},
		{`null`, "", true},
		{`"abc"`, "", true},
		{`"1.2.3.4"`, "", true},
		{`"1.0-"`, "", true},
		{`12`, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			var v Version
			err := v.UnmarshalJSON([]byte(tt.in))
			if tt.wantErr {
				testutils.Error(t, err)
				testutils.Equal(t, Version(""), v)
				return
			}
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Equal(t, tt.want, v)
		})
	}
}

func TestParseDoesNotCanonicalise(t *testing.T) {
	v, err := Parse("1.2")
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, Version("v1.2"), v)
}
