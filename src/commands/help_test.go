package commands

import (
	"strings"
	"testing"
)

func TestPrintedKeybindings(t *testing.T) {
	for _, name := range []string{"keybindings", "raven-keybindings"} {
		r := HandleCommand(name, nil)
		for _, text := range []string{"Split vertical", "Split horizontal", "Close pane", "Toggle web search", "Toggle AI chat", "Shift+A", "Select all", "Toggle resize mode", "Find in scrollback", "change-font"} {
			if !r.Handled || !strings.Contains(r.Output, text) {
				t.Errorf("%s missing %q", name, text)
			}
		}
	}
}
