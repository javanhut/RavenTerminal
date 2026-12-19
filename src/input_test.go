package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-gl/glfw/v3.3/glfw"
	"github.com/javanhut/RavenTerminal/src/aipanel"
	"github.com/javanhut/RavenTerminal/src/config"
	"github.com/javanhut/RavenTerminal/src/menu"
	"github.com/javanhut/RavenTerminal/src/ollama"
	"github.com/javanhut/RavenTerminal/src/parser"
	"github.com/javanhut/RavenTerminal/src/searchpanel"
	"github.com/javanhut/RavenTerminal/src/tab"
)

func TestFocusedInputShortcuts(t *testing.T) {
	for _, name := range []string{"AI", "settings", "web", "page find", "scrollback find"} {
		t.Run(name, func(t *testing.T) {
			a := newDrainTestApp()
			a.toast = new(toastState)
			switch name {
			case "AI":
				a.aiPanel.Toggle()
			case "settings":
				a.settingsMenu.State = menu.MenuMain
				a.settingsMenu.InputActive = true
			case "web":
				a.searchPanel.Toggle()
			case "page find":
				a.searchPanel.Toggle()
				a.searchPanel.Mode = searchpanel.ModePreview
				a.searchPanel.StartFind()
			case "scrollback find":
				a.find.open = true
			}
			clip := ""
			press := func(k glfw.Key) {
				t.Helper()
				if !a.handleInputShortcut(k, glfw.ModSuper, func() string { return clip }, func(s string) { clip = s }) {
					t.Fatalf("unhandled %v", k)
				}
			}
			a.focusedInput().insert("🎨hello")
			press(glfw.KeyA)
			press(glfw.KeyC)
			if clip != "🎨hello" || !*a.focusedInput().selected {
				t.Fatal("copy lost selection")
			}
			a.onChar(nil, '界')
			if a.focusedInput().text != "界" || *a.focusedInput().selected {
				t.Fatal("typing failed to replace")
			}
			press(glfw.KeyA)
			clip = "one\r\ntwo"
			press(glfw.KeyV)
			want := "one two"
			if name == "AI" {
				want = "one\ntwo"
			}
			if got := a.focusedInput().text; got != want {
				t.Fatalf("paste: %q", got)
			}
			for _, k := range []glfw.Key{glfw.KeyDelete, glfw.KeyBackspace, glfw.KeyX} {
				a.focusedInput().insert("abc")
				press(glfw.KeyA)
				press(k)
				if a.focusedInput().text != "" || *a.focusedInput().selected {
					t.Fatal("selection not cleared")
				}
			}
		})
	}
}

func TestNoInputShortcutsInTerminalOrPreview(t *testing.T) {
	a := newDrainTestApp()
	a.toast = new(toastState)
	a.aiPanel.Open = true
	if a.handleInputShortcut(glfw.KeyA, glfw.ModControl, nil, nil) {
		t.Fatal("stole terminal Ctrl+A")
	}
	a.aiPanel.Open = false
	a.searchPanel.Toggle()
	a.searchPanel.Mode = searchpanel.ModePreview
	if a.handleInputShortcut(glfw.KeyA, glfw.ModControl, nil, nil) {
		t.Fatal("stole preview summary")
	}
}

func TestPreviewPasteEditsQueryNotShell(t *testing.T) {
	a := newDrainTestApp()
	a.toast = new(toastState)
	a.searchPanel.Toggle()
	a.searchPanel.SetQuery("go ")
	a.searchPanel.Mode = searchpanel.ModePreview
	paste := func() bool {
		return a.handleInputShortcut(glfw.KeyV, glfw.ModSuper, func() string { return "rm x\ny" }, nil)
	}
	if !paste() || a.searchPanel.Query != "go rm x y" {
		t.Fatalf("query %q", a.searchPanel.Query)
	}
	a.searchPanel.Mode = searchpanel.ModePreview
	a.searchPanel.Focused = false
	if paste() {
		t.Fatal("stole a paste meant for the terminal")
	}
}

func TestSendingPageKeepsDraft(t *testing.T) {
	a := newDrainTestApp()
	a.toast, a.tabManager = new(toastState), &tab.TabManager{}
	p := a.aiPanel
	p.SetInput("my draft")
	a.settingsMenu.Config = nil
	if a.startAIChat("page") || p.Input != "my draft" {
		t.Fatal("unsent page changed the draft")
	}
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	a.settingsMenu.Config = &config.Config{Ollama: config.OllamaConfig{URL: server.URL, Model: "test"}}
	if !a.startAIChat("page") || p.Input != "my draft" || p.Messages[0].Content != "page" {
		t.Fatalf("draft %q, messages %+v", p.Input, p.Messages)
	}
	p.NewChat()
	p.SetInput("my draft")
	a.submitAIInput()
	if p.Input != "" || p.Messages[0].Content != "my draft" {
		t.Fatal("sending the draft should clear it")
	}
	p.NewChat()
}

func TestNewChatCancelsAndRejectsOldStream(t *testing.T) {
	a := newDrainTestApp()
	a.toast = new(toastState)
	p := a.aiPanel
	p.Enabled = true
	p.Toggle()
	p.LoadedModel = "model"
	p.ModelLoaded = true
	p.SetInput("draft")
	p.SelectAllInput()
	p.AddMessage("user", "old")
	p.WrappedForRender(20)
	p.SelectionActive = true
	p.AnchorOffset = 3
	p.Scroll = 1
	p.Status = "loading"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	old := p.BeginRequest(cancel)
	a.submitAIInput()
	if p.RequestID != old || p.Status != "loading" {
		t.Fatal("submitted during request")
	}
	p.NewChat()
	if ctx.Err() == nil || p.Loading || !p.Open || !p.Focused || !p.ModelLoaded || p.LoadedModel != "model" || p.Input != "" || p.InputSelected || p.Status != "" || p.SelectionActive || p.Scroll != 0 || p.AnchorOffset != 0 || len(p.WrappedLines) != 0 || len(p.Messages) != 0 {
		t.Fatalf("reset: %+v", p)
	}
	current := p.BeginRequest(nil)
	a.aiResponses <- aiResponse{id: old, token: "late"}
	a.aiResponses <- aiResponse{id: old, toolNote: "late tool"}
	a.aiResponses <- aiResponse{id: old, done: true, err: errors.New("late error")}
	a.aiResponses <- aiResponse{id: current, token: "new"}
	a.drainAIResponses()
	if !p.Loading || len(p.Messages) != 1 || p.Messages[0].Content != "new" {
		t.Fatalf("stale response: %+v", p)
	}
}

func TestLocalCommandsDoNotSubmitShellLine(t *testing.T) {
	a, line := &App{}, new(tab.LineTracker)
	typed := func(s string) {
		for _, r := range s {
			line.AddChar(r)
		}
	}
	term := parser.NewTerminal(100, 30)
	for _, cmd := range []string{"keybindings", "raven-keybindings", "echo keybindings", "keybindings | cat"} {
		term.Process([]byte("\r\n$ " + cmd))
		typed(cmd)
		w := new(captureWriter)
		handled := a.handleLocalCommand(line, term, w.Write)
		want := !strings.Contains(cmd, " ")
		if handled != want || line.Text() != "" || (want && string(w.data) != "\x15") || (!want && len(w.data) > 0) {
			t.Fatalf("%q handled=%v PTY=%q", cmd, handled, w.data)
		}
		// The shell redraws its prompt where the cursor is, so it must be there.
		if col, row := term.GetGrid().GetCursor(); col != len("$ "+cmd) || term.GetGrid().GetCell(0, row).Char != '$' {
			t.Fatalf("%q left the cursor at %d,%d, off the prompt", cmd, col, row)
		}
	}
	term.Process([]byte("\x1b[?1049h"))
	typed("keybindings")
	if a.handleLocalCommand(line, term, new(captureWriter).Write) {
		t.Fatal("intercepted TUI input")
	}
}

// The tracker sees only typed characters. Once the shell's line may differ,
// Enter must reach the shell instead of erasing it and printing Raven's help.
func TestLocalCommandsNeedATrackedLine(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ctrl := func(k glfw.Key) func(*App) {
		return func(a *App) { a.onKey(nil, k, 0, glfw.Press, glfw.ModControl) }
	}
	plain := func(k glfw.Key) func(*App) {
		return func(a *App) { a.onKey(nil, k, 0, glfw.Press, 0) }
	}
	paste := func(a *App) {
		pasteToShell(a.tabManager.ActiveTab().GetActivePane(), "echo ")
	}
	for _, c := range []struct {
		name   string
		before []func(*App)
		want   bool
	}{
		{"typed", nil, true},
		{"reverse search", []func(*App){ctrl(glfw.KeyR)}, false},
		{"history", []func(*App){plain(glfw.KeyUp)}, false},
		{"cursor", []func(*App){plain(glfw.KeyLeft)}, false},
		{"completion", []func(*App){plain(glfw.KeyTab)}, false},
		{"paste", []func(*App){paste}, false},
		{"partial clear", []func(*App){plain(glfw.KeyLeft), ctrl(glfw.KeyU)}, false},
		{"clear screen", []func(*App){ctrl(glfw.KeyL)}, true},
		{"cancelled", []func(*App){plain(glfw.KeyUp), ctrl(glfw.KeyC)}, true},
		{"submitted", []func(*App){plain(glfw.KeyUp), plain(glfw.KeyEnter)}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			tm, err := tab.NewTabManagerIn(90, 80, t.TempDir(), []string{"/bin/sh", "-c", "stty raw -echo; exec cat >/dev/null"})
			if err != nil {
				t.Fatal(err)
			}
			at := tm.ActiveTab()
			defer at.Close()
			a := newDrainTestApp()
			a.toast, a.tabManager = new(toastState), tm
			for _, step := range c.before {
				step(a)
			}
			a.currentMods = 0
			for _, r := range "keybindings" {
				a.onChar(nil, r)
			}
			a.onKey(nil, glfw.KeyEnter, 0, glfw.Press, 0)
			if got := strings.Contains(at.Terminal.GetGrid().VisibleText(), "Split vertical"); got != c.want {
				t.Fatalf("intercepted=%v, want %v", got, c.want)
			}
		})
	}
}

func TestChatButtonsStartAndCancelRequest(t *testing.T) {
	requests := make(chan []ollama.Message, 2)
	cancelled := make(chan struct{}, 2)
	stop := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []ollama.Message }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		requests <- req.Messages
		select {
		case <-r.Context().Done():
			cancelled <- struct{}{}
		case <-stop:
		}
	}))
	defer server.Close()
	defer close(stop)
	a := newDrainTestApp()
	a.tabManager = &tab.TabManager{}
	a.settingsMenu.Config = &config.Config{Ollama: config.OllamaConfig{URL: server.URL, Model: "test"}}
	p := a.aiPanel
	p.Toggle()
	p.ModelLoaded, p.LoadedURL, p.LoadedModel = true, server.URL, "test"
	l := p.Layout(1800, 1400, 20, 36)
	click := func(b aipanel.Button) {
		if !a.handleAIButton(l, b.X+b.W/2, b.Y+b.H/2) {
			t.Fatal("missed button")
		}
	}
	click(l.Send)
	if p.Loading {
		t.Fatal("sent empty draft")
	}
	for _, text := range []string{"first", "fresh"} {
		p.SetInput(text)
		click(l.Send)
		p.SetInput("next draft")
		click(l.Send)
		if !p.Loading || p.Input != "next draft" {
			t.Fatal("send during active request")
		}
		select {
		case messages := <-requests:
			if len(messages) != 1 || messages[0].Role != "user" || messages[0].Content != text {
				t.Fatalf("bad history: %+v", messages)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("request did not arrive")
		}
		click(l.NewChat)
		select {
		case <-cancelled:
		case <-time.After(2 * time.Second):
			t.Fatal("request not cancelled")
		}
	}
}
