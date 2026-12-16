// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/addons/devel/project"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestPrintProjectsEmpty(t *testing.T) {
	var buf bytes.Buffer
	if !testutils.NoError(t, printProjects(&buf, slices.Values([]project.DirInfo(nil)))) {
		return
	}
	testutils.ContainsString(t, buf.String(), "no projects found")
	testutils.Assert(t, !strings.Contains(buf.String(), "Path"), "empty table rendered: %q", buf.String())
}

func TestPrintProjectsRows(t *testing.T) {
	var buf bytes.Buffer
	prjs := slices.Values([]project.DirInfo{{Path: "/some/project"}})
	if !testutils.NoError(t, printProjects(&buf, prjs)) {
		return
	}
	testutils.ContainsString(t, buf.String(), "/some/project")
	testutils.ContainsString(t, buf.String(), "Path")
}
