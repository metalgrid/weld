package window

import (
	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/shortcut"
)

func (h *Handle) BindShortcut(chord string, execute func(), override bool) error {
	if core := h.claimCommandCore(); core != nil {
		return core.commands.Bind(chord, execute, override)
	}
	return mailbox.ErrClosed
}

func (h *Handle) RegisterCommand(command shortcut.Command, override bool) error {
	if core := h.claimCommandCore(); core != nil {
		return core.commands.Register(command, override)
	}
	return mailbox.ErrClosed
}

// AcceptsCommandRegistration checks liveness when public option validation fails
// before a registration can be attempted. It does not reserve a later claim.
func (h *Handle) AcceptsCommandRegistration() bool { return h.claimCommandCore() != nil }

func (h *Handle) claimCommandCore() *window {
	if core := h.core.Load(); core != nil && core.mailbox.Claim() {
		return core
	}
	return nil
}
