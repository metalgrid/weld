package window

import (
	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/shortcut"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

// parent walks backward over nodes whose preorder spans do not contain index.
// Repeated calls along one path examine each preceding node at most once.
func (t *inputTree) parent(index int) int {
	for i := index - 1; i >= 0; i-- {
		if index < t.nodes[i].end {
			return i
		}
	}
	return -1
}

func (w *window) revealFocus() {
	revision := editor.Revision(&w.router)
	if revision == w.revealedFocus {
		return
	}
	// A later layout (including one caused by wheel scrolling) must not
	// scroll back to the same continuously focused element.
	w.revealedFocus = revision
	// Pointer focus during a captured gesture must not move its ancestors.
	if editor.CapturedCursor(&w.router) != 0 {
		return
	}
	focused := w.router.Focused()
	child, found := w.input.ids[focused]
	if !found || !w.targetEligible(focused) {
		return
	}
	var target ui.Rect
	for parent := w.input.parent(child); parent >= 0; parent = w.input.parent(child) {
		node := &w.input.nodes[parent]
		if !w.targetEligible(node.id) {
			return
		}
		target = viewport.Reveal(node.children, string(w.input.nodes[child].id), target)
		child = parent
	}
}

func (w *window) viewportKey(event ui.Event, focused ui.ID, keys editor.Modifiers) bool {
	if event.Type != ui.EventKeyDown || focused == "" || w.frameHidden || keys.Shift || keys.Ctrl || keys.Other {
		return false
	}
	switch event.Key {
	case "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "PageUp", "PageDown", "Home", "End":
	default:
		return false
	}
	index, found := w.input.ids[focused]
	if !found || !w.targetEligible(focused) {
		return false
	}
	if p, ok := w.platform.(interface{ KeyboardFocused() bool }); ok && !p.KeyboardFocused() {
		return false
	}
	// Keep an exact focused binding (even a disabled one) ahead of
	// ancestor navigation. Window and application shortcuts can still run
	// when no ancestor consumes the key.
	if control := w.focusedCommands(focused); control != nil {
		if _, bound := control.Lookup(shortcut.FromKey(event.Key, 0)); bound {
			return false
		}
	}
	revision := editor.Revision(&w.router)
	for parent := w.input.parent(index); parent >= 0; parent = w.input.parent(parent) {
		node := &w.input.nodes[parent]
		if !w.targetEligible(node.id) || !w.mailbox.Claim() {
			break
		}
		if viewport.Key[ui.Rect](node.children, string(event.Key)) {
			return true
		}
		if editor.Revision(&w.router) != revision {
			break
		}
	}
	return false
}
