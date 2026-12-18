// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

package changelog

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"codeberg.org/go-pdf/fpdf"
)

// pdfTextTranslator returns a function converting UTF-8 text into the cp1252
// encoding used by fpdf's core fonts. Runes that cp1252 cannot represent
// (e.g. CJK, Cyrillic, most symbols) are replaced with "?" instead of being
// emitted as garbled bytes.
func pdfTextTranslator(pdf *fpdf.Fpdf) func(string) string {
	conv := pdf.UnicodeTranslatorFromDescriptor("")
	return func(s string) string {
		var b strings.Builder
		for _, r := range s {
			if r < utf8.RuneSelf {
				b.WriteRune(r)
				continue
			}
			if out := conv(string(r)); len(out) == 1 && out != "." { // fpdf maps unknown runes to "."
				b.WriteString(out)
			} else {
				b.WriteByte('?')
			}
		}
		return b.String()
	}
}

// pdfEntryLine formats an entry as "- <hash> [<scope>: ]<subject>".
func pdfEntryLine(e Entry) string {
	if e.Typ.Scope == "" {
		return fmt.Sprintf("- %s %s", e.ShortHash, e.Subject)
	}
	return fmt.Sprintf("- %s %s: %s", e.ShortHash, e.Typ.Scope, e.Subject)
}

func (d *Document) renderPDF() ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetTitle(d.Title, true)
	tr := pdfTextTranslator(pdf)
	pdf.SetMargins(20, 20, 20)
	pdf.AddPage()

	pdf.SetFont("Helvetica", "B", 18)
	pdf.CellFormat(0, 10, tr(d.Title), "", 1, "L", false, 0, "")
	pdf.Ln(4)

	for _, s := range d.Sections {
		pdf.SetFont("Helvetica", "B", 13)
		pdf.CellFormat(0, 8, tr(s.Title), "", 1, "L", false, 0, "")

		if s.Release == nil {
			pdf.Ln(4)
			continue
		}

		if breaking := s.Release.Breaking(); len(breaking) > 0 {
			pdf.SetFont("Helvetica", "B", 11)
			pdf.CellFormat(0, 6, "Breaking Changes", "", 1, "L", false, 0, "")
			pdf.SetFont("Helvetica", "", 10)
			for _, e := range breaking {
				pdf.MultiCell(0, 5, tr(pdfEntryLine(e)), "", "L", false)
			}
			pdf.Ln(2)
		}

		if changes := s.Release.Entries(); len(changes) > 0 {
			pdf.SetFont("Helvetica", "B", 11)
			pdf.CellFormat(0, 6, "Changes", "", 1, "L", false, 0, "")
			pdf.SetFont("Helvetica", "", 10)
			for _, e := range changes {
				pdf.MultiCell(0, 5, tr(pdfEntryLine(e)), "", "L", false)
			}
		}

		pdf.Ln(4)
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("changelog: rendering pdf: %w", err)
	}
	return buf.Bytes(), nil
}
