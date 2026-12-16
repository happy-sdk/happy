// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package happyvet_test

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"github.com/happy-sdk/happy/tools/happyvet"
	"github.com/happy-sdk/happy/tools/happyvet/passes/logging"
)

func TestNew(t *testing.T) {
	analyzers, err := happyvet.New(nil)
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.Len(t, analyzers, 1) {
		return
	}
	testutils.Equal(t, "happy_logging", analyzers[0].Name)
	testutils.Assert(t, analyzers[0] == logging.Analyzer, "want logging.Analyzer")
}
