package grid

import "strings"

// PrintAboveInput prints plain text under the line holding the cursor, then
// repeats that line below it with the cursor in the same place. A shell redraws
// its prompt relative to the cursor, so it carries on editing the repeated line
// without being told that anything was printed.
func (g *Grid) PrintAboveInput(text string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	first, last := g.CursorRow, g.CursorRow
	for first > 0 && g.rows[first-1].flags&RowSoftWrapped != 0 {
		first--
	}
	for last < g.Rows-1 && g.rows[last].flags&RowSoftWrapped != 0 {
		last++
	}
	input := make([]*Row, 0, last-first+1)
	for _, r := range g.rows[first : last+1] {
		input = append(input, g.cloneRow(r))
	}

	// The running program's cursor, modes and REP state are not ours to change.
	col, below, pending := g.CursorCol, last-g.CursorRow, g.wrapPending
	eraseBg, autoWrap := g.eraseBg, g.autoWrap
	lastChar, lastStyle, lastLink := g.lastChar, g.lastStyle, g.lastLink
	g.eraseBg, g.autoWrap = DefaultBg(), true

	g.CursorRow = last
	for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		g.cursorNewline()
		g.fillSpan(g.CursorRow, 0, g.Cols, DefaultBg())
		g.WriteRunesLocked([]rune(line), DefaultFg(), DefaultBg(), 0, 0, 0, Color{})
	}
	for _, r := range input {
		g.cursorNewline()
		g.recycleRow(g.rows[g.CursorRow])
		g.rows[g.CursorRow] = r
	}

	g.CursorRow, g.CursorCol, g.wrapPending = max(g.CursorRow-below, 0), col, pending
	g.eraseBg, g.autoWrap = eraseBg, autoWrap
	g.lastChar, g.lastStyle, g.lastLink = lastChar, lastStyle, lastLink
	g.scrollOffset = 0
	g.snapInvalid = true
}

// cloneRow copies a row, taking its own style references.
func (g *Grid) cloneRow(r *Row) *Row {
	c := &Row{cells: append([]storedCell(nil), r.cells...), flags: r.flags | RowDirty, used: r.used}
	for _, cell := range c.cells[:c.used] {
		g.styles.retain(cell.Style)
	}
	return c
}
