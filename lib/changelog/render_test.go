// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package changelog

import (
	"strings"
	"testing"

	"github.com/happy-sdk/happy/pkg/devel/testutils"
)

func TestRenderUnsupportedFormat(t *testing.T) {
	_, err := fixtureDocument().Render(Format("yaml"))
	testutils.Error(t, err, "expected an error for an unsupported format")
}

func TestDefaultRenderersShowScope(t *testing.T) {
	r := NewRelease()
	r.Add("abc1234", "abc1234ffff", "a", "add x", EntryType{Typ: "feat", Scope: "api", Kind: EntryKindMinor})
	r.Add("def5678", "def5678ffff", "a", "no scope here", EntryType{Typ: "fix", Kind: EntryKindPatch})
	d := NewDocument("Changelog").AddSection("pkg@v0.1.0", r)

	md, err := d.Render(FormatMarkdown)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.Contains(string(md), "* abc1234 **api:** add x\n"), "markdown: %s", md)
	testutils.Assert(t, strings.Contains(string(md), "* def5678 no scope here\n"), "markdown: %s", md)

	h, err := d.Render(FormatHTML)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.Contains(string(h), "<code>abc1234</code> <strong>api:</strong> add x</li>"), "html: %s", h)
	testutils.Assert(t, strings.Contains(string(h), "<code>def5678</code> no scope here</li>"), "html: %s", h)

	p, err := d.Render(FormatPDF)
	if !testutils.NoError(t, err) {
		return
	}
	testutils.Assert(t, strings.Contains(string(pdfContent(t, p)), "abc1234 api: add x"), "pdf missing scope")
}

func TestRenderNilDocument(t *testing.T) {
	var d *Document
	for _, f := range []Format{FormatMarkdown, FormatHTML, FormatJSON, FormatPDF} {
		t.Run(string(f), func(t *testing.T) {
			var out []byte
			var err error
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("Render panicked on a nil document: %v", r)
					}
				}()
				out, err = d.Render(f)
			}()
			if !testutils.Error(t, err) {
				return
			}
			testutils.Assert(t, strings.Contains(err.Error(), "nil document"), "error %q should name the nil document", err)
			testutils.Assert(t, out == nil, "expected no output for a nil document")
		})
	}
}
