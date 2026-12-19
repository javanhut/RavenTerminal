package grid

import (
	"strings"
	"testing"
)

func TestPrintAboveInputKeepsLineAndCursor(t *testing.T) {
	red := IndexedColor(1)
	for _, startRow := range []int{1, 5} { // room below, and scrolling
		g := NewGrid(12, 5)
		g.SetCursorPos(1, startRow)
		g.WriteRunes([]rune("$ "), red, DefaultBg(), FlagBold, 0, 0, Color{})
		g.WriteRunes([]rune("fonts"), DefaultFg(), DefaultBg(), 0, 0, 0, Color{})
		g.SetEraseBackground(red)
		g.PrintAboveInput("a\nb\n")
		col, row := g.GetCursor()
		if col != 7 || g.GetCell(0, row).Char != '$' || g.GetCell(0, row).Fg != red || g.GetCell(6, row).Char != 's' {
			t.Fatalf("start %d: cursor %d,%d\n%s", startRow, col, row, g.VisibleText())
		}
		if g.GetCell(0, row-1).Char != 'b' || g.GetCell(0, row-2).Char != 'a' || g.GetCell(5, row-1).Bg != DefaultBg() {
			t.Fatalf("start %d: notice misplaced\n%s", startRow, g.VisibleText())
		}
		if g.GetEraseBackground() != red || g.lastChar != 's' {
			t.Fatal("program state changed")
		}
		// What a shell does for Ctrl+U: step back over its text and erase.
		for range 5 {
			g.Backspace()
		}
		g.ClearLineToEndWithBg(DefaultBg())
		if got := g.GetCell(2, row).Char; got != ' ' || g.GetCell(0, row).Char != '$' {
			t.Fatalf("prompt not editable: %q", got)
		}
	}
}

func TestPrintAboveInputRepeatsWrappedLine(t *testing.T) {
	g := NewGrid(6, 6)
	g.WriteRunes([]rune("$ list-fonts"), IndexedColor(2), DefaultBg(), 0, 0, 0, Color{})
	if !g.wrapPending {
		t.Fatal("setup: want a pending wrap")
	}
	g.PrintAboveInput("x")
	text := strings.ReplaceAll(g.VisibleText(), " ", "")
	if strings.Count(text, "$list") != 2 || !strings.Contains(text, "\nx\n") || !g.wrapPending || g.CursorCol != 5 || g.GetCell(5, g.CursorRow).Char != 's' {
		t.Fatalf("cursor %d,%d\n%s", g.CursorCol, g.CursorRow, g.VisibleText())
	}
	g.ClearAll()
	g.ClearScrollback()
	if n := g.styles.liveCount(); n != 0 {
		t.Fatalf("leaked %d styles", n)
	}
}
