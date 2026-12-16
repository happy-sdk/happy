// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package assets_test

import (
	"bytes"
	"encoding/xml"
	"image/png"
	"io/fs"
	"testing"

	"github.com/happy-sdk/happy/assets"
	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestEmbeddedImagesPresent(t *testing.T) {
	for _, name := range []string{
		"images/happy-icon.png",
		"images/happy.png",
		"images/happy.svg",
	} {
		t.Run(name, func(t *testing.T) {
			data, err := assets.FS.ReadFile(name)
			if !testutils.NoError(t, err) {
				return
			}
			testutils.Assert(t, len(data) > 0, "%s is empty", name)
		})
	}
}

func TestEmbeddedMissingFile(t *testing.T) {
	_, err := assets.FS.ReadFile("images/nope.png")
	testutils.ErrorIs(t, err, fs.ErrNotExist)
}

func TestPNGsDecode(t *testing.T) {
	for _, name := range []string{"images/happy-icon.png", "images/happy.png"} {
		t.Run(name, func(t *testing.T) {
			data, err := assets.FS.ReadFile(name)
			if !testutils.NoError(t, err) {
				return
			}
			img, err := png.Decode(bytes.NewReader(data))
			if !testutils.NoError(t, err) {
				return
			}
			b := img.Bounds()
			testutils.Assert(t, b.Dx() > 0 && b.Dy() > 0, "empty image %v", b)
		})
	}
}

func TestSVGIsWellFormed(t *testing.T) {
	data, err := assets.FS.ReadFile("images/happy.svg")
	if !testutils.NoError(t, err) {
		return
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	root := ""
	for {
		tok, err := dec.Token()
		if err != nil {
			testutils.Equal(t, "EOF", err.Error())
			break
		}
		if se, ok := tok.(xml.StartElement); ok && root == "" {
			root = se.Name.Local
		}
	}
	testutils.Equal(t, "svg", root)
}

func TestEveryEmbeddedFileReadable(t *testing.T) {
	n := 0
	err := fs.WalkDir(assets.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		n++
		data, err := assets.FS.ReadFile(p)
		if err != nil {
			return err
		}
		testutils.Assert(t, len(data) > 0, "%s is empty", p)
		return nil
	})
	testutils.NoError(t, err)
	testutils.Assert(t, n >= 3, "expected the image files, found %d", n)
}
