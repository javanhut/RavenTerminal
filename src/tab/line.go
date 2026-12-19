package tab

// LineTracker follows the line being typed in one pane, so the app can
// recognize its own commands. It only sees typed characters, so any other edit
// (history recall, reverse search, completion, cursor movement, paste) makes
// the shell's real line unknown. An unknown line reads as empty until it is
// submitted or cancelled: intercepting on a guess would erase a command the
// user meant to run. Main-thread only.
type LineTracker struct {
	text    []rune
	unknown bool
}

// AddChar records a typed character.
func (l *LineTracker) AddChar(c rune) { l.text = append(l.text, c) }

// TrackKey records the effect of a non-character key sent to the shell.
func (l *LineTracker) TrackKey(data []byte) {
	if len(data) == 1 {
		switch data[0] {
		case 0x7f: // Backspace
			l.text = l.text[:max(len(l.text)-1, 0)]
			return
		case 0x03: // Ctrl+C
			l.Clear()
			return
		case 0x15: // Ctrl+U clears a typed line, but only up to a moved cursor.
			l.text = l.text[:0]
			return
		case 0x0c, 0x1a: // Ctrl+L and Ctrl+Z leave the line's text alone.
			return
		}
	}
	l.Invalidate()
}

// Invalidate marks the line unknown until the next Clear.
func (l *LineTracker) Invalidate() { l.unknown = true }

// Clear starts a new line.
func (l *LineTracker) Clear() { *l = LineTracker{} }

// Text returns the line, or "" when it is unknown.
func (l *LineTracker) Text() string {
	if l.unknown {
		return ""
	}
	return string(l.text)
}
