package window

import (
	"fmt"
	"slices"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/mount"
	"github.com/metalgrid/weld/ui"
)

// replaceRoot validates the full candidate, including hidden branches, before
// touching the live tree. Discovery can call application code that closes us.
func (w *window) replaceRoot(root ui.Element) error {
	var router ui.Router
	tree := inputTree{ids: make(map[ui.ID]int)}
	if err := tree.discover(&router, root, 0); err != nil {
		return fmt.Errorf("window: replace root: %w", err)
	}
	if err := w.validateOverlayOwner(root); err != nil {
		return err
	}
	if !w.mailbox.Claim() {
		return mailbox.ErrClosed
	}

	w.cancelDrag()
	w.freezeImages()
	retired := mount.Replace(&w.router, &router)
	w.pointerDown = false
	w.root, w.input = root, tree
	w.mountOverlays(root)
	// Bind the method to the installed tree, not the staging copy.
	w.input.yield = w.input.visit
	w.revealedFocus = 0
	w.scopeMu.Lock()
	for _, id := range retired {
		delete(w.scopes, id)
	}
	w.scopeMu.Unlock()
	w.invalidate()
	if err := w.retireTreeAccessibility(); err != nil {
		return err
	}
	// A custom editor can keep logical focus while another element owns
	// the SDL session. Do not let a reused ID keep that session alive.
	if slices.Contains(retired, w.caretOwner) || slices.Contains(retired, w.preeditOwner) {
		if w.preeditHandled && w.router.Focused() != "" {
			if err := w.route(ui.Event{Type: ui.EventTextEditing, EditStart: -1, EditLength: -1}); err != nil {
				return err
			}
		}
		if err := w.setTextInput(ui.TextInputIntent{}); err != nil {
			return err
		}
	}
	return w.syncTextInput()
}
