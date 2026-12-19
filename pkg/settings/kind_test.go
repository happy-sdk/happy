// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package settings

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestKind_String(t *testing.T) {
	tests := []struct {
		name string
		kind Kind
		want string
	}{
		{"Custom", KindCustom, "custom"},
		{"Settings", KindSettings, "settings"},
		{"Bool", KindBool, "bool"},
		{"Int", KindInt, "int"},
		{"Uint", KindUint, "uint"},
		{"String", KindString, "string"},
		{"Duration", KindDuration, "duration"},
		{"StringSlice", KindStringSlice, "slice"},
		{"Invalid", KindInvalid, "invalid"},
		{"List", KindList, "list"},
		{"Object", KindObject, "object"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.kind.String()
			testutils.Equal(t, tt.want, got)
		})
	}
}


type emptyIntSettings struct{ N Int }

func (s *emptyIntSettings) Blueprint() (*Blueprint, error) { return New(s) }

type emptyDurSettings struct{ T Duration }

func (s *emptyDurSettings) Blueprint() (*Blueprint, error) { return New(s) }

func TestEmptyDataIsNoValue(t *testing.T) {
	_, err := New(&emptyIntSettings{})
	testutils.NoError(t, err)
	_, err = New(&emptyDurSettings{})
	testutils.NoError(t, err)

	var ss StringSlice
	if !testutils.NoError(t, ss.UnmarshalSetting(nil)) {
		return
	}
	testutils.Equal(t, 0, len(ss))
	var i Int = 5
	testutils.NoError(t, i.UnmarshalSetting(nil))
	testutils.Equal(t, Int(0), i)
	var d Duration = 5
	testutils.NoError(t, d.UnmarshalSetting(nil))
	testutils.Equal(t, Duration(0), d)
}
