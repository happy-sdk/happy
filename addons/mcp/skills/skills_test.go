// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package skills

import (
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestAllHasGetOrientedWithParseableFrontmatter(t *testing.T) {
	all, err := All()
	if !testutils.NoError(t, err) {
		return
	}
	var found *Skill
	for i := range all {
		if all[i].Name == "get-oriented" {
			found = &all[i]
		}
	}
	if !testutils.NotNil(t, found, "get-oriented missing from %v", all) {
		return
	}
	rest, ok := strings.CutPrefix(found.Body, "---\n")
	if !testutils.Assert(t, ok, "no frontmatter") {
		return
	}
	fm, _, ok := strings.Cut(rest, "\n---\n")
	if !testutils.Assert(t, ok, "frontmatter not terminated") {
		return
	}
	var meta struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if !testutils.NoError(t, yaml.Unmarshal([]byte(fm), &meta), "frontmatter") {
		return
	}
	testutils.Equal(t, "get-oriented", meta.Name, "unexpected meta %+v", meta)
	testutils.NotEqual(t, "", strings.TrimSpace(meta.Description), "unexpected meta %+v", meta)
}
