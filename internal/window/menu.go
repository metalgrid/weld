package window

import (
	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/overlay"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/shortcut"
	"github.com/metalgrid/weld/ui"
)

func (w *window) isContextPress(event ui.Event, r sdl3.EventResult) bool {
	return event.Type == ui.EventPointerDown && r.PointerButton.Button == uint8(sdl.ButtonRight) && overlay.HasContext(w.layers.host)
}

// Only a hit-tested anchor can consume a secondary press. Painted bounds
// alone cannot distinguish overlapping siblings.
func (w *window) contextPress(event ui.Event, r sdl3.EventResult) *editor.ContextPress {
	host := w.layers.host
	if !w.isContextPress(event, r) {
		return nil
	}
	revision := w.layerRevision()
	press := &editor.ContextPress{Open: func(anchor string) bool {
		if !w.mailbox.Claim() || revision != w.layerRevision() {
			return true
		}
		start, ok := w.input.ids[ui.ID(anchor)]
		if !ok {
			return false
		}
		return overlay.OpenContext(host, event.Pointer.X, event.Pointer.Y, true, func(id string) int {
			i, found := w.input.ids[ui.ID(id)]
			if found && i >= start && i < w.input.nodes[start].end && w.targetEligible(ui.ID(id)) {
				return i - start
			}
			return -1
		})
	}}
	editor.SetContextPress(&w.router, press)
	return press
}

type contextKeys struct{ menu, application, f10 bool }

func (k *contextKeys) key(key ui.Key) *bool {
	switch key {
	case "Menu":
		return &k.menu
	case "Application":
		return &k.application
	case "F10":
		return &k.f10
	}
	return nil
}

func (k *contextKeys) consume(event ui.Event, repeat bool) bool {
	if event.Type != ui.EventKeyDown && event.Type != ui.EventKeyUp {
		return false
	}
	held := k.key(event.Key)
	if held == nil || !*held {
		return false
	}
	if event.Type == ui.EventKeyDown && repeat {
		return true
	}
	*held = false
	return event.Type == ui.EventKeyUp
}

func (w *window) contextKey(event ui.Event, r sdl3.EventResult, chord shortcut.Chord) (bool, error) {
	host := w.layers.host
	if event.Type != ui.EventKeyDown || r.Repeat || w.preeditOwner != "" || !overlay.HasContext(host) {
		return false, nil
	}
	held := w.heldContext.key(event.Key)
	if held == nil {
		return false, nil
	}
	mods := r.Modifiers &^ (sdl.KeymodCaps | sdl.KeymodNum | sdl.KeymodScroll)
	if event.Key == "F10" {
		if mods&sdl.KeymodShift == 0 || mods&^sdl.KeymodShift != 0 {
			return false, nil
		}
	} else if mods != 0 {
		return false, nil
	}
	focus := w.router.Focused()
	// Preserve a focused command, including a disabled one, before the
	// anchor gesture. Normal shortcut dispatch rechecks its ownership.
	if focus != "" && chord != (shortcut.Chord{}) {
		if scope := w.focusedCommands(focus); scope != nil {
			if _, bound := scope.Lookup(chord); bound {
				return false, nil
			}
		}
	}
	// Tab may have completed layout without painting any anchors.
	before := w.layerRevision()
	size, err := w.frameSize()
	if err != nil || size == (ui.Size{}) || !w.mailbox.Claim() {
		return true, err
	}
	if _, _, _, err = w.prepareFrame(size, false); err != nil || before != w.layerRevision() || !w.mailbox.Claim() || focus != w.router.Focused() {
		return true, err
	}
	focused, ok := w.input.ids[focus]
	if !ok {
		return false, nil
	}
	opened := overlay.OpenContext(host, 0, 0, false, func(id string) int {
		i, ok := w.input.ids[ui.ID(id)]
		if !ok || !w.targetEligible(ui.ID(id)) || focused < i || focused >= w.input.nodes[i].end {
			return -1
		}
		return i
	})
	if !opened {
		return false, nil
	}
	*held = true
	return true, w.reconcileInput()
}
