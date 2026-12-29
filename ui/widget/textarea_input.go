package widget

import (
	"strings"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/ime"
	"github.com/metalgrid/weld/ui"
)

// HandleEvent applies edits to the document and keeps IME preedit separate.
func (a *TextArea) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != a.id {
		return false
	}
	if a.cancelStaleComposition() && (event.Type == ui.EventTextInput || event.Type == ui.EventTextEditing) {
		return true
	}
	if event.Type == ui.EventKeyDown {
		keys := editor.Keys(context)
		if keys.ClipboardShortcut(string(event.Key)) {
			a.areaClipboard(context, event.Key, keys)
			return true
		}
	}
	if event.Type == ui.EventPointerCancel {
		wasSelecting := a.selecting
		a.selecting = false
		return wasSelecting
	}
	if a.state == nil || context.IsDisabled(a) {
		a.selecting = false
		return false
	}
	switch event.Type {
	case ui.EventPointerDown:
		a.selecting = false
		if context != nil {
			_ = context.Focus(a.id)
		}
		if !a.focused || a.state == nil || context.IsDisabled(a) {
			return false
		}
		if a.preedit.text == "" && a.areaSelectAt(event.Pointer, editor.Keys(context).Shift) {
			a.selecting = true
			a.lastPointer = event.Pointer
			if capture := editor.Capture(context); capture != nil {
				capture.Current = func() bool { return a.selecting }
			}
		}
		return true
	case ui.EventPointerMove, ui.EventPointerUp:
		if !a.focused || !a.selecting {
			return false
		}
		// Revealing the caret can move the text under a stationary mouse.
		if event.Pointer != a.lastPointer {
			a.areaSelectAt(event.Pointer, true)
			a.lastPointer = event.Pointer
		}
		if event.Type == ui.EventPointerUp {
			a.selecting = false
		}
		return true
	case ui.EventMouseWheel:
		if a.wheel(event) {
			a.vertical = false
			return true
		}
		return false
	}
	if !a.focused {
		return false
	}
	switch event.Type {
	case ui.EventTextEditing:
		var edit preedit
		if event.Text != "" {
			a.selecting = false
			edit = preedit{text: event.Text, start: event.EditStart, length: event.EditLength}
		}
		a.setAreaPreedit(edit)
		return true
	case ui.EventTextInput:
		a.selecting = false
		a.setAreaPreedit(preedit{})
		if text := areaInputText(event.Text); text != "" {
			a.areaReplaceSelection(text)
		}
		return true
	case ui.EventKeyDown:
		return a.areaEditKey(context, event.Key, editor.Keys(context))
	}
	return false
}

func (a *TextArea) staleComposition() bool {
	return a.preedit.text != "" && (a.compositionReset != a.state.reset || a.compositionRevision != a.state.value.valueRevision || a.compositionSelection != a.state.value.selectionRevision)
}
func (a *TextArea) cancelStaleComposition() bool {
	if !a.staleComposition() {
		return false
	}
	a.setAreaPreedit(preedit{})
	return true
}

func (a *TextArea) setAreaPreedit(edit preedit) {
	a.compositionReset = a.state.reset
	a.compositionRevision = a.state.value.valueRevision
	a.compositionSelection = a.state.value.selectionRevision
	if a.preedit != edit {
		a.preedit = edit
		a.vertical = false
		a.resetCaret()
	}
}

func (a *TextArea) areaSelectAt(point ui.Point, extend bool) bool {
	offset := a.hit(point)
	if offset < 0 {
		return false
	}
	a.state.value.moveCaret(offset, extend)
	a.vertical = false
	a.resetCaret()
	return true
}

func (a *TextArea) areaEditKey(context *ui.EventContext, key ui.Key, keys editor.Modifiers) bool {
	composing := a.preedit.text != ""
	if key == "Escape" && composing {
		a.setAreaPreedit(preedit{})
		if context != nil {
			ime.Cancel(context, string(a.id))
		}
		return true
	}
	switch key {
	case "Home", "End":
		if !composing && keys.Other {
			return false
		}
	case "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "PageUp", "PageDown", "Backspace", "Delete", "Enter":
		if !composing && (keys.Ctrl || keys.Other) {
			return false
		}
	case "a", "A", "y", "Y":
		if !keys.Ctrl || keys.Shift || keys.Other {
			return false
		}
	case "z", "Z":
		if !keys.Ctrl || keys.Other {
			return false
		}
	default:
		// Tab is traversal, not document input.
		return false
	}
	if composing {
		// The IME owns navigation and edits until it commits or cancels.
		return true
	}

	a.selecting = false
	if key == "ArrowUp" || key == "ArrowDown" || key == "PageUp" || key == "PageDown" {
		direction := 1
		if key == "ArrowUp" || key == "PageUp" {
			direction = -1
		}
		a.moveVertical(direction, key == "PageUp" || key == "PageDown", keys.Shift)
		return true
	}
	a.vertical = false
	if (key == "Home" || key == "End") && !keys.Ctrl {
		a.moveEdge(key == "End", keys.Shift)
		return true
	}

	// Reset before an edit: its change callback may route more events.
	a.resetCaret()
	value := &a.state.value
	switch key {
	case "ArrowLeft":
		value.moveLeft(keys.Shift)
	case "ArrowRight":
		value.moveRight(keys.Shift)
	case "Home":
		value.moveHome(keys.Shift)
	case "End":
		value.moveEnd(keys.Shift)
	case "a", "A":
		value.selectAll()
	case "z", "Z":
		if keys.Shift {
			a.state.Redo()
		} else {
			a.state.Undo()
		}
	case "y", "Y":
		a.state.Redo()
	case "Enter":
		anchor, active := value.Selection()
		a.state.replace(min(anchor, active), max(anchor, active), "\n")
	case "Backspace", "Delete":
		anchor, active := value.Selection()
		start, end := min(anchor, active), max(anchor, active)
		if start == end {
			if key == "Backspace" {
				start = value.graphemeBefore(start)
			} else {
				end = value.graphemeAfter(end)
			}
		}
		a.state.replace(start, end, "")
	}
	return true
}

func (a *TextArea) areaReplaceSelection(insert string) {
	a.selecting = false
	a.vertical = false
	a.resetCaret()
	anchor, active := a.state.Selection()
	a.state.replace(min(anchor, active), max(anchor, active), insert)
}

func (a *TextArea) areaClipboard(context *ui.EventContext, key ui.Key, keys editor.Modifiers) {
	state := a.state
	ready := func() bool { return a.focused && a.preedit.text == "" && !context.IsDisabled(a) }
	if state == nil || keys.Repeat || keys.Clipboard == nil || keys.Current == nil || !ready() {
		return
	}
	snapshot, caretRevision, reset := state.value, a.caretRevision, state.reset
	current := func() bool {
		// Both the owner check and the transfer can dispatch more events.
		return keys.Current(string(a.id)) && a.state == state && state.value == snapshot && state.reset == reset &&
			a.caretRevision == caretRevision && ready()
	}
	if key == "v" || key == "V" {
		if !current() {
			return
		}
		text, err := keys.Clipboard.ReadClipboard()
		if !current() || err != nil || !editor.CanCopy(text) {
			return
		}
		if insert := areaInputText(text); insert != "" {
			a.areaReplaceSelection(insert)
		}
		return
	}

	start, end := min(snapshot.anchor, snapshot.active), max(snapshot.anchor, snapshot.active)
	text := snapshot.text[start:end]
	if !editor.CanCopy(text) || !current() {
		return
	}
	err := keys.Clipboard.WriteClipboard(text)
	if !current() || err != nil || key == "c" || key == "C" {
		return
	}
	a.areaReplaceSelection("")
}

// areaInputText normalizes line breaks before filtering ASCII controls, so
// carriage returns are retained as line breaks rather than discarded.
func areaInputText(text string) string {
	text = normalizeDocument(text)
	control := func(r rune) bool { return r < ' ' && r != '\n' && r != '\t' || r == 0x7f }
	if strings.IndexFunc(text, control) < 0 {
		return text
	}
	return strings.Map(func(r rune) rune {
		if control(r) {
			return -1
		}
		return r
	}, text)
}
