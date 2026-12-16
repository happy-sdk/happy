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
