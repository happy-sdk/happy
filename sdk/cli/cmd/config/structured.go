// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2026 The Happy Authors

package config

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/happy-sdk/happy/pkg/i18n"
	"github.com/happy-sdk/happy/pkg/settings"
	"github.com/happy-sdk/happy/pkg/strings/textfmt"
)

// renderer prints structured setting values. Secret values are replaced with
// mask unless reveal is set; touched reports that one was replaced.
type renderer struct {
	mask    string
	reveal  bool
	touched bool
}

func newRenderer(reveal bool) *renderer {
	return &renderer{mask: i18n.T(i18np + ".get.redacted"), reveal: reveal}
}

// scalarText is the text of a scalar value tree.
func scalarText(t settings.Tree) string {
	if s, ok := t.StringValue(); ok {
		return s
	}
	return t.String()
}

// summary is the one-line form of a value that does not fit a table cell.
func summary(t settings.Tree) string {
	switch t.Kind() {
	case settings.KindList:
		return "[" + strconv.Itoa(t.Len()) + "]"
	case settings.KindObject:
		return "{" + strconv.Itoa(t.Len()) + "}"
	}
	return scalarText(t)
}

// listSummary is the value shown for a list setting in ls: the number of items
// and, for up to three items, their ids.
func listSummary(s settings.Setting) string {
	items := s.Items()
	out := "[" + strconv.Itoa(len(items)) + "]"
	if len(items) == 0 {
		return out
	}
	var ids []string
	for i, it := range items {
		if i == 3 {
			ids = append(ids, "…")
			break
		}
		ids = append(ids, it.ID())
	}
	return out + " " + strings.Join(ids, ", ")
}

func findField(fields []settings.ItemField, key string) (settings.ItemField, bool) {
	for _, f := range fields {
		if f.Key == key {
			return f, true
		}
	}
	return settings.ItemField{}, false
}

func fieldKeys(fields []settings.ItemField) string {
	keys := make([]string, 0, len(fields))
	for _, f := range fields {
		keys = append(keys, f.Key)
	}
	return strings.Join(keys, ", ")
}

// cell is the table cell of one field value.
func (r *renderer) cell(f settings.ItemField, t settings.Tree) string {
	if r.masked(f.Secret) {
		return r.mask
	}
	return summary(t)
}

// masked reports whether a value must be replaced with the mask, and records
// that a secret was met.
func (r *renderer) masked(secret bool) bool {
	if !secret {
		return false
	}
	if r.reveal {
		return false
	}
	r.touched = true
	return true
}

// scalar is the text of a scalar that may be secret.
func (r *renderer) scalar(secret bool, t settings.Tree) string {
	if r.masked(secret) {
		return r.mask
	}
	return scalarText(t)
}

// sourcesOf returns the distinct sources of the items of a list; fields left
// at their default do not count.
func sourcesOf(is *settings.ItemSchema, items []settings.Item) []string {
	var out []string
	add := func(s string) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for _, it := range items {
		add(it.Source())
		if is != nil && !is.IsScalar() {
			for _, f := range is.Fields() {
				if src := it.FieldSource(f.Key); src != settings.SourceDefault {
					add(src)
				}
			}
		}
	}
	return out
}

// sourceCell is the source of an item, followed by the fields that come from
// another source: "base (version: project)".
func sourceCell(is *settings.ItemSchema, it settings.Item) string {
	var other []string
	for _, f := range is.Fields() {
		if src := it.FieldSource(f.Key); src != it.Source() && src != settings.SourceDefault {
			other = append(other, f.Key+": "+src)
		}
	}
	if len(other) == 0 {
		return it.Source()
	}
	return it.Source() + " (" + strings.Join(other, ", ") + ")"
}

// table renders a list as a table of items and fields. A source column is
// added when the items come from more than one source.
func (r *renderer) table(s settings.Setting) string {
	is := s.ItemSchema()
	items := s.Items()
	if is == nil || len(items) == 0 {
		return "[0]"
	}
	withSource := len(sourcesOf(is, items)) > 1

	table := textfmt.NewTable(textfmt.TableTitle(s.Key()), textfmt.TableWithHeader())
	var header []string
	var cols []settings.ItemField
	if is.IsScalar() {
		header = []string{i18n.T(i18np + ".ls.header_value")}
	} else {
		if id, ok := is.IDField(); ok {
			cols = append(cols, id)
		}
		for _, f := range is.Fields() {
			if !f.ID {
				cols = append(cols, f)
			}
		}
		for _, f := range cols {
			header = append(header, f.Key)
		}
	}
	if withSource {
		header = append(header, i18n.T(i18np+".ls.header_source"))
	}
	table.AddRow(header...)

	batch := textfmt.NewTableBatchOp()
	for _, it := range items {
		var row []string
		if is.IsScalar() {
			row = append(row, r.scalar(s.IsSecret(), it.Tree()))
		} else {
			for _, f := range cols {
				v, ok := it.Field(f.Key)
				if !ok {
					row = append(row, "")
					continue
				}
				row = append(row, r.cell(f, v))
			}
		}
		if withSource {
			row = append(row, sourceCell(is, it))
		}
		batch.AddRow(row...)
	}
	table.Batch(batch)
	return strings.TrimRight(table.String(), "\n")
}

// object renders the fields of an object tree as indented lines. src gives
// the source of a top-level field and is nil when sources are not shown.
func (r *renderer) object(fields []settings.ItemField, t settings.Tree, indent string, src func(string) string) []string {
	var out []string
	for _, f := range t.Fields() {
		sf, _ := findField(fields, f.Key)
		tag := ""
		if src != nil {
			tag = "  [" + src(f.Key) + "]"
		}
		switch {
		case r.masked(sf.Secret):
			out = append(out, indent+f.Key+": "+r.mask+tag)
		case f.Value.Kind() == settings.KindObject:
			out = append(out, indent+f.Key+":"+tag)
			var sub []settings.ItemField
			if sf.Item != nil {
				sub = sf.Item.Fields()
			}
			out = append(out, r.object(sub, f.Value, indent+"  ", nil)...)
		case f.Value.Kind() == settings.KindList:
			out = append(out, indent+f.Key+":"+tag)
			out = append(out, r.list(sf.Item, f.Value, indent+"  ")...)
		default:
			out = append(out, indent+f.Key+": "+scalarText(f.Value)+tag)
		}
	}
	return out
}

// list renders the items of a nested list as "- value" lines.
func (r *renderer) list(is *settings.ItemSchema, t settings.Tree, indent string) []string {
	var out []string
	for _, it := range t.Items() {
		if it.Kind() != settings.KindObject {
			out = append(out, indent+"- "+scalarText(it))
			continue
		}
		var sub []settings.ItemField
		if is != nil {
			sub = is.Fields()
		}
		lines := r.object(sub, it, indent+"  ", nil)
		if len(lines) == 0 {
			out = append(out, indent+"- {}")
			continue
		}
		lines[0] = indent + "- " + strings.TrimPrefix(lines[0], indent+"  ")
		out = append(out, lines...)
	}
	return out
}

// selected renders what the selector addresses within the list setting s.
func (r *renderer) selected(s settings.Setting, sel selector) (string, error) {
	is := s.ItemSchema()
	if !sel.HasID {
		return r.table(s), nil
	}
	it, ok := s.Item(sel.ID)
	if !ok {
		var ids []string
		for _, i := range s.Items() {
			ids = append(ids, i.ID())
		}
		return "", fmt.Errorf("unknown selector %q: list %q has no item %q (items: %s)", sel, sel.Key, sel.ID, strings.Join(ids, ", "))
	}
	if is == nil || is.IsScalar() {
		if sel.Field != "" {
			return "", fmt.Errorf("unknown selector %q: items of list %q are plain values and have no fields", sel, sel.Key)
		}
		return r.scalar(s.IsSecret(), it.Tree()), nil
	}
	withSource := len(sourcesOf(is, []settings.Item{it})) > 1
	src := func(key string) string { return it.FieldSource(key) }
	if !withSource {
		src = nil
	}
	if sel.Field == "" {
		return strings.Join(r.object(is.Fields(), it.Tree(), "", src), "\n"), nil
	}

	// walk the field path
	fields := is.Fields()
	var field settings.ItemField
	val := it.Tree()
	parts := strings.Split(sel.Field, ".")
	for n, part := range parts {
		f, ok := findField(fields, part)
		v, has := val.Get(part)
		if !ok || (!has && f.Kind != settings.KindObject) {
			return "", fmt.Errorf("unknown selector %q: item %q of list %q has no field %q (fields: %s)", sel, sel.ID, sel.Key, strings.Join(parts[:n+1], "."), fieldKeys(fields))
		}
		field, val = f, v
		if n < len(parts)-1 {
			if f.Item == nil || f.Kind != settings.KindObject {
				return "", fmt.Errorf("unknown selector %q: field %q of item %q of list %q is not an object", sel, strings.Join(parts[:n+1], "."), sel.ID, sel.Key)
			}
			fields = f.Item.Fields()
		}
	}
	tag := ""
	if src != nil {
		tag = "  [" + src(parts[0]) + "]"
	}
	if r.masked(field.Secret) {
		return r.mask + tag, nil
	}
	switch val.Kind() {
	case settings.KindObject:
		var sub []settings.ItemField
		if field.Item != nil {
			sub = field.Item.Fields()
		}
		return strings.Join(r.object(sub, val, "", nil), "\n"), nil
	case settings.KindList:
		return strings.Join(r.list(field.Item, val, ""), "\n"), nil
	}
	return scalarText(val) + tag, nil
}

// describeRows returns the description rows of the item fields of a list:
// prefix+field, with nested fields as prefix+field.sub; prefix is key[]. at the
// top.
func describeRows(prefix string, is *settings.ItemSchema) [][2]string {
	if is == nil || is.IsScalar() {
		return nil
	}
	var rows [][2]string
	for _, f := range is.Fields() {
		path := prefix + f.Key
		if f.Item != nil && f.Kind == settings.KindObject {
			rows = append(rows, describeRows(path+".", f.Item)...)
			continue
		}
		rows = append(rows, [2]string{path, f.Desc})
	}
	return rows
}
