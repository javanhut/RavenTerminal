package commands

import "runtime"

type HelpSection struct {
	Title    string
	Bindings [][2]string
}

// HelpSections is shared by the overlay and the keybindings command.
func HelpSections() []HelpSection {
	// Platform-aware modifier labels. The Super (Cmd) layer is identical on
	// every platform; Linux shows its conventional Ctrl+Shift chords with
	// the Super alias where the letters differ.
	isMac := runtime.GOOS == "darwin"
	mod := "Ctrl+Shift"
	aiKey := "Super+Shift+A / Ctrl+Shift+A"
	selectKey := "Super+A / Ctrl+A"
	pasteKey := "Super+V / Ctrl+Shift+P"
	splitV := "Super+D / Ctrl+Shift+V"
	splitH := "Super+Shift+D / Ctrl+Shift+H"
	nextTab := "Ctrl+Tab / Super+Shift+]"
	prevTab := "Ctrl+Shift+Tab / Super+Shift+["
	cyclePanes := "Super+Shift+Tab"
	// Find stays on the Super layer on Linux too: Ctrl+Shift+F is already the
	// web-search panel there, so there is no Ctrl+Shift chord left for it.
	findKey := "Super+Shift+F"
	if isMac {
		mod = "Cmd"
		aiKey = "Cmd+Shift+A"
		selectKey = "Cmd+A"
		pasteKey = "Cmd+V"
		splitV = "Cmd+D"
		splitH = "Cmd+Shift+D"
		nextTab = "Cmd+Shift+]"
		prevTab = "Cmd+Shift+["
		cyclePanes = "Cmd+Shift+Tab"
		findKey = "Cmd+Shift+F"
	}

	return []HelpSection{
		{
			Title: "General",
			Bindings: [][2]string{
				{mod + "+Q", "Exit terminal"},
				{mod + "+C", "Copy selection"},
				{pasteKey, "Paste clipboard"},
				{"Shift+Enter", "Toggle fullscreen"},
				{mod + "+K", "Show/hide help"},
				{mod + "+S", "Open settings"},
				{mod + "+F", "Toggle web search"},
				{findKey, "Find in scrollback"},
				{aiKey, "Toggle AI chat"},
				{mod + "++", "Zoom in"},
				{mod + "+-", "Zoom out"},
				{mod + "+0", "Reset zoom"},
			},
		},
		{
			Title: "Tab Management",
			Bindings: [][2]string{
				{mod + "+T", "New tab"},
				{mod + "+X", "Close current tab"},
				{mod + "+1..9", "Jump to tab N"},
				{nextTab, "Next tab"},
				{prevTab, "Previous tab"},
				{"Drag chip", "Reorder tabs"},
				{"Drag chip right", "Tear tab into a new window"},
			},
		},
		{
			Title: "Split Panes",
			Bindings: [][2]string{
				{splitV, "Split vertical"},
				{splitH, "Split horizontal"},
				{mod + "+W", "Close pane"},
				{cyclePanes, "Cycle panes"},
				{mod + "+]", "Next pane"},
				{mod + "+[", "Previous pane"},
				{mod + "+[ or ]", "Cycle overlay panel (when open)"},
				{mod + "+R", "Toggle resize mode"},
				{"Arrow Keys", "Resize active pane in resize mode"},
			},
		},
		{
			Title: "Web Search / AI Chat",
			Bindings: [][2]string{
				{selectKey, "Select all in focused input"},
				{"Enter", "Search / open result / send message"},
				{"Ctrl+R", "Retry web search or preview"},
				{"Ctrl+A", "Send web preview to AI outside find editing"},
				{"Ctrl+I", "Insert selected preview text into shell"},
				{"Shift+Enter", "Newline in AI message"},
				{"Up/Down", "Select result, history, or scroll"},
				{"Ctrl+O", "Open result in browser"},
				{"Ctrl+Shift+R", "Toggle reader proxy"},
				{"Ctrl+T", "Expand/collapse AI thinking"},
				{"Ctrl+U", "Clear input"},
				{"Esc", "Back / close panel"},
			},
		},
		{
			Title: "Scrolling",
			Bindings: [][2]string{
				{"Mouse Wheel", "Scroll 3 lines"},
				{"Shift+Up", "Scroll up 1 line"},
				{"Shift+Down", "Scroll down 1 line"},
				{"Shift+PageUp", "Scroll up 5 lines"},
				{"Shift+PageDown", "Scroll down 5 lines"},
			},
		},
		{
			Title: "Text Navigation",
			Bindings: [][2]string{
				{"Home", "Beginning of line"},
				{"End", "End of line"},
				{"PageUp", "Page up"},
				{"PageDown", "Page down"},
				{"Insert", "Toggle insert mode"},
				{"Delete", "Delete character"},
			},
		},
		{
			Title: "Modifier Keys",
			Bindings: [][2]string{
				{"Ctrl+letter", "Control character"},
				{"Alt+letter", "ESC + letter"},
				{"Ctrl+D", "End of input"},
				{"Ctrl+Z", "Suspend process"},
				{"Ctrl+L", "Clear screen"},
			},
		},
		{
			Title: "Function Keys",
			Bindings: [][2]string{
				{"F1-F12", "Passed to app"},
			},
		},
	}
}
