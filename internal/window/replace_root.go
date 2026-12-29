package window

import (
	"fmt"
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
	if !w.mailbox.Claim() {
		return mailbox.ErrClosed
	}

	retired := mount.Replace(&w.router, &router)
	w.pointerDown = false
	w.root, w.input = root, tree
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
	return w.syncTextInput()
}
