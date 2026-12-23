// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package wsfile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

const customMarker = ".acme-workspace.yaml"

func TestFormatCustomRoundTrip(t *testing.T) {
	root := t.TempDir()
	f := Format{Marker: customMarker}

	ws, err := f.Create(root, Default())
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, filepath.Join(root, customMarker), ws.MarkerPath())
	_, err = os.Stat(filepath.Join(root, DefaultMarker))
	testutils.Assert(t, errors.Is(err, os.ErrNotExist), "default marker must not be written")

	got, err := f.Load(root)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, customMarker, got.MarkerPath()[len(root)+1:])
	testutils.NoError(t, got.Save())

	sub := filepath.Join(root, "src", "x")
	testutils.NoError(t, os.MkdirAll(sub, 0o755))
	found, err := f.Find(sub)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, got.Root, found.Root)

	_, err = f.Create(root, Default())
	testutils.Assert(t, errors.Is(err, ErrExists), "second create must fail with ErrExists")
}

func TestFormatDefaultUnchanged(t *testing.T) {
	root := t.TempDir()
	for _, f := range []Format{{}, {Marker: DefaultMarker}} {
		dir := filepath.Join(root, f.Marker+"d")
		ws, err := f.Create(dir, Default())
		if !testutils.NoError(t, err) {
			return
		}
		testutils.Equal(t, filepath.Join(ws.Root, DefaultMarker), ws.MarkerPath())
		_, err = Load(dir)
		testutils.NoError(t, err)
	}
}

func TestFormatOtherNameOnlyIsNotFound(t *testing.T) {
	root := marked(t, "version: \"1\"\n") // default marker only
	f := Format{Marker: customMarker}

	_, err := f.Load(root)
	testutils.Assert(t, errors.Is(err, ErrNotFound), "Load must not see another name")
	_, err = f.Find(filepath.Join(root, "src"))
	testutils.Assert(t, errors.Is(err, ErrNotFound), "Find must not see another name")

	// and the other way round
	other := t.TempDir()
	write(t, filepath.Join(other, customMarker), "version: \"1\"\n")
	_, err = Load(other)
	testutils.Assert(t, errors.Is(err, ErrNotFound), "default must not see the custom name")
}

func TestFormatFindSkipsDirectoryNamedLikeMarker(t *testing.T) {
	root := t.TempDir()
	f := Format{Marker: customMarker}
	write(t, filepath.Join(root, customMarker), "version: \"1\"\n")
	inner := filepath.Join(root, "inner")
	testutils.NoError(t, os.MkdirAll(filepath.Join(inner, customMarker), 0o755))

	ws, err := f.Find(inner)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Equal(t, root, ws.Root)
}

func TestFormatRejectsBadMarker(t *testing.T) {
	root := t.TempDir()
	for _, m := range []string{" ", ".", "..", "a/b", `a\b`, "/abs", "../x"} {
		f := Format{Marker: m}
		_, err := f.Load(root)
		testutils.Assert(t, errors.Is(err, ErrConfig), "Load %q", m)
		_, err = f.Create(root, Default())
		testutils.Assert(t, errors.Is(err, ErrConfig), "Create %q", m)
		_, err = f.Find(root)
		testutils.Assert(t, errors.Is(err, ErrConfig), "Find %q", m)
	}
	entries, _ := os.ReadDir(root)
	testutils.Equal(t, 0, len(entries))
}

func TestFormatEntrypointMentionsMarker(t *testing.T) {
	ws := &Workspace{Root: t.TempDir(), Config: Default(), Marker: customMarker}
	testutils.Assert(t, strings.Contains(ws.EntrypointContent(), customMarker), "entrypoint names the marker")
}
