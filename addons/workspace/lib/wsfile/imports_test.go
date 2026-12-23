// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package wsfile

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

// TestImports keeps the library usable without the SDK and the addon: no file
// of the package may import the root package, sdk/... or addons/....
func TestImports(t *testing.T) {
	const base = "github.com/happy-sdk/happy"
	files, err := filepath.Glob("*.go")
	if !testutils.NoError(t, err) {
		return
	}
	if !testutils.Assert(t, len(files) > 0, "no files found") {
		return
	}
	fset := token.NewFileSet()
	for _, name := range files {
		src, err := os.ReadFile(name)
		if !testutils.NoError(t, err) {
			return
		}
		f, err := parser.ParseFile(fset, name, src, parser.ImportsOnly)
		if !testutils.NoError(t, err) {
			return
		}
		for _, spec := range f.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if !testutils.NoError(t, err) {
				return
			}
			forbidden := path == base ||
				strings.HasPrefix(path, base+"/sdk/") ||
				strings.HasPrefix(path, base+"/addons/")
			testutils.Assert(t, !forbidden, "%s imports %s", name, path)
		}
	}
}
