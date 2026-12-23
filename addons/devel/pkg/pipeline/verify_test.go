// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package pipeline

import (
	"testing"

	"github.com/happy-sdk/happy/addons/devel/pkg/gomodule"
	tr "github.com/happy-sdk/happy/lib/taskrunner"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// A module with nothing to verify must not be a skip: the verify tasks are chained and a skip fails the ones after it.
func TestNothingToVerifyDoesNotSkip(t *testing.T) {
	for reason, pkg := range map[string]*gomodule.Package{
		"not released this run": {Import: "example.com/unchanged"},
		"internal package":      {Import: "example.com/internal", IsInternal: true, NeedsRelease: true},
	} {
		res, nothing := nothingToVerify(pkg)
		testutils.Assert(t, nothing, reason)
		testutils.EqualAny(t, tr.Info(reason).WithDesc(pkg.Import), res, reason)
		testutils.Assert(t, res != tr.Skip(reason).WithDesc(pkg.Import), "must not be a skip")
	}
	_, nothing := nothingToVerify(&gomodule.Package{Import: "example.com/released", NeedsRelease: true})
	testutils.Assert(t, !nothing, "a released module is verified")
}
