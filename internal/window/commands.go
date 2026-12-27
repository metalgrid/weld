package window

import (
	"github.com/metalgrid/weld/internal/shortcut"
	"github.com/metalgrid/weld/ui"
)

// ShortcutRegistry returns the application scope only while RunApp accepts work.
// A public shortcut set keeps the handle, never the registry or its callbacks.
func (app *Application) ShortcutRegistry() *shortcut.Registry {
	if a := app.active.Load(); a != nil && a.running() {
		return &a.commands
	}
	return nil
}

// ShortcutRegistry claims one operation. An empty ID selects the window.
// Registration can precede the tree, so only dispatch checks focus eligibility.
func (h *Handle) ShortcutRegistry(id ui.ID, create bool) *shortcut.Registry {
	core := h.claimCommandCore()
	if core == nil {
		return nil
	}
	if id == "" {
		return &core.commands
	}
	return core.focusedCommands(id, create)
}

func (w *window) focusedCommands(id ui.ID, create bool) *shortcut.Registry {
	if id == "" {
		return nil
	}
	if !create {
		w.scopeMu.RLock()
		defer w.scopeMu.RUnlock()
		return w.scopes[id]
	}
	w.scopeMu.Lock()
	defer w.scopeMu.Unlock()
	if w.scopes == nil {
		w.scopes = make(map[ui.ID]*shortcut.Registry)
	}
	if w.scopes[id] == nil {
		w.scopes[id] = new(shortcut.Registry)
	}
	return w.scopes[id]
}

// AcceptsCommandRegistration distinguishes an absent scope from a closed window.
func (h *Handle) AcceptsCommandRegistration() bool { return h.claimCommandCore() != nil }

func (h *Handle) claimCommandCore() *window {
	if core := h.core.Load(); core != nil && core.mailbox.Claim() {
		return core
	}
	return nil
}
