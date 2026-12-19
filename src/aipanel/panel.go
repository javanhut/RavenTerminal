package aipanel

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/javanhut/RavenTerminal/src/grid"
)

// cells returns the display width of s in terminal cells (wide runes such as
// emoji count 2), matching how the renderer advances when drawing panel text.
// All wrapping/truncation here must use cells, never len(): byte counts split
// multibyte runes and overcount emoji, which is what used to push wrapped
// lines out of the panel.
func cells(s string) int { return grid.StringWidth(s) }

// fitRunes returns how many leading runes of rs fit within maxCells.
func fitRunes(rs []rune, maxCells int) int {
	w := 0
	for i, r := range rs {
		rw := grid.RuneWidth(r)
		if w+rw > maxCells {
			return i
		}
		w += rw
	}
	return len(rs)
}

// truncateCells truncates s to at most max cells, appending an ellipsis when
// something was cut.
func truncateCells(s string, max int) string {
	if max <= 0 || cells(s) <= max {
		return s
	}
	rs := []rune(s)
	return string(rs[:fitRunes(rs, max-3)]) + "..."
}

// Spinner frames for loading animation
var spinnerFrames = []string{"|", "/", "-", "\\"}

// The input box shows up to inputVisibleLines. A short window shrinks it so the
// conversation keeps minMessageLines.
const (
	inputVisibleLines = 4
	minMessageLines   = 3
)

const spinnerFrameRate = 100 * time.Millisecond

type Message struct {
	Role     string
	Content  string
	Thinking string // Thinking/reasoning content (for thinking models)
}

type WrappedLine struct {
	Role        string
	Text        string
	InCode      bool // Whether this line is inside a code block
	IsRoleLabel bool
	IsHeader    bool // Whether this is a header line
	IsBullet    bool // Whether this is a bullet point
	IsThinking  bool // Whether this line is thinking content
}

type Panel struct {
	Open    bool
	Enabled bool
	Focused bool
	// WidthPercent is the panel width as a percent of the window (25-50,
	// from config panel_width_percent). Zero/out-of-range means default.
	WidthPercent  float32
	Input         string
	Status        string
	Loading       bool
	Messages      []Message
	Scroll        int
	AutoScroll    bool
	WasAtBottom   bool // Track if user was at bottom before new content
	WrapChars     int
	WrappedLines  []WrappedLine
	wrapCache     wrapCacheKey
	RequestID     int
	cancelRequest context.CancelFunc
	ModelLoaded   bool
	LoadedURL     string
	LoadedModel   string
	LoadingStart  time.Time

	// Thinking model support
	ShowThinking     bool // Whether to show thinking content
	ThinkingExpanded bool // Whether thinking sections are expanded
	ThinkingMode     bool // Whether thinking mode is enabled for requests

	// Multiline input support
	InputSelected  bool     // Entire draft selected, independent of transcript selection
	InputCursorPos int      // Cursor position in input string
	InputScroll    int      // Scroll offset for input area (in lines)
	inputRows      int      // Input lines the last Layout had room for (0: not laid out)
	InputLines     []string // Wrapped input lines for display
	InputWrapChars int      // Characters per line for wrapping

	// Mouse text selection
	SelectionActive bool
	SelectionStart  int // Start line index (in wrapped lines)
	SelectionEnd    int // End line index (in wrapped lines)

	// AnchorOffset is how many blank lines the renderer left above a
	// conversation shorter than the viewport (chat-style bottom anchoring).
	// Mouse hit-testing must subtract it when mapping y to a line index.
	AnchorOffset int
}

type Layout struct {
	PanelX        float32
	PanelY        float32
	PanelWidth    float32
	PanelHeight   float32
	ContentX      float32
	ContentWidth  float32
	LineHeight    float32
	HeaderY       float32
	NewChat, Send Button
	StatusY       float32
	MessagesStart float32
	MessagesEnd   float32
	InputLabelY   float32
	InputBoxY     float32
	InputBoxH     float32 // Height of input box (multiline)
	InputLines    int     // Number of visible lines in input box
	FooterY       float32
	VisibleLines  int
}

func New() *Panel {
	return &Panel{}
}

func (p *Panel) Toggle() {
	p.Open = !p.Open
	if p.Open {
		p.Focused = true
		// Conversations survive closing the panel; jump back to the latest
		// message when reopening one.
		if len(p.Messages) > 0 {
			p.AutoScroll = true
		}
	}
}

func (p *Panel) SetEnabled(enabled bool) {
	p.Enabled = enabled
	if !enabled {
		p.Open = false
		p.Reset()
	}
}

// NewChat discards conversation state while retaining configuration and the warm model.
func (p *Panel) NewChat() {
	if p.cancelRequest != nil {
		p.cancelRequest()
	}
	// Never reuse an ID. Responses may already be queued when cancellation runs.
	*p = Panel{
		Open: p.Open, Enabled: p.Enabled, Focused: p.Focused, WidthPercent: p.WidthPercent,
		RequestID: p.RequestID + 1, ModelLoaded: p.ModelLoaded, LoadedURL: p.LoadedURL, LoadedModel: p.LoadedModel,
		ShowThinking: p.ShowThinking, ThinkingMode: p.ThinkingMode,
	}
}

func (p *Panel) Reset() {
	p.NewChat()
	p.ModelLoaded = false
	p.LoadedURL = ""
	p.LoadedModel = ""
}

func (p *Panel) BeginRequest(cancel context.CancelFunc) int {
	if p.cancelRequest != nil {
		p.cancelRequest()
	}
	p.cancelRequest = cancel
	p.RequestID++
	p.StartLoading()
	return p.RequestID
}

// ToggleThinkingExpanded toggles the expanded state of thinking content
func (p *Panel) ToggleThinkingExpanded() {
	p.ThinkingExpanded = !p.ThinkingExpanded
}

func (p *Panel) SetInput(text string) {
	p.InputSelected = false
	p.Input = text
	p.InputCursorPos = len(text)
	p.updateInputLines()
}

func (p *Panel) SelectAllInput() {
	p.InputSelected = p.Input != ""
}

func (p *Panel) InsertInput(text string) {
	if text == "" {
		return
	}
	if p.InputSelected {
		p.ClearInput()
	}
	p.SetInput(p.Input + text)
}

func (p *Panel) AppendInput(char rune) { p.InsertInput(string(char)) }

func (p *Panel) AppendNewline() { p.InsertInput("\n") }

func (p *Panel) DeleteSelection() bool {
	if !p.InputSelected {
		return false
	}
	p.ClearInput()
	return true
}

func (p *Panel) Backspace() {
	if p.DeleteSelection() {
		return
	}
	if p.Input == "" {
		return
	}
	runes := []rune(p.Input)
	p.Input = string(runes[:len(runes)-1])
	p.InputCursorPos = len(p.Input)
	p.updateInputLines()
}

func (p *Panel) ClearInput() {
	p.InputSelected = false
	p.Input = ""
	p.InputCursorPos = 0
	p.InputScroll = 0
	p.InputLines = nil
}

// updateInputLines wraps the input text for display
func (p *Panel) updateInputLines() {
	if p.InputWrapChars <= 0 {
		p.InputWrapChars = 40 // Default
	}
	p.InputLines = wrapInputText(p.Input, p.InputWrapChars)
	rows := p.inputRows
	if rows == 0 {
		rows = inputVisibleLines
	}
	p.EnsureInputCursorVisible(rows)
}

// WrapInput wraps input text and updates scroll position
func (p *Panel) WrapInput(maxChars int) []string {
	if p.InputWrapChars != maxChars || p.InputLines == nil {
		p.InputWrapChars = maxChars
		p.updateInputLines()
	}
	return p.InputLines
}

// ScrollInputUp scrolls the input area up
func (p *Panel) ScrollInputUp() {
	if p.InputScroll > 0 {
		p.InputScroll--
	}
}

// ScrollInputDown scrolls the input area down
func (p *Panel) ScrollInputDown(visibleLines int) {
	maxScroll := max(len(p.InputLines)-visibleLines, 0)
	if p.InputScroll < maxScroll {
		p.InputScroll++
	}
}

// EnsureInputCursorVisible scrolls to make the cursor visible
func (p *Panel) EnsureInputCursorVisible(visibleLines int) {
	if len(p.InputLines) == 0 {
		p.InputScroll = 0
		return
	}

	// Find which line the cursor is on
	cursorLine := len(p.InputLines) - 1 // Default to last line

	// Ensure cursor line is visible
	if cursorLine < p.InputScroll {
		p.InputScroll = cursorLine
	} else if cursorLine >= p.InputScroll+visibleLines {
		p.InputScroll = cursorLine - visibleLines + 1
	}

	maxScroll := max(len(p.InputLines)-visibleLines, 0)
	if p.InputScroll > maxScroll {
		p.InputScroll = maxScroll
	}
}

// wrapInputText wraps text for the input area, preserving newlines
func wrapInputText(text string, maxChars int) []string {
	if maxChars <= 0 {
		maxChars = 40
	}

	var result []string
	lines := strings.SplitSeq(text, "\n")

	for line := range lines {
		if line == "" {
			result = append(result, "")
			continue
		}

		// Wrap long lines by display cells
		rs := []rune(line)
		for len(rs) > 0 {
			if cells(string(rs)) <= maxChars {
				result = append(result, string(rs))
				break
			}

			fit := max(fitRunes(rs, maxChars), 1)
			breakAt := fit
			// Prefer breaking after a space in the latter half of the line
			for i := fit - 1; i > 0; i-- {
				if rs[i] != ' ' {
					continue
				}
				if cells(string(rs[:i])) > maxChars/2 {
					breakAt = i + 1
				}
				break
			}

			result = append(result, string(rs[:breakAt]))
			rs = rs[breakAt:]
		}
	}

	if len(result) == 0 {
		result = append(result, "")
	}

	return result
}

func (p *Panel) AddMessage(role, content string) {
	cleaned := strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n"))
	if cleaned == "" {
		return
	}
	p.Messages = append(p.Messages, Message{Role: role, Content: cleaned})
	p.AutoScroll = true
}

// AddMessageWithThinking adds a message with both content and thinking
func (p *Panel) AddMessageWithThinking(role, content, thinking string) {
	cleaned := strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n"))
	thinkingCleaned := strings.TrimSpace(strings.ReplaceAll(thinking, "\r\n", "\n"))
	if cleaned == "" && thinkingCleaned == "" {
		return
	}
	p.Messages = append(p.Messages, Message{
		Role:     role,
		Content:  cleaned,
		Thinking: thinkingCleaned,
	})
	p.AutoScroll = true
}

// AppendToLastMessage appends content to the last message if it matches the given role.
// If no message exists or the last message is a different role, creates a new message.
func (p *Panel) AppendToLastMessage(role, content string) {
	if len(p.Messages) > 0 && p.Messages[len(p.Messages)-1].Role == role {
		p.Messages[len(p.Messages)-1].Content += content
	} else {
		p.Messages = append(p.Messages, Message{Role: role, Content: content})
	}
	p.AutoScroll = true
}

func (p *Panel) TrimMessages(maxMessages int) {
	if maxMessages <= 0 {
		return
	}
	if len(p.Messages) <= maxMessages {
		return
	}
	p.Messages = append([]Message{}, p.Messages[len(p.Messages)-maxMessages:]...)
}

// StartLoading marks the panel as loading with timestamp
func (p *Panel) StartLoading() {
	p.Loading = true
	p.LoadingStart = time.Now()
}

// SpinnerFrame returns the current spinner character based on elapsed time
func (p *Panel) SpinnerFrame() string {
	if !p.Loading {
		return ""
	}
	elapsed := time.Since(p.LoadingStart)
	frameCount := int(elapsed / spinnerFrameRate)
	return spinnerFrames[frameCount%len(spinnerFrames)]
}

// GetLastAssistantMessage returns the last assistant message content
func (p *Panel) GetLastAssistantMessage() string {
	for _, v := range slices.Backward(p.Messages) {
		if v.Role == "assistant" {
			return v.Content
		}
	}
	return ""
}

// IsAtBottom returns true if scroll is at the bottom of content
func (p *Panel) IsAtBottom(visibleLines int) bool {
	if len(p.WrappedLines) <= visibleLines {
		return true
	}
	maxScroll := len(p.WrappedLines) - visibleLines
	return p.Scroll >= maxScroll-1
}

// SaveScrollPosition saves whether user is at bottom before content changes
func (p *Panel) SaveScrollPosition(visibleLines int) {
	p.WasAtBottom = p.IsAtBottom(visibleLines)
}

// RestoreScrollPosition scrolls to bottom if user was at bottom before content changed
func (p *Panel) RestoreScrollPosition(visibleLines int) {
	if p.AutoScroll || p.WasAtBottom {
		maxScroll := max(len(p.WrappedLines)-visibleLines, 0)
		p.Scroll = maxScroll
		p.AutoScroll = false
	}
}

type Button struct{ X, Y, W, H float32 }

func (b Button) Contains(x, y float32) bool {
	return x >= b.X && x < b.X+b.W && y >= b.Y && y < b.Y+b.H
}

func (p *Panel) CanSend() bool {
	return !p.Loading && strings.TrimSpace(p.Input) != ""
}

func (p *Panel) Layout(width, height int, cellWidth, cellHeight float32) Layout {
	pct := p.WidthPercent
	if pct < 25 || pct > 50 {
		pct = 35 // unset or out of range: default
	}
	panelWidth := float32(width) * pct / 100
	minPanelWidth := float32(340)
	if cellWidth > 0 {
		wideMin := cellWidth * 32
		if wideMin > minPanelWidth {
			minPanelWidth = wideMin
		}
	}
	// Clamp the minimum to the available window width so a small window
	// never forces the panel past its own max-width boundary and clips.
	maxWidth := float32(width) - 20
	if maxWidth < 1 {
		maxWidth = 1
	}
	if minPanelWidth > maxWidth {
		minPanelWidth = maxWidth
	}
	if panelWidth < minPanelWidth {
		panelWidth = minPanelWidth
	}
	if panelWidth > maxWidth {
		panelWidth = maxWidth
	}

	panelHeight := float32(height) - 30
	// Clamp the height floor to the available window height so a small
	// window never forces the panel past its own max-height boundary.
	maxHeight := float32(height) - 20
	if maxHeight < 1 {
		maxHeight = 1
	}
	if panelHeight < 240 {
		panelHeight = 240
	}
	if panelHeight > maxHeight {
		panelHeight = maxHeight
	}
	// Final safety: the 240 floor above may still exceed maxHeight on very
	// small windows; clamp again so we never overflow.
	if panelHeight > maxHeight {
		panelHeight = maxHeight
	}

	panelX := float32(width) - panelWidth - 10
	panelY := float32(10)

	lineHeight := cellHeight * 1.35
	contentX := panelX + 18
	contentWidth := panelWidth - 36
	headerY := panelY + lineHeight*1.2
	statusY := headerY + lineHeight*1.1
	footerY := panelY + panelHeight - lineHeight*0.6

	// The header, status, labels and footer take 5.75 lines.
	inputRows := min(max(int(panelHeight/lineHeight-5.75)-minMessageLines, 1), inputVisibleLines)
	if inputRows != p.inputRows {
		p.inputRows = inputRows
		p.EnsureInputCursorVisible(inputRows) // keep the caret in the resized box
	}
	inputBoxH := lineHeight * float32(inputRows)
	inputLabelY := footerY - inputBoxH - lineHeight*1.25
	inputBoxY := inputLabelY + lineHeight*0.35

	messagesStart := statusY + lineHeight*1.0
	messagesEnd := inputLabelY - lineHeight*0.6

	// One line of text still clears the input label with 0.4 lines of room.
	// With less, show none rather than draw over it.
	visibleLines := int((messagesEnd - messagesStart) / lineHeight)
	if visibleLines < 1 && messagesEnd-messagesStart >= lineHeight*0.4 {
		visibleLines = 1
	}
	visibleLines = max(visibleLines, 0)

	button := func(n, baseline float32) Button {
		w := min(n*cellWidth, max(contentWidth, 0))
		return Button{contentX + contentWidth - w, baseline - lineHeight*0.75, w, lineHeight}
	}
	return Layout{
		NewChat: button(10, headerY), Send: button(6, footerY),
		PanelX:        panelX,
		PanelY:        panelY,
		PanelWidth:    panelWidth,
		PanelHeight:   panelHeight,
		ContentX:      contentX,
		ContentWidth:  contentWidth,
		LineHeight:    lineHeight,
		HeaderY:       headerY,
		StatusY:       statusY,
		MessagesStart: messagesStart,
		MessagesEnd:   messagesEnd,
		InputLabelY:   inputLabelY,
		InputBoxY:     inputBoxY,
		InputBoxH:     inputBoxH,
		InputLines:    inputRows,
		FooterY:       footerY,
		VisibleLines:  visibleLines,
	}
}

func BuildWrappedLines(messages []Message, maxChars int) []WrappedLine {
	return BuildWrappedLinesWithThinking(messages, maxChars, true, false)
}

// wrapCacheKey fingerprints the inputs of BuildWrappedLinesWithThinking.
// The conversation is append-only and streaming only grows the last message,
// so (first-message pointer, count, last content/thinking lengths) captures
// every change; the pointer changes when the conversation is switched or
// cleared.
type wrapCacheKey struct {
	first        *Message
	count        int
	lastContent  int
	lastThinking int
	maxChars     int
	showThinking bool
	expanded     bool
}

// WrappedForRender returns the wrapped conversation lines, rebuilding only
// when the messages, wrap width, or thinking options changed since the last
// call. Wrapping every message every frame was a per-frame O(conversation)
// cost while the panel was open.
func (p *Panel) WrappedForRender(maxChars int) []WrappedLine {
	key := wrapCacheKey{
		count:        len(p.Messages),
		maxChars:     maxChars,
		showThinking: p.ShowThinking,
		expanded:     p.ThinkingExpanded,
	}
	if n := len(p.Messages); n > 0 {
		key.first = &p.Messages[0]
		key.lastContent = len(p.Messages[n-1].Content)
		key.lastThinking = len(p.Messages[n-1].Thinking)
	}
	if key == p.wrapCache && p.WrappedLines != nil {
		return p.WrappedLines
	}
	p.wrapCache = key
	p.WrapChars = maxChars
	p.WrappedLines = BuildWrappedLinesWithThinking(p.Messages, maxChars, p.ShowThinking, p.ThinkingExpanded)
	return p.WrappedLines
}

// BuildWrappedLinesWithThinking builds wrapped lines with optional thinking content
func BuildWrappedLinesWithThinking(messages []Message, maxChars int, showThinking, expanded bool) []WrappedLine {
	lines := []WrappedLine{}
	for i, message := range messages {
		role := strings.TrimSpace(message.Role)
		prefix := ""
		switch role {
		case "user", "assistant":
			label := "Assistant"
			if role == "user" {
				label = "You"
			}
			lines = append(lines, WrappedLine{Role: role, Text: label, IsRoleLabel: true})
		case "tool":
			prefix = "⚙ "
		case "error":
			prefix = "Error: "
		case "":
			prefix = "AI: "
		default:
			prefix = role + ": "
		}
		indent := strings.Repeat(" ", cells(prefix))

		// Tool activity notes are literal text (commands, URLs, paths) —
		// markdown stripping would mangle them (e.g. eat underscores).
		if role == "tool" {
			for _, wline := range wrapText(message.Content, maxChars, prefix, indent) {
				lines = append(lines, WrappedLine{Role: role, Text: wline})
			}
			if i < len(messages)-1 {
				lines = append(lines, WrappedLine{Role: "", Text: ""})
			}
			continue
		}

		// Render thinking content first if present and enabled
		if showThinking && message.Thinking != "" {
			thinkingLines := buildThinkingLines(message.Thinking, maxChars, expanded)
			lines = append(lines, thinkingLines...)
			if len(thinkingLines) > 0 {
				lines = append(lines, WrappedLine{Role: "", Text: ""})
			}
		}

		// Split content by lines first to handle code blocks
		contentLines := strings.Split(message.Content, "\n")
		inCode := false
		isFirstLine := true

		for _, contentLine := range contentLines {
			trimmed := strings.TrimSpace(contentLine)

			// Toggle code block state
			if strings.HasPrefix(trimmed, "```") {
				inCode = !inCode
				continue // Skip the ``` markers entirely
			}

			linePrefix := indent
			if isFirstLine {
				linePrefix = prefix
				isFirstLine = false
			}

			if inCode {
				// In code block: preserve line as-is (with indent only)
				codeLine := truncateCells(linePrefix+contentLine, maxChars)
				lines = append(lines, WrappedLine{Role: role, Text: codeLine, InCode: true})
				continue
			}

			// Skip empty lines
			if trimmed == "" {
				lines = append(lines, WrappedLine{Role: role, Text: "", InCode: false})
				continue
			}

			// Skip table separators
			if strings.HasPrefix(trimmed, "|--") || strings.HasPrefix(trimmed, "| --") ||
				strings.HasPrefix(trimmed, "|:") || strings.HasPrefix(trimmed, "| :") {
				continue
			}

			// Handle headers
			if strings.HasPrefix(trimmed, "#") {
				level := 0
				for level < len(trimmed) && trimmed[level] == '#' {
					level++
				}
				headerText := strings.TrimSpace(trimmed[level:])
				headerText = stripMarkdownFormatting(headerText)
				if headerText != "" {
					headerPrefix := strings.Repeat("=", min(level, 3)) + " "
					text := truncateCells(linePrefix+headerPrefix+headerText, maxChars)
					lines = append(lines, WrappedLine{Role: role, Text: text, IsHeader: true})
				}
				continue
			}

			// Handle bullet points
			isBullet := false
			bulletPrefix := ""
			text := trimmed
			if strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "+ ") {
				isBullet = true
				bulletPrefix = "• "
				text = strings.TrimSpace(trimmed[2:])
			} else if len(trimmed) > 2 && trimmed[0] >= '0' && trimmed[0] <= '9' {
				// Numbered list
				dotIdx := strings.Index(trimmed, ".")
				if dotIdx > 0 && dotIdx < 4 {
					isBullet = true
					bulletPrefix = trimmed[:dotIdx+1] + " "
					text = strings.TrimSpace(trimmed[dotIdx+1:])
				}
			}

			// Handle table rows - convert to readable format
			if strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|") {
				cells := strings.Split(trimmed, "|")
				var cellTexts []string
				for _, cell := range cells {
					cell = strings.TrimSpace(cell)
					if cell != "" {
						cellTexts = append(cellTexts, stripMarkdownFormatting(cell))
					}
				}
				if len(cellTexts) > 0 {
					text = strings.Join(cellTexts, " | ")
					wrapped := wrapText(text, maxChars, linePrefix, indent)
					for _, wline := range wrapped {
						lines = append(lines, WrappedLine{Role: role, Text: wline, InCode: false})
					}
				}
				continue
			}

			// Strip markdown formatting from regular text
			text = stripMarkdownFormatting(text)

			// Wrap the text
			fullPrefix := linePrefix
			if isBullet {
				fullPrefix = linePrefix + bulletPrefix
			}
			bulletIndent := indent + strings.Repeat(" ", cells(bulletPrefix))

			wrapped := wrapText(text, maxChars, fullPrefix, bulletIndent)
			for _, wline := range wrapped {
				lines = append(lines, WrappedLine{Role: role, Text: wline, IsBullet: isBullet})
			}
		}

		if i < len(messages)-1 {
			lines = append(lines, WrappedLine{Role: "", Text: ""})
		}
	}
	return lines
}

// stripMarkdownFormatting removes markdown formatting from text
func stripMarkdownFormatting(text string) string {
	// Remove bold/italic markers
	text = strings.ReplaceAll(text, "**", "")
	text = strings.ReplaceAll(text, "__", "")
	text = strings.ReplaceAll(text, "*", "")
	text = strings.ReplaceAll(text, "_", "")
	text = strings.ReplaceAll(text, "`", "")

	// Convert links [text](url) to just text
	for {
		start := strings.Index(text, "[")
		if start == -1 {
			break
		}
		end := strings.Index(text[start:], "](")
		if end == -1 {
			break
		}
		end += start
		urlEnd := strings.Index(text[end:], ")")
		if urlEnd == -1 {
			break
		}
		urlEnd += end
		linkText := text[start+1 : end]
		text = text[:start] + linkText + text[urlEnd+1:]
	}

	return strings.TrimSpace(text)
}

func wrapText(text string, maxChars int, prefix, indent string) []string {
	if maxChars <= 0 {
		return []string{prefix + text}
	}
	if prefix == "" && indent == "" && cells(text) <= maxChars {
		return []string{text}
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{strings.TrimRight(prefix, " ")}
	}

	lines := []string{}
	line := prefix
	lineLimit := max(maxChars, 4)

	for _, word := range words {
		if line == "" {
			line = indent
		}
		next := line
		if next != "" && !strings.HasSuffix(next, " ") {
			next += " "
		}
		next += word

		if cells(next) <= lineLimit {
			line = next
			continue
		}

		if strings.TrimSpace(line) != "" {
			lines = append(lines, strings.TrimRight(line, " "))
			line = indent + word
			continue
		}

		// A single word wider than the line: hard-chop it by cells.
		rs := []rune(word)
		budget := max(lineLimit-cells(indent), 1)
		for len(rs) > 0 {
			if cells(string(rs)) <= budget {
				lines = append(lines, indent+string(rs))
				break
			}
			n := max(fitRunes(rs, budget), 1)
			lines = append(lines, indent+string(rs[:n]))
			rs = rs[n:]
		}
		line = ""
	}

	if strings.TrimSpace(line) != "" {
		lines = append(lines, strings.TrimRight(line, " "))
	}
	return lines
}

// buildThinkingLines formats thinking content for display
func buildThinkingLines(thinking string, maxChars int, expanded bool) []WrappedLine {
	var lines []WrappedLine

	if thinking == "" {
		return lines
	}

	// Count thinking lines for summary
	thinkingContentLines := strings.Split(thinking, "\n")
	lineCount := 0
	for _, l := range thinkingContentLines {
		if strings.TrimSpace(l) != "" {
			lineCount++
		}
	}

	if !expanded {
		// Collapsed view - just show a summary line
		summary := "💭 Thinking"
		if lineCount > 0 {
			summary = fmt.Sprintf("💭 Thinking (%d lines) [Ctrl+T to expand]", lineCount)
		}
		lines = append(lines, WrappedLine{
			Role:       "thinking",
			Text:       summary,
			IsThinking: true,
			IsHeader:   true,
		})
		return lines
	}

	// Expanded view - show header and content
	lines = append(lines, WrappedLine{
		Role:       "thinking",
		Text:       "💭 Thinking [Ctrl+T to collapse]",
		IsThinking: true,
		IsHeader:   true,
	})
	lines = append(lines, WrappedLine{
		Role:       "thinking",
		Text:       strings.Repeat("─", min(maxChars-4, 40)),
		IsThinking: true,
	})

	// Process thinking content
	thinkingPrefix := "  "
	thinkingIndent := "  "

	for _, contentLine := range thinkingContentLines {
		trimmed := strings.TrimSpace(contentLine)
		if trimmed == "" {
			lines = append(lines, WrappedLine{Role: "thinking", Text: "", IsThinking: true})
			continue
		}

		// Strip any markdown formatting
		text := stripMarkdownFormatting(trimmed)

		// Wrap the text
		wrapped := wrapText(text, maxChars-4, thinkingPrefix, thinkingIndent)
		for _, wline := range wrapped {
			lines = append(lines, WrappedLine{
				Role:       "thinking",
				Text:       wline,
				IsThinking: true,
			})
		}
	}

	// Add closing line
	lines = append(lines, WrappedLine{
		Role:       "thinking",
		Text:       strings.Repeat("─", min(maxChars-4, 40)),
		IsThinking: true,
	})

	return lines
}

// HasThinkingContent returns true if any message has thinking content
func HasThinkingContent(messages []Message) bool {
	for _, m := range messages {
		if m.Thinking != "" {
			return true
		}
	}
	return false
}
