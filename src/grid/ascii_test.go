package grid

import (
	"reflect"
	"strings"
	"testing"
)

// Compare the optimized path with the rune writer, including hidden state that
// subsequently affects REP, reflow, snapshot invalidation and style recycling.
func TestASCIIWritesMatchRunes(t *testing.T) {
	for _, width := range []int{1, 7, 300} {
		for _, wrap := range []bool{true, false} {
			fast, slow := newGrid(width, 3, 4), newGrid(width, 3, 4)
			for _, g := range []*Grid{fast, slow} {
				g.SetAutoWrap(wrap)
				g.WriteRunes([]rune("e\u0301界"), IndexedColor(5), DefaultBg(), 0, 0, 0, Color{})
			}
			for i, text := range []string{"", "test", strings.Repeat("X", width*9), "abc", "xyz", strings.Repeat("a", width*12+1)} {
				fg := IndexedColor(uint8(i))
				if i%2 == 1 {
					fg = DefaultFg()
				}
				fast.LockBatch()
				fast.WriteBytesLocked([]byte(text), fg, DefaultBg(), FlagBold, 7, 1, IndexedColor(2))
				fast.UnlockBatch()
				if text != "" {
					slow.WriteRunes([]rune(text), fg, DefaultBg(), FlagBold, 7, 1, IndexedColor(2))
				}
				fast.RepeatChar(1)
				slow.RepeatChar(1)
				if fast.CursorRow != slow.CursorRow || fast.CursorCol != slow.CursorCol || fast.wrapPending != slow.wrapPending || fast.lastChar != slow.lastChar || !reflect.DeepEqual(fast.rows, slow.rows) || !reflect.DeepEqual(fast.history, slow.history) || !reflect.DeepEqual(fast.styles, slow.styles) {
					t.Fatalf("width %d wrap %v step %d differs from rune writer", width, wrap, i)
				}
			}
		}
	}
}

func TestBlankTailAndStyleReuse(t *testing.T) {
	g := NewAltGrid(300, 2)
	g.SetCursorPos(298, 1)
	g.WriteRunes([]rune("hi"), IndexedColor(1), DefaultBg(), 0, 0, 0, Color{})
	g.SetCursorPos(2, 1)
	g.InsertChars(1)
	g.SetCursorPos(1, 1)
	g.ClearLineToEndWithBg(DefaultBg())
	if g.styles.liveCount() != 0 {
		t.Fatal("erase leaked a moved style")
	}
	g.WriteRunes([]rune("a"), IndexedColor(2), DefaultBg(), 0, 0, 0, Color{})
	g.WriteRunes([]rune("b"), IndexedColor(1), DefaultBg(), 0, 0, 0, Color{})
	if g.GetCell(1, 0).Fg != IndexedColor(1) {
		t.Fatal("recycled ID used stale ANSI style")
	}
	g.ScrollUpWithBg(2, IndexedColor(3))
	g.ScrollUp(2)
	for _, r := range g.rows {
		for _, cell := range r.cells {
			if cell != blankStored {
				t.Fatal("nonblank recycled tail")
			}
		}
	}
	if g.styles.liveCount() != 0 {
		t.Fatal("recycled rows leaked styles")
	}
}
