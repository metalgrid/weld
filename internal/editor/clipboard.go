package editor

import (
	"strings"
	"unicode/utf8"
)

// Clipboard reads and writes text through a platform clipboard.
type Clipboard interface {
	ReadClipboard() (string, error)
	WriteClipboard(string) error
}

// ClipboardLimit is the largest clipboard payload accepted in bytes.
const ClipboardLimit = 1 << 20

// ClipboardShortcut identifies chords reserved by an active editor.
// The editor also consumes repeats, but only the first press transfers text.
func (m Modifiers) ClipboardShortcut(key string) bool {
	if !m.Ctrl || m.Shift || m.Other {
		return false
	}
	switch key {
	case "c", "C", "x", "X", "v", "V":
		return true
	}
	return false
}

// PasteLine returns the first line of a valid clipboard payload after removing
// C0 controls and DEL as committed text input does. An invalid payload yields
// an empty string.
func PasteLine(text string) string {
	if !validClipboardText(text) {
		return ""
	}

	end := strings.IndexFunc(text, func(r rune) bool {
		switch r {
		case '\r', '\n', '\u0085', '\u2028', '\u2029':
			return true
		default:
			return false
		}
	})
	if end >= 0 {
		// A whole-value replacement can retain this string in the editor.
		// Do not retain the discarded clipboard lines with it.
		text = strings.Clone(text[:end])
	}

	return FilterCommittedControls(text)
}

// CanCopy reports whether text is a nonempty, valid clipboard payload.
func CanCopy(text string) bool {
	return text != "" && validClipboardText(text)
}

func validClipboardText(text string) bool {
	return len(text) <= ClipboardLimit && utf8.ValidString(text) && !strings.ContainsRune(text, '\x00')
}

// FilterCommittedControls removes ASCII controls but preserves malformed bytes.
func FilterCommittedControls(text string) string {
	var filtered strings.Builder
	start := 0
	for i, r := range text {
		if r < 32 || r == 127 {
			filtered.WriteString(text[start:i])
			start = i + 1
		}
	}
	if start == 0 {
		return text
	}
	filtered.WriteString(text[start:])
	return filtered.String()
}
