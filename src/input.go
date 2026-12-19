package main

import (
	"strings"

	"github.com/go-gl/glfw/v3.3/glfw"
	"github.com/javanhut/RavenTerminal/src/keybindings"
	"github.com/javanhut/RavenTerminal/src/searchpanel"
)

// Each editor owns its selection. Keep edit shortcuts ahead of global actions
// (notably close tab) and never forward a field paste to the PTY.
type inputField struct {
	text      string
	selected  *bool
	clear     func()
	insert    func(string)
	multiline bool
}

func (a *App) focusedInput() inputField {
	m, ai, web := a.settingsMenu, a.aiPanel, a.searchPanel
	switch {
	case a.find.open:
		return inputField{a.find.query, &a.find.selected, func() { a.find.query = ""; a.runFind() }, a.insertFind, false}
	case m.IsOpen():
		if m.InputMode() {
			return inputField{m.InputBuffer, &m.InputSelected, m.ClearInput, m.HandlePaste, m.InputIsMultiline()}
		}
	case ai.Open && ai.Focused:
		return inputField{ai.Input, &ai.InputSelected, ai.ClearInput, ai.InsertInput, true}
	case web.Open && web.Focused:
		if web.Mode != searchpanel.ModePreview {
			return inputField{web.Query, &web.QuerySelected, web.ClearQuery, web.InsertQuery, false}
		}
		if web.FindEditing {
			return inputField{web.FindQuery, &web.FindSelected, web.FindClear, web.InsertFind, false}
		}
	}
	return inputField{}
}

func (a *App) handleInputShortcut(key glfw.Key, mods glfw.ModifierKey, read func() string, write func(string)) bool {
	f := a.focusedInput()
	if f.selected == nil {
		// A focused web preview has no visible field, but typing there edits
		// the query. Paste follows the typing, never the shell underneath.
		web := a.searchPanel
		if a.settingsMenu.IsOpen() || !web.Open || !web.Focused || keybindings.InputAction(key, mods) != keybindings.ActionPaste {
			return false
		}
		f = inputField{web.Query, &web.QuerySelected, web.ClearQuery, web.InsertQuery, false}
	}
	if *f.selected {
		switch key {
		case glfw.KeyBackspace, glfw.KeyDelete:
			*f.selected = false
			f.clear()
			return true
		case glfw.KeyLeft, glfw.KeyRight, glfw.KeyHome, glfw.KeyEnd, glfw.KeyUp, glfw.KeyDown:
			*f.selected = false
		}
	}
	action := keybindings.InputAction(key, mods)
	switch action {
	case keybindings.ActionSelectAllInput:
		*f.selected = f.text != ""
	case keybindings.ActionCutInput, keybindings.ActionCopy:
		if !*f.selected {
			return action == keybindings.ActionCutInput
		}
		write(f.text)
		if action == keybindings.ActionCutInput {
			*f.selected = false
			f.clear()
		}
	case keybindings.ActionPaste:
		clip := read()
		if clip != "" {
			clip = strings.ReplaceAll(strings.ReplaceAll(clip, "\r\n", "\n"), "\r", "\n")
			if !f.multiline {
				clip = strings.ReplaceAll(clip, "\n", " ")
			}
			f.insert(clip)
			a.showToast("Pasted from clipboard")
		}
	default:
		return false
	}
	return true
}
