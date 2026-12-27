package window

import (
	"github.com/metalgrid/weld/internal/mailbox"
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

// ShortcutRegistry looks up a scope without creating it. An empty ID selects the window.
func (h *Handle) ShortcutRegistry(id ui.ID) *shortcut.Registry {
	core := h.claimCommandCore()
	if core == nil {
		return nil
	}
	if id == "" {
		return &core.commands
	}
	return core.focusedCommands(id, false)
}

// MutateShortcuts claims one operation, with an empty ID selecting the window.
// A focused ID need not be mounted. The mutation may only validate input and
// operate on the registry; it must not retain the pointer or call user code.
// If create is false and the focused scope is absent, mutate receives nil.
func (h *Handle) MutateShortcuts(id ui.ID, create bool, mutate func(*shortcut.Registry) error) error {
	core := h.claimCommandCore()
	if core == nil {
		return mailbox.ErrClosed
	}
	if id == "" {
		return mutate(&core.commands)
	}

	// Serialize mutation with publication and removal so another mutation
	// cannot add commands to a registry we are detaching.
	core.scopeMu.Lock()
	defer core.scopeMu.Unlock()
	r := core.scopes[id]
	if r == nil {
		if !create {
			return mutate(nil)
		}
		r = new(shortcut.Registry)
	}
	err := mutate(r)
	if r.Empty() {
		delete(core.scopes, id)
	} else if core.scopes[id] == nil {
		core.setFocusedCommandsLocked(id, r)
	}
	return err
}

// focusedCommands serves dispatch lookups and direct registry setup in tests.
// Live mutations must use MutateShortcuts to coordinate with scope removal.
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
	if w.scopes[id] == nil {
		w.setFocusedCommandsLocked(id, new(shortcut.Registry))
	}
	return w.scopes[id]
}

func (w *window) setFocusedCommandsLocked(id ui.ID, r *shortcut.Registry) {
	if w.scopes == nil {
		w.scopes = make(map[ui.ID]*shortcut.Registry)
	}
	w.scopes[id] = r
}

// AcceptsCommandRegistration reports whether the window can claim an operation.
func (h *Handle) AcceptsCommandRegistration() bool { return h.claimCommandCore() != nil }

func (h *Handle) claimCommandCore() *window {
	if core := h.core.Load(); core != nil && core.mailbox.Claim() {
		return core
	}
	return nil
}
