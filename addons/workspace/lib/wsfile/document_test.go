// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package wsfile

import (
	"os"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
	"go.yaml.in/yaml/v4"
)

const commentedMarker = `# acme workspace
layout:
  # scratch is mine
  scratch: notes # keep
  repos: src
agents:
  entrypoints: []
version: "1"
`

func TestSaveKeepsCommentsAndOrder(t *testing.T) {
	root := marked(t, commentedMarker)
	ws, err := Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.NoError(t, ws.Save())
	data, err := os.ReadFile(ws.MarkerPath())
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, commentedMarker, string(data))

	ws.Config.Layout.Scratch = "scratch"
	if !testutils.NoError(t, ws.Save()) {
		return
	}
	data, err = os.ReadFile(ws.MarkerPath())
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, strings.Replace(commentedMarker, "scratch: notes", "scratch: scratch", 1), string(data))

	again, err := Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, again.Config.Agents.Entrypoints != nil && len(again.Config.Agents.Entrypoints) == 0, "empty entrypoints lost")
}

func TestSaveRemovesAndAddsCoreKeys(t *testing.T) {
	root := marked(t, "# top\nversion: \"1\"\norg:\n  name: acme\n")
	ws, err := Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	ws.Config.Org = Org{}
	ws.Config.Layout.Scratch = "w"
	testutils.NoError(t, ws.Save())
	data, _ := os.ReadFile(ws.MarkerPath())
	testutils.Equal(t, "# top\nversion: \"1\"\nlayout:\n  repos: src\n  scratch: w\n", string(data))
}

func TestLoadNamesUnknownKeyAtDepth(t *testing.T) {
	_, err := Load(marked(t, "version: \"1\"\nhq:\n  limits:\n    weeklyy: 1\n"))
	if testutils.Error(t, err) {
		testutils.Assert(t, strings.Contains(err.Error(), `"hq.limits.weeklyy"`), "got %v", err)
	}
}

const projectShaped = `# project file
version: "1"
ignore:
  - vendor # not ours
git:
  remote: origin
# a section nobody registered
releaser:
  tag: v1
  notes:
    - a
    - b
`

func TestDocumentRoundTripsProjectFile(t *testing.T) {
	doc, err := ParseDocument([]byte(projectShaped))
	if !testutils.NoError(t, err) {
		return
	}
	out, err := doc.Encode()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, projectShaped, string(out))

	testutils.Equal(t, "version,ignore,git,releaser", strings.Join(doc.Keys(), ","))
	n := doc.Node("git")
	if !testutils.NotNil(t, n) {
		return
	}
	doc.Set("git", &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "remote"},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "upstream"},
	}})
	out, err = doc.Encode()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, strings.Replace(projectShaped, "origin", "upstream", 1), string(out))

	testutils.Assert(t, doc.Remove("ignore"), "first Remove reports the key was present")
	testutils.Assert(t, !doc.Remove("ignore"), "second Remove reports the key was absent")
	testutils.Nil(t, doc.Node("ignore"))
}

func TestDocumentMergeKeepsForeignKeys(t *testing.T) {
	doc, err := ParseDocument([]byte(projectShaped))
	if !testutils.NoError(t, err) {
		return
	}
	type core struct {
		Version string   `yaml:"version"`
		Ignore  []string `yaml:"ignore,omitempty"`
	}
	testutils.NoError(t, doc.Merge(core{Version: "1", Ignore: []string{"vendor", "dist"}}, []string{"version", "ignore", "git"}))
	out, err := doc.Encode()
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.Contains(string(out), "releaser:\n  tag: v1"), "foreign section lost:\n%s", out)
	testutils.Assert(t, strings.Contains(string(out), "# a section nobody registered"), "comment lost:\n%s", out)
	testutils.Assert(t, !strings.Contains(string(out), "git:"), "owned key not removed:\n%s", out)
	testutils.Assert(t, strings.Contains(string(out), "dist"), "change lost:\n%s", out)
}
