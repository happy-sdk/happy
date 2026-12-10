// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package skills

import (
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

func TestAllHasGetOrientedWithParseableFrontmatter(t *testing.T) {
	all, err := All()
	if err != nil {
		t.Fatal(err)
	}
	var found *Skill
	for i := range all {
		if all[i].Name == "get-oriented" {
			found = &all[i]
		}
	}
	if found == nil {
		t.Fatalf("get-oriented missing from %v", all)
	}
	rest, ok := strings.CutPrefix(found.Body, "---\n")
	if !ok {
		t.Fatal("no frontmatter")
	}
	fm, _, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		t.Fatal("frontmatter not terminated")
	}
	var meta struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(fm), &meta); err != nil {
		t.Fatalf("frontmatter: %v", err)
	}
	if meta.Name != "get-oriented" || strings.TrimSpace(meta.Description) == "" {
		t.Errorf("unexpected meta %+v", meta)
	}
}
