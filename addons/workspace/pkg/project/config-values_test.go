// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package project

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

var updateValues = flag.Bool("update-values", false, "rewrite testdata/config-values.golden")

// configFixtures are the project files whose loaded values are pinned: every
// configuration shape the tests of this package write, plus one file with the
// nested groups and lists the repository uses.
var configFixtures = map[string]string{
	"minimal":       "version: \"1\"\n",
	"tests-enabled": "version: \"1\"\ntests:\n  enabled: true\n",
	"linter":        "version: \"1\"\nignore:\n  - skipme\n  - other\nlinter:\n  enabled: true\n  golangci-lint:\n    enabled: true\n    path: /bin/lint\n",
	"agent":         "version: \"1\"\nagent:\n  enabled: true\n",
	"l10n":          "version: \"1\"\nl10n:\n  layout: flat\n  filename: messages\n",
	"dotted":        "version: \"1\"\nreleaser.dist: out\ntests.enabled: false\n",
}

func TestConfigFilesLoadToRecordedValues(t *testing.T) {
	files := map[string]string{}
	for name, content := range configFixtures {
		files[name] = content
	}
	repoFile, err := os.ReadFile(filepath.Join("..", "..", "..", "..", DefaultFileName))
	if !testutils.NoError(t, err) {
		return
	}
	files["repository"] = string(repoFile)

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sortStrings(names)

	// golangci-lint is found on PATH, or under the CI workspace: neither may decide what is recorded
	// (the rest of PATH stays: whether go is found decides tests.enabled)
	path := os.Getenv("PATH")
	bin := fakeGolangCILint(t)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+path)
	_ = os.Unsetenv("GITHUB_WORKSPACE")
	t.Setenv("GITHUB_WORKSPACE", "")
	_ = os.Unsetenv("GITHUB_WORKSPACE")

	sess := testSession(t)
	var out strings.Builder
	for _, name := range names {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, DefaultFileName), files[name])
		prj, err := Open(sess, dir)
		if !testutils.NoError(t, err, name) {
			return
		}
		fmt.Fprintf(&out, "== %s\n", name)
		for s := range prj.Config().All() {
			fmt.Fprintf(&out, "%s=%q\n", s.Key(), strings.TrimSuffix(strings.ReplaceAll(strings.ReplaceAll(s.String(), bin, "<bin>"), `\`, "/"), ".exe"))
		}
	}

	golden := filepath.Join("testdata", "config-values.golden")
	if *updateValues {
		writeFile(t, golden, out.String())
	}
	want, err := os.ReadFile(golden)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, string(want), out.String())
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
