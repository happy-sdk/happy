// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package changelog

import (
	"bytes"
	"compress/zlib"
	"io"
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestRenderPDF(t *testing.T) {
	out, err := fixtureDocument().Render(FormatPDF)
	testutils.NoError(t, err)
	testutils.HasPrefix(t, string(out), "%PDF-", "expected a valid PDF header")
	testutils.Assert(t, strings.Contains(string(out), "%%EOF"), "expected a valid PDF trailer")
	testutils.Assert(t, len(out) > 200, "expected a non-trivial PDF byte size, got %d bytes", len(out))
}

func TestRenderPDFEmptyDocument(t *testing.T) {
	out, err := NewDocument("Changelog").Render(FormatPDF)
	testutils.NoError(t, err)
	testutils.HasPrefix(t, string(out), "%PDF-", "expected a valid PDF header even for an empty document")
}

func TestRenderPDFSectionWithNilRelease(t *testing.T) {
	d := &Document{Title: "Changelog", Sections: []Section{{Title: "pkg@v0.1.0", Release: nil}}}
	out, err := d.Render(FormatPDF)
	testutils.NoError(t, err)
	testutils.HasPrefix(t, string(out), "%PDF-", "expected a valid PDF header for a section with a nil release")
}

// pdfContent returns all inflated content streams of a PDF concatenated.
func pdfContent(t *testing.T, out []byte) []byte {
	t.Helper()
	var all []byte
	rest := out
	for {
		i := bytes.Index(rest, []byte("stream\n"))
		if i < 0 {
			break
		}
		rest = rest[i+len("stream\n"):]
		j := bytes.Index(rest, []byte("endstream"))
		if j < 0 {
			break
		}
		if zr, err := zlib.NewReader(bytes.NewReader(rest[:j])); err == nil {
			data, _ := io.ReadAll(zr)
			all = append(all, data...)
		}
		rest = rest[j:]
	}
	return all
}

func TestRenderPDFEncodesLatin1AndReplacesUnsupported(t *testing.T) {
	r := NewRelease()
	r.Add("aaa1111", "aaa1111full", "Jane", "fix café ✓ 日本", EntryType{Typ: "fix", Kind: EntryKindPatch})
	out, err := NewDocument("Changelog").AddSection("pkg@v1", r).Render(FormatPDF)
	testutils.NoError(t, err)
	content := pdfContent(t, out)
	testutils.Assert(t, bytes.Contains(content, []byte("fix caf\xe9 ? ??")), "expected cp1252 é and ? replacements, got %q", content)
	testutils.Assert(t, !bytes.Contains(content, []byte("é")), "UTF-8 bytes must not leak into content stream")
}
