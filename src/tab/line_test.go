package tab

import "testing"

func TestLineBelongsToItsPane(t *testing.T) {
	left, right := testPane(1), testPane(2)
	root := &SplitNode{SplitDir: SplitVertical, Ratio: 0.5}
	root.Children = []*SplitNode{{Pane: left, Ratio: 0.5, Parent: root}, {Pane: right, Ratio: 0.5, Parent: root}}
	tb := &Tab{root: root, activeNode: root.Children[0], Terminal: left.Terminal}
	typed := func(s string) {
		for _, r := range s {
			tb.GetActivePane().Line.AddChar(r)
		}
	}
	typed("echo ")
	tb.SetActivePane(right)
	if got := right.Line.Text(); got != "" {
		t.Fatalf("other pane sees %q", got)
	}
	typed("fonts")
	tb.SetActivePane(left)
	typed("fonts")
	if left.Line.Text() != "echo fonts" || right.Line.Text() != "fonts" {
		t.Fatalf("left %q right %q", left.Line.Text(), right.Line.Text())
	}
}
