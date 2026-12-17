// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2024 The Happy Authors

package textfmt

import (
	"strings"
	"sync"
)

// Pre-allocated slices pool for reuse
var (
	builderPool = sync.Pool{
		New: func() any {
			return &strings.Builder{}
		},
	}
)

type TableOption func(*Table)

// TableTitle sets the table title. Like cells, the title is single-line: line
// breaks and tabs (\n, \r, \t, \v, \f, U+0085, U+2028, U+2029) are replaced
// with a single space, "\r\n" counting as one. This applies to root and
// appended child tables.
func TableTitle(title string) TableOption {
	return func(t *Table) {
		t.title = cellReplacer.Replace(title)
	}
}

// TableWithHeader sets whether the table has a header row
func TableWithHeader() TableOption {
	return func(t *Table) {
		t.withHeader = true
	}
}

// TableSkipEmptyRows sets whether to skip empty rows
func TableSkipEmptyRows(skip bool) TableOption {
	return func(t *Table) {
		t.skipEmptyRows = skip
	}
}

// Table represents a thread-safe plain text table structure
type Table struct {
	mu            sync.RWMutex
	title         string
	withHeader    bool
	skipEmptyRows bool
	rows          [][]string
	cols          int
	dividers      map[int]struct{}
	children      []*Table
}

// NewTable creates a new Table with proper initialization
func NewTable(opts ...TableOption) *Table {
	t := &Table{
		dividers: make(map[int]struct{}),
	}

	for _, opt := range opts {
		opt(t)
	}

	return t
}

// sanitizeCells returns a copy of cells in which every line break and tab is
// replaced by a single space, so each cell occupies exactly one line and
// its display width matches what is written.
func sanitizeCells(cells []string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = cellReplacer.Replace(c)
	}
	return out
}

var cellReplacer = strings.NewReplacer(
	"\r\n", " ", "\n", " ", "\r", " ", "\t", " ",
	"\v", " ", "\f", " ", "\u0085", " ", "\u2028", " ", "\u2029", " ",
)

// AddRow adds a row to the table. Cells are single-line: line breaks and tabs
// (\n, \r, \t, \v, \f, U+0085, U+2028, U+2029) are each replaced with a
// single space; "\r\n" counts as one line break.
func (t *Table) AddRow(cols ...string) {
	if len(cols) == 0 {
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.skipEmptyRows {
			return
		}
		t.rows = append(t.rows, []string{})
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	// Pre-allocate if we know the exact size
	row := sanitizeCells(cols)

	t.rows = append(t.rows, row)
	if len(cols) > t.cols {
		t.cols = len(cols)
	}
}

// AddRows adds multiple rows efficiently
func (t *Table) AddRows(rows [][]string) {
	if len(rows) == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.addRows(rows)
}

func (t *Table) addRows(rows [][]string) {
	if len(rows) == 0 {
		return
	}
	// Pre-allocate capacity
	newSize := len(t.rows) + len(rows)
	if cap(t.rows) < newSize {
		newRows := make([][]string, len(t.rows), newSize)
		copy(newRows, t.rows)
		t.rows = newRows
	}

	for _, row := range rows {
		if len(row) == 0 {
			if !t.skipEmptyRows {
				t.rows = append(t.rows, []string{})
			}
			continue
		}

		// Copy to avoid sharing slices
		newRow := sanitizeCells(row)
		t.rows = append(t.rows, newRow)

		if len(row) > t.cols {
			t.cols = len(row)
		}
	}
}

// AddDivider adds a divider at the current row position. A divider added
// after the last row is ignored, as the bottom border already closes the
// table. A divider before the first row is rendered directly under the
// top border.
func (t *Table) AddDivider() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.dividers[len(t.rows)] = struct{}{}
}

// Append adds a child table, rendered below the rows of t inside the same
// frame. A nil child and t itself are ignored.
//
// Append does not detect longer cycles (a appended to b and b appended to a):
// rendering such tables recurses without end or deadlocks, so a child must
// never contain its parent. The child is held by reference, later changes to
// it show up in t.
func (t *Table) Append(child *Table) {
	if child == nil || child == t {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.children = append(t.children, child)
}

// String returns the string representation of the table
func (t *Table) String() string {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if !t.hasContent() {
		return ""
	}

	globalWidth := t.calculateGlobalWidth()

	b := builderPool.Get().(*strings.Builder)
	defer func() {
		b.Reset()
		builderPool.Put(b)
	}()

	lastCw, bottomBorder := t.writeContent(b, globalWidth, false, "")
	if lastCw == nil {
		return b.String()
	}

	b.WriteString(bottomBorder)
	b.WriteRune('\n')
	return b.String()
}

// hasContent checks if table has content
func (t *Table) hasContent() bool {
	if len(t.rows) > 0 && (!t.withHeader || len(t.rows) != 1) {
		return true
	}
	for _, c := range t.children {
		c.mu.RLock()
		ok := c.hasContent()
		c.mu.RUnlock()
		if ok {
			return true
		}
	}
	return false
}

// calculateGlobalWidth calculates the global width. It is not cached: a child
// can change through its own methods at any time, and the parent cannot know.
// The caller holds t.mu; descendants are locked as they are visited.
func (t *Table) calculateGlobalWidth() int {
	maxW := 0
	if t.title != "" {
		maxW = displayWidth(t.title) + 4
	}

	cw := t.calculateLocalColumnWidths()
	contentW := 0
	if t.cols > 0 {
		contentW = t.cols + 1
		for _, w := range cw {
			contentW += w
		}
	}
	if contentW > maxW {
		maxW = contentW
	}

	for _, c := range t.children {
		c.mu.RLock()
		childW := c.calculateGlobalWidth()
		c.mu.RUnlock()
		if childW > maxW {
			maxW = childW
		}
	}

	return maxW
}

// calculateLocalColumnWidths calculates column widths
func (t *Table) calculateLocalColumnWidths() []int {
	if t.cols == 0 {
		return nil
	}

	// Callers keep and use the returned slice well past this function's
	// return, so it can't be drawn from a sync.Pool without copying it
	// before returning -- which previously happened unconditionally here,
	// making the pool pure overhead with no benefit. Allocate directly.
	cw := make([]int, t.cols)

	for _, row := range t.rows {
		for i, col := range row {
			if i >= len(cw) {
				break
			}
			colLen := displayWidth(col) + 2
			if colLen > cw[i] {
				cw[i] = colLen
			}
		}
	}

	// Apply minimum width
	for i := range cw {
		if cw[i] < 3 {
			cw[i] = 3
		}
	}

	return cw
}

// adjustColumnWidths adjusts column widths to match global width
func (t *Table) adjustColumnWidths(localCw []int, globalWidth int) []int {
	if len(localCw) == 0 {
		return nil
	}

	adjusted := make([]int, len(localCw))
	copy(adjusted, localCw)

	contentW := len(adjusted) + 1
	for _, w := range adjusted {
		contentW += w
	}

	deficit := globalWidth - contentW
	if deficit > 0 {
		adjusted[len(adjusted)-1] += deficit
	}

	return adjusted
}

// writeContent writes table content to buffer
func (t *Table) writeContent(b *strings.Builder, globalWidth int, isSub bool, parentBottomBorder string) ([]int, string) {
	localCw := t.calculateLocalColumnWidths()
	adjustedCw := t.adjustColumnWidths(localCw, globalWidth)
	lastCw := adjustedCw

	if isSub {
		var topBorder string
		if t.title != "" {

			if parentBottomBorder != "" {
				topBorder = strings.ReplaceAll(parentBottomBorder, "└", "├")
				topBorder = strings.ReplaceAll(topBorder, "┘", "┤")
			}
			b.WriteString(topBorder)
			suffixlen := globalWidth - displayWidth(t.title) - 4
			if suffixlen >= 0 {
				b.WriteString("│ ")
				b.WriteString(t.title)
				b.WriteString(strings.Repeat(" ", suffixlen))
				b.WriteString(" │\n")
			}
		}

		if len(t.rows) > 0 {
			childTopBorder := t.buildBorder('├', '┬', '┤', adjustedCw)
			cborder := []rune(childTopBorder)
			pborder := []rune(parentBottomBorder)
			lastcharix := len(cborder) - 1

			hasTitle := t.title != ""
			if len(cborder) == len(pborder) {
				for i, crune := range cborder {
					if i >= len(pborder) {
						break
					}
					prune := pborder[i]
					if prune == crune || i == 0 || i == lastcharix {
						continue
					}
					if crune == '─' && !hasTitle {
						cborder[i] = prune
					}

				}
				b.WriteString(string(cborder))
			} else {
				// NOTE: Potential issue with border length mismatch
				b.WriteString(childTopBorder)
			}
		}
	} else {
		if t.title != "" {
			b.WriteString(t.buildBorder('┌', '─', '┐', []int{globalWidth - 2}))
			suffixlen := globalWidth - displayWidth(t.title) - 4
			if suffixlen >= 0 {
				b.WriteString("│ ")
				b.WriteString(t.title)
				b.WriteString(strings.Repeat(" ", suffixlen))
				b.WriteString(" │\n")
			}
			if len(t.rows) > 0 {
				b.WriteString(t.buildBorder('├', '┬', '┤', adjustedCw))
			}
		} else if len(t.rows) > 0 {
			b.WriteString(t.buildBorder('┌', '┬', '┐', adjustedCw))
		}
	}

	// afterDivider is set when the last thing written was a divider, so
	// that dividers at the same position render once.
	afterDivider := false
	for i, row := range t.rows {
		if t.skipEmptyRows && len(row) == 0 {
			continue
		}
		if _, ok := t.dividers[i]; ok && !afterDivider {
			b.WriteString(t.buildBorder('├', '┼', '┤', adjustedCw))
		}
		b.WriteString(t.formatRow(row, adjustedCw))
		afterDivider = false
		// A child that writes its own top border already closes a
		// header-only table, so a divider here would double it.
		if i == 0 && t.withHeader && !(len(t.rows) == 1 && t.childWritesTopBorder()) {
			b.WriteString(t.buildBorder('├', '┼', '┤', adjustedCw))
			afterDivider = true
		}
	}

	var childLastCw []int
	// Use full width border if no columns, otherwise use adjusted column widths
	if len(adjustedCw) == 0 {
		parentBottomBorder = t.buildBorder('└', '─', '┘', []int{globalWidth - 2})
	} else {
		parentBottomBorder = t.buildBorder('└', '┴', '┘', adjustedCw)
	}
	for _, child := range t.children {
		child.mu.RLock()
		childLastCw, parentBottomBorder = child.writeContent(b, globalWidth, true, parentBottomBorder)
		child.mu.RUnlock()
		if childLastCw != nil {
			lastCw = childLastCw
		}
	}

	return lastCw, t.buildBorder('└', '┴', '┘', lastCw)
}

// childWritesTopBorder reports whether the first child that renders anything
// starts with a top border (it has a title or rows).
func (t *Table) childWritesTopBorder() bool {
	for _, c := range t.children {
		c.mu.RLock()
		ok := c.title != "" || len(c.rows) > 0
		c.mu.RUnlock()
		if ok {
			return true
		}
	}
	return false
}

// buildBorder builds a border string with given characters
func (t *Table) buildBorder(left, middle, right rune, clens []int) string {
	if len(clens) == 0 {
		return string([]rune{left, right, '\n'})
	}

	// Pre-calculate capacity to avoid reallocations
	capacity := 3 // left + right + newline
	for _, l := range clens {
		capacity += l
	}
	capacity += len(clens) - 1 // middle characters

	b := builderPool.Get().(*strings.Builder)
	defer func() {
		b.Reset()
		builderPool.Put(b)
	}()

	b.Grow(capacity)
	b.WriteRune(left)

	for i, l := range clens {
		b.WriteString(strings.Repeat("─", l))
		if i < len(clens)-1 {
			b.WriteRune(middle)
		}
	}

	b.WriteRune(right)
	b.WriteRune('\n')
	return b.String()
}

// formatRow formats a single row
func (t *Table) formatRow(row []string, colWidths []int) string {
	if len(colWidths) == 0 {
		return "│\n"
	}

	// Pre-calculate capacity
	capacity := 2 // start and end │
	for _, w := range colWidths {
		capacity += w + 1 // width + │
	}

	b := builderPool.Get().(*strings.Builder)
	defer func() {
		b.Reset()
		builderPool.Put(b)
	}()

	b.Grow(capacity)
	b.WriteRune('│')

	if len(row) == 0 {
		sumCw := 0
		for _, w := range colWidths {
			sumCw += w
		}
		b.WriteString(strings.Repeat(" ", sumCw+len(colWidths)-1))
	} else {
		// lastIdx is the row index handled by the "last column" block below;
		// it must be excluded from this loop's range, or a short row (fewer
		// columns than the table has slots for) gets its final value
		// rendered twice -- once here, once again as the "last column".
		lastIdx := min(len(row)-1, len(colWidths)-1)

		for i := 0; i < lastIdx; i++ {
			col := row[i]
			colDisplayWidth := displayWidth(col)
			padding := colWidths[i] - colDisplayWidth - 1

			b.WriteString(" ")
			b.WriteString(col)
			if padding > 0 {
				b.WriteString(strings.Repeat(" ", padding))
			}
			b.WriteRune('│')
		}

		// Handle last column
		if len(row) > 0 {
			col := row[lastIdx]
			colDisplayWidth := displayWidth(col)

			lastWidth := 0
			for j := lastIdx; j < len(colWidths); j++ {
				lastWidth += colWidths[j]
			}
			lastWidth += (len(colWidths) - lastIdx - 1)

			padding := lastWidth - colDisplayWidth - 1
			b.WriteString(" ")
			b.WriteString(col)
			if padding > 0 {
				b.WriteString(strings.Repeat(" ", padding))
			}
		}
	}

	b.WriteRune('│')
	b.WriteRune('\n')
	return b.String()
}

// TableBatchOp Batch operations when adding rows to table for better performance
type TableBatchOp struct {
	rows     [][]string
	dividers []int
}

// NewTableBatchOp creates a new table batch operation
func NewTableBatchOp() *TableBatchOp {
	return &TableBatchOp{
		rows:     make([][]string, 0),
		dividers: make([]int, 0),
	}
}

// AddRow adds a row to the table batch op
func (bo *TableBatchOp) AddRow(cols ...string) {
	row := make([]string, len(cols))
	copy(row, cols)
	bo.rows = append(bo.rows, row)
}

// AddDivider adds a divider at the current position
func (bo *TableBatchOp) AddDivider() {
	bo.dividers = append(bo.dividers, len(bo.rows))
}

// Batch executes the batch operation on the table
func (t *Table) Batch(batch *TableBatchOp) {
	t.mu.Lock()
	defer t.mu.Unlock()

	startRow := len(t.rows)

	// Add rows
	t.addRows(batch.rows)

	// Add dividers
	// Divider positions count batch rows as added; rows dropped by
	// skipEmptyRows are not stored, so they must not shift the divider.
	for _, divPos := range batch.dividers {
		stored := divPos
		if t.skipEmptyRows {
			stored = 0
			for _, row := range batch.rows[:divPos] {
				if len(row) > 0 {
					stored++
				}
			}
		}
		t.dividers[startRow+stored] = struct{}{}
	}

}
