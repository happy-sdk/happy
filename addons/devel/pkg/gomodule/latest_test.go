// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2025 The Happy Authors

package gomodule

import (
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestGetLatestVersionUnknownModule(t *testing.T) {
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "-mod=mod")
	ver, err := GetLatestVersion("example.invalid/nonexistent/mod", t.TempDir())
	testutils.Error(t, err, "unknown module must fail")
	testutils.Equal(t, "", ver, "no version on failure")
}
