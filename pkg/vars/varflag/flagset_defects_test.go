// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package varflag

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/pkg/vars"
)

func TestNewFlagSetAsInvalidName(t *testing.T) {
	type set interface {
		FlagsIface[set, Flag, vars.Variable, vars.Value]
	}
	defer func() {
		testutils.Assert(t, recover() == nil, "an invalid name must be reported as an error, not a panic")
	}()
	_, err := NewFlagSetAs[set, set, Flag, vars.Variable, vars.Value]("", 0)
	testutils.Error(t, err)
}

func TestFlagSetParseTwice(t *testing.T) {
	set, err := NewFlagSet("cmd", -1)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, set.Parse([]string{"cmd", "a"}))
	testutils.ErrorIs(t, set.Parse([]string{"cmd", "b"}), ErrFlagAlreadyParsed)
	testutils.Equal(t, 1, len(set.Args()))
	testutils.ErrorIs(t, SetArgcMax(set, 1), ErrFlagAlreadyParsed)
	testutils.Equal(t, "a", set.Args()[0].String())
}
