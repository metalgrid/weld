package widget

import (
	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/ui"
)

func clipboardShortcut(key ui.Key, keys editor.Modifiers) bool {
	if !keys.Ctrl || keys.Shift || keys.Other {
		return false
	}
	switch key {
	case "c", "C", "x", "X", "v", "V":
		return true
	}
	return false
}

func (b *textBox) editClipboard(key ui.Key, keys editor.Modifiers, owner ui.ID, ready func() bool) {
	state := b.state
	if keys.Repeat || keys.Clipboard == nil || keys.Current == nil || state == nil || !ready() {
		return
	}
	paste := key == "v" || key == "V"
	if !paste && (b.mask || state.anchor == state.active) {
		return
	}
	snapshot, caretRevision := *state, b.caretRevision
	current := func() bool {
		// Owner and clipboard callbacks can reenter dispatch. Use the same
		// editor, text and range after each callback, not a new edit target.
		return keys.Current(string(owner)) && b.state == state && *state == snapshot &&
			b.caretRevision == caretRevision && ready()
	}

	var replacement string
	if paste {
		if !current() {
			return
		}
		text, err := keys.Clipboard.ReadClipboard()
		if !current() || err != nil {
			return
		}
		replacement = editor.PasteLine(text)
		if replacement == "" {
			return
		}
	} else {
		low, high := min(snapshot.anchor, snapshot.active), max(snapshot.anchor, snapshot.active)
		text := snapshot.text[low:high]
		if !editor.CanCopy(text) || !current() {
			return
		}
		err := keys.Clipboard.WriteClipboard(text)
		if !current() || err != nil || key == "c" || key == "C" {
			return
		}
	}

	b.selecting = false
	if state.replaceSelection(replacement) {
		b.notify()
	}
}
