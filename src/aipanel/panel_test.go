package aipanel

import (
	"strings"
	"testing"

	"github.com/javanhut/RavenTerminal/src/grid"
)

// Wrapped lines must be measured in display cells, not bytes: emoji are 4
// bytes but 2 cells, so byte-based wrapping pushed lines past the panel edge
// (or wrapped far too early) whenever a model reply contained one.
func TestWrapTextCountsCellsNotBytes(t *testing.T) {
	// 10 cells of emoji (5 runes x 2 cells) must wrap at a 6-cell limit
	// into ceil(10/6)-ish chunks, never split mid-rune.
	lines := wrapText("🎨🎨🎨🎨🎨", 6, "", "")
	for _, l := range lines {
		if grid.StringWidth(l) > 6 {
			t.Errorf("line %q is %d cells, limit 6", l, grid.StringWidth(l))
		}
		if strings.ContainsRune(l, '�') {
			t.Errorf("line %q split mid-rune", l)
		}
	}
}

func TestWrapTextPlainAsciiUnchanged(t *testing.T) {
	lines := wrapText("one two three four", 10, "AI: ", "    ")
	want := []string{"AI: one", "    two", "    three", "    four"}
	for i, l := range lines {
		if grid.StringWidth(l) > 10 {
			t.Errorf("line %q exceeds limit", l)
		}
		if i < len(want) && l != want[i] {
			t.Errorf("line %d = %q, want %q", i, l, want[i])
		}
	}
}

func TestWrapInputTextEmoji(t *testing.T) {
	for _, l := range wrapInputText("hello 😊 world this is a longer line 😊 with emoji", 12) {
		if grid.StringWidth(l) > 12 {
			t.Errorf("input line %q is %d cells, limit 12", l, grid.StringWidth(l))
		}
	}
}

func TestTruncateCells(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want string
	}{
		{"hello", 10, "hello"},
		{"hello world", 8, "hello..."},
		{"emoji 🎨🎨🎨🎨", 9, "emoji ..."},
	}
	for _, c := range cases {
		got := truncateCells(c.in, c.max)
		if got != c.want {
			t.Errorf("truncateCells(%q, %d) = %q, want %q", c.in, c.max, got, c.want)
		}
		if grid.StringWidth(got) > c.max {
			t.Errorf("truncateCells(%q, %d) = %q exceeds max", c.in, c.max, got)
		}
	}
}

// The bullet continuation indent must match the bullet prefix's display width
// ("• " is 4 bytes but 2 cells).
func TestBulletContinuationIndent(t *testing.T) {
	msg := []Message{{Role: "assistant", Content: "- " + strings.Repeat("word ", 20)}}
	lines := BuildWrappedLines(msg, 20)
	if len(lines) < 3 || !lines[0].IsRoleLabel {
		t.Fatalf("expected wrapped bullet, got %d lines", len(lines))
	}
	first := lines[1].Text  // "• word ..."
	second := lines[2].Text // continuation
	wantIndent := strings.Repeat(" ", grid.StringWidth("• "))
	if !strings.HasPrefix(second, wantIndent) || strings.HasPrefix(second, wantIndent+" ") {
		t.Errorf("continuation %q should be indented exactly %d cells (first line %q)",
			second, len(wantIndent), first)
	}
}

// panel_width_percent must actually control the panel width (it was once
// persisted by the menu but ignored here).
func TestLayoutWidthPercent(t *testing.T) {
	p := &Panel{}
	if got := p.Layout(2000, 1000, 10, 20).PanelWidth; got != 700 {
		t.Fatalf("default width = %v, want 700 (35%%)", got)
	}
	p.WidthPercent = 50
	if got := p.Layout(2000, 1000, 10, 20).PanelWidth; got != 1000 {
		t.Fatalf("width at 50%% = %v, want 1000", got)
	}
}

// WrappedForRender must reuse the cached wrap when nothing changed, and
// rebuild when the last message grows (streaming), the width changes, or
// thinking options toggle.
func TestWrappedForRenderCache(t *testing.T) {
	p := &Panel{Messages: []Message{{Role: "user", Content: "hello"}}}
	a := p.WrappedForRender(40)
	if len(a) == 0 {
		t.Fatal("no wrapped lines")
	}
	if b := p.WrappedForRender(40); &a[0] != &b[0] {
		t.Fatal("re-wrapped despite unchanged inputs")
	}
	p.Messages[0].Content = "hello world" // streaming growth of last message
	c := p.WrappedForRender(40)
	if &a[0] == &c[0] {
		t.Fatal("stale wrap after message growth")
	}
	if d := p.WrappedForRender(30); &c[0] == &d[0] {
		t.Fatal("stale wrap after width change")
	}
	p.ThinkingExpanded = true
	if e := p.WrappedForRender(30); len(e) == 0 {
		t.Fatal("wrap failed after option toggle")
	}
}

func TestConversationBlocks(t *testing.T) {
	lines := BuildWrappedLines([]Message{{Role: "user", Content: "hello"}, {Role: "assistant", Content: "world"}}, 24)
	if len(lines) != 5 || lines[0].Text != "You" || !lines[0].IsRoleLabel || lines[1].Text != "hello" || lines[2] != (WrappedLine{}) || lines[3].Text != "Assistant" || !lines[3].IsRoleLabel || lines[4].Text != "world" {
		t.Fatalf("blocks: %+v", lines)
	}
}

// The smallest window used to draw the conversation over the input label.
func TestShortWindowKeepsConversationVisible(t *testing.T) {
	p := New()
	for _, c := range []struct{ h, input, messages int }{{1800, 4, 14}, {1200, 4, 6}, {960, 4, 3}, {800, 2, 3}, {640, 1, 1}, {400, 1, 0}} {
		l := p.Layout(1400, c.h, 24, 53) // 15pt at 2x, as rendered
		if l.InputLines != c.input || l.VisibleLines != c.messages {
			t.Errorf("height %d: input %d messages %d, want %d and %d", c.h, l.InputLines, l.VisibleLines, c.input, c.messages)
		}
		if end := l.MessagesStart + (float32(l.VisibleLines)-0.75)*l.LineHeight; l.VisibleLines > 0 && end > l.InputLabelY-l.LineHeight*0.75 {
			t.Errorf("height %d: conversation overlaps the input label", c.h)
		}
	}
	// Shrinking the box keeps the caret, on the last line, in view.
	p.Layout(1400, 1800, 24, 53)
	p.SetInput("a\nb\nc\nd\ne")
	if p.InputScroll != 1 {
		t.Fatalf("tall scroll %d", p.InputScroll)
	}
	if l := p.Layout(1400, 640, 24, 53); p.InputScroll+l.InputLines != 5 || p.Input != "a\nb\nc\nd\ne" {
		t.Fatalf("caret hidden: scroll %d of %d", p.InputScroll, l.InputLines)
	}
}

func TestChatControlsAndScrolling(t *testing.T) {
	p := New()
	for _, cw := range []float32{8, 16, 24} {
		l := p.Layout(1440, 900, cw, 2*cw)
		for _, b := range []Button{l.NewChat, l.Send} {
			if !b.Contains(b.X+b.W/2, b.Y+b.H/2) || b.Contains(b.X+b.W, b.Y) || b.X < l.ContentX || b.X+b.W > l.ContentX+l.ContentWidth {
				t.Fatalf("button outside layout: %+v", l)
			}
		}
		if l.Send.Y < l.InputBoxY+l.InputBoxH || l.NewChat.Y+l.NewChat.H >= l.MessagesStart {
			t.Fatalf("overlap: %+v", l)
		}
	}
	p.SetInput("  ")
	if p.CanSend() {
		t.Fatal("blank send")
	}
	p.SetInput("a\nb\nc\nd\ne")
	if !p.CanSend() || p.InputScroll != 1 {
		t.Fatal("expected send and scroll to caret")
	}
	p.ScrollInputUp()
	p.WrapInput(p.InputWrapChars)
	if p.InputScroll != 0 {
		t.Fatal("render undid manual scroll")
	}
	p.SelectAllInput()
	p.AppendNewline()
	if p.Input != "\n" || p.InputSelected {
		t.Fatal("newline did not replace selection")
	}
	p.SetInput("🎨x")
	p.Backspace()
	if p.Input != "🎨" {
		t.Fatal("backspace split unicode")
	}
	p.StartLoading()
	if p.CanSend() {
		t.Fatal("duplicate submission")
	}
}
