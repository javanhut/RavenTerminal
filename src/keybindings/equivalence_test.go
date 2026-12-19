package keybindings

import (
	"testing"

	"github.com/go-gl/glfw/v3.3/glfw"
)

// The Super (Cmd) layer must be identical on macOS and Linux so muscle
// memory transfers between machines.
func TestSuperLayerEquivalentAcrossPlatforms(t *testing.T) {
	prev := isMacOS
	defer func() { isMacOS = prev }()

	super := glfw.ModSuper
	superShift := glfw.ModSuper | glfw.ModShift
	cases := []struct {
		name string
		key  glfw.Key
		mods glfw.ModifierKey
		want KeyAction
	}{
		{"Super+Q exit", glfw.KeyQ, super, ActionExit},
		{"Super+C copy", glfw.KeyC, super, ActionCopy},
		{"Super+V paste", glfw.KeyV, super, ActionPaste},
		{"Super+T new tab", glfw.KeyT, super, ActionNewTab},
		{"Super+X close tab", glfw.KeyX, super, ActionCloseTab},
		{"Super+W close pane", glfw.KeyW, super, ActionClosePane},
		{"Super+D split vertical", glfw.KeyD, super, ActionSplitVertical},
		{"Super+Shift+D split horizontal", glfw.KeyD, superShift, ActionSplitHorizontal},
		{"Super+K help", glfw.KeyK, super, ActionShowHelp},
		{"Super+Shift+] next tab", glfw.KeyRightBracket, superShift, ActionNextTab},
		{"Super+Shift+[ prev tab", glfw.KeyLeftBracket, superShift, ActionPrevTab},
		{"Super+] next pane", glfw.KeyRightBracket, super, ActionNextPane},
		{"Super+[ prev pane", glfw.KeyLeftBracket, super, ActionPrevPane},
		{"Super+Shift+Tab cycle panes", glfw.KeyTab, superShift, ActionNextPane},
		{"Super+= zoom in", glfw.KeyEqual, super, ActionZoomIn},
		{"Super+- zoom out", glfw.KeyMinus, super, ActionZoomOut},
		{"Super+0 zoom reset", glfw.Key0, super, ActionZoomReset},
		{"Super+S settings", glfw.KeyS, super, ActionOpenMenu},
		{"Super+F search panel", glfw.KeyF, super, ActionToggleSearchPanel},
		{"Super+Shift+F find in scrollback", glfw.KeyF, superShift, ActionFindInScrollback},
		{"Super+A reserved for editing", glfw.KeyA, super, ActionNone},
		{"Super+Shift+A ai panel", glfw.KeyA, superShift, ActionToggleAIPanel},
		{"Super+R resize mode", glfw.KeyR, super, ActionToggleResizeMode},
		{"Super+1 select tab", glfw.Key1, super, ActionSelectTab},
	}

	for _, mac := range []bool{true, false} {
		isMacOS = mac
		for _, c := range cases {
			res := TranslateKey(c.key, c.mods, false)
			if res.Action != c.want {
				t.Errorf("mac=%v %s = %v, want %v", mac, c.name, res.Action, c.want)
			}
		}
	}
}

// Linux keeps its conventional Ctrl+Shift aliases alongside the Super layer.
func TestLinuxCtrlShiftAliases(t *testing.T) {
	prev := isMacOS
	defer func() { isMacOS = prev }()
	isMacOS = false

	cs := glfw.ModControl | glfw.ModShift
	cases := []struct {
		name string
		key  glfw.Key
		want KeyAction
	}{
		{"Ctrl+Shift+A ai panel", glfw.KeyA, ActionToggleAIPanel},
		{"Ctrl+Shift+Q quit", glfw.KeyQ, ActionExit},
		{"Ctrl+Shift+R resize", glfw.KeyR, ActionToggleResizeMode},
		{"Ctrl+Shift+C copy", glfw.KeyC, ActionCopy},
		{"Ctrl+Shift+P paste", glfw.KeyP, ActionPaste},
		{"Ctrl+Shift+T new tab", glfw.KeyT, ActionNewTab},
		{"Ctrl+Shift+V split vertical", glfw.KeyV, ActionSplitVertical},
		{"Ctrl+Shift+H split horizontal", glfw.KeyH, ActionSplitHorizontal},
		{"Ctrl+Shift+] next pane", glfw.KeyRightBracket, ActionNextPane},
		{"Ctrl+Shift+[ prev pane", glfw.KeyLeftBracket, ActionPrevPane},
		{"Ctrl+Shift+K help", glfw.KeyK, ActionShowHelp},
		{"Ctrl+Shift+S settings", glfw.KeyS, ActionOpenMenu},
	}
	for _, c := range cases {
		res := TranslateKey(c.key, cs, false)
		if res.Action != c.want {
			t.Errorf("%s = %v, want %v", c.name, res.Action, c.want)
		}
	}
}

// Plain-Ctrl control characters must keep flowing to the shell on both
// platforms (the leader layers must not capture them).
func TestControlCharsUntouched(t *testing.T) {
	prev := isMacOS
	defer func() { isMacOS = prev }()
	for _, mac := range []bool{true, false} {
		isMacOS = mac
		res := TranslateKey(glfw.KeyC, glfw.ModControl, false)
		if res.Action != ActionInput || len(res.Data) != 1 || res.Data[0] != 0x03 {
			t.Errorf("mac=%v Ctrl+C = %v %v, want input 0x03", mac, res.Action, res.Data)
		}
	}
}

// Find and the web-search panel share the F key, so the two must stay
// distinguishable on both platforms. On Linux the leader IS Ctrl+Shift, which
// is why find lives on the Super layer rather than following `primary`.
func TestFindDoesNotCollideWithSearchPanel(t *testing.T) {
	prev := isMacOS
	defer func() { isMacOS = prev }()

	for _, mac := range []bool{true, false} {
		isMacOS = mac
		if got := TranslateKey(glfw.KeyF, glfw.ModSuper|glfw.ModShift, false).Action; got != ActionFindInScrollback {
			t.Fatalf("isMacOS=%v: Super+Shift+F = %v, want ActionFindInScrollback", mac, got)
		}
	}

	isMacOS = false
	if got := TranslateKey(glfw.KeyF, glfw.ModControl|glfw.ModShift, false).Action; got != ActionToggleSearchPanel {
		t.Fatalf("linux Ctrl+Shift+F = %v, want ActionToggleSearchPanel (the leader chord)", got)
	}
	isMacOS = true
	if got := TranslateKey(glfw.KeyF, glfw.ModSuper, false).Action; got != ActionToggleSearchPanel {
		t.Fatalf("mac Cmd+F = %v, want ActionToggleSearchPanel", got)
	}
}

// Super+Ctrl is the compositor's layer on Linux (Huginn's window management
// lives there), so the terminal must neither act on it nor pass it to the
// shell — even though under Huginn the chords never arrive at all.
func TestLinuxSuperCtrlIsReservedForTheCompositor(t *testing.T) {
	prev := isMacOS
	defer func() { isMacOS = prev }()
	isMacOS = false

	sc := glfw.ModSuper | glfw.ModControl
	cases := []struct {
		name string
		key  glfw.Key
		mods glfw.ModifierKey
	}{
		{"Super+Ctrl+T (Huginn: open a terminal)", glfw.KeyT, sc},
		{"Super+Ctrl+Q (Huginn: close window)", glfw.KeyQ, sc},
		{"Super+Ctrl+C (Huginn: carousel)", glfw.KeyC, sc},
		{"Super+Ctrl+A (Huginn: pinned apps)", glfw.KeyA, sc},
		{"Super+Ctrl+Space (Huginn: launcher)", glfw.KeySpace, sc},
		{"Super+Ctrl+1 (Huginn: workspace)", glfw.Key1, sc},
		{"Super+Ctrl+Shift+1 (Huginn: send to workspace)", glfw.Key1, sc | glfw.ModShift},
		{"Super+Ctrl+Left (Huginn: move window)", glfw.KeyLeft, sc},
	}
	for _, c := range cases {
		res := TranslateKey(c.key, c.mods, false)
		if res.Action != ActionNone || len(res.Data) != 0 {
			t.Errorf("linux %s = %v %v, want nothing", c.name, res.Action, res.Data)
		}
	}

	// On macOS there is no such compositor, and Cmd+Ctrl chords are the
	// app's own — the guard must not leak across.
	isMacOS = true
	if got := TranslateKey(glfw.KeyT, sc, false).Action; got != ActionNewTab {
		t.Errorf("mac Cmd+Ctrl+T = %v, want ActionNewTab", got)
	}
}

func TestEditingAndShellChords(t *testing.T) {
	prev := isMacOS
	defer func() { isMacOS = prev }()
	for _, mac := range []bool{true, false} {
		isMacOS = mac
		for key := glfw.KeyA; key <= glfw.KeyZ; key++ {
			res := TranslateKey(key, glfw.ModControl, false)
			if res.Action != ActionInput || string(res.Data) != string(rune(key-glfw.KeyA+1)) {
				t.Errorf("mac=%v Ctrl+%c intercepted: %+v", mac, key, res)
			}
		}
		if InputAction(glfw.KeyA, glfw.ModSuper) != ActionSelectAllInput || (!mac && InputAction(glfw.KeyA, glfw.ModControl) != ActionSelectAllInput) {
			t.Fatal("missing input selection")
		}
		if InputAction(glfw.KeyA, glfw.ModSuper|glfw.ModShift) != ActionToggleAIPanel {
			t.Fatal("select all captured toggle")
		}
		if ReservedChord(glfw.ModSuper|glfw.ModControl|glfw.ModShift) == mac {
			t.Fatal("wrong compositor reservation")
		}
	}
}
