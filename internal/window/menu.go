package window

import (
	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/overlay"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
)

func (w *window) contextGesture(event ui.Event, r sdl3.EventResult) (bool, error) {
	host := w.layers.host
	if !overlay.HasContext(host) {
		return false, nil
	}
	pointer := event.Type == ui.EventPointerDown && r.PointerButton.Button == uint8(sdl.ButtonRight)
	if !pointer {
		if event.Type != ui.EventKeyDown || r.Repeat || w.preeditOwner != "" {
			return false, nil
		}
		mods := r.Modifiers &^ (sdl.KeymodCaps | sdl.KeymodNum | sdl.KeymodScroll)
		switch event.Key {
		case "Application", "Menu":
			if mods != 0 {
				return false, nil
			}
		case "F10":
			if mods&sdl.KeymodShift == 0 || mods&^sdl.KeymodShift != 0 {
				return false, nil
			}
		default:
			return false, nil
		}
	}
	// The first click can precede presentation. Positional layout alone
	// does not project the clipped anchor into window coordinates.
	if w.layoutDirty || pointer {
		size, err := w.frameSize()
		if err != nil || size == (ui.Size{}) {
			return true, err
		}
		before := w.layerRevision()
		if _, _, _, err = w.prepareFrame(size, false); err != nil || before != w.layerRevision() {
			return true, err
		}
	}
	focused, hasFocus := w.input.ids[w.router.Focused()]
	opened := overlay.OpenContext(host, event.Pointer.X, event.Pointer.Y, pointer, func(id string) int {
		i, ok := w.input.ids[ui.ID(id)]
		if !ok || !w.targetEligible(ui.ID(id)) {
			return -1
		}
		if !pointer && (!hasFocus || focused < i || focused >= w.input.nodes[i].end) {
			return -1
		}
		return i
	})
	if !opened {
		return false, nil
	}
	return true, w.reconcileInput()
}
