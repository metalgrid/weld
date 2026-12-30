package window

import (
	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/pointer"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
)

// Recheck the stationary mouse after presentation without synthesizing input.
// A cursor update never makes a frame dirty or moves keyboard focus.
func (w *window) syncCursor(result sdl3.EventResult) {
	p, ok := w.platform.(interface {
		MousePosition() (ui.Point, bool)
		SetCursor(ui.Cursor)
	})
	if !ok {
		return
	}
	if result.MouseLeft || result.CancelPointer || w.frameHidden {
		p.SetCursor(ui.CursorDefault)
		return
	}
	if g := w.gesture; g != nil && g.started {
		if g.target.hooks == nil {
			p.SetCursor(ui.CursorNotAllowed)
		} else {
			p.SetCursor(ui.CursorGrabbing)
		}
		return
	}
	if c := editor.CapturedCursor(&w.router); c != 0 {
		p.SetCursor(ui.Cursor(c))
		return
	}
	point := result.Event.Pointer
	switch result.Event.Type {
	case ui.EventPointerMove, ui.EventPointerDown, ui.EventPointerUp, ui.EventMouseWheel:
	default:
		point, ok = p.MousePosition()
		if !ok {
			return
		}
	}
	shape := ui.CursorDefault
	if (ui.Rect{Width: w.viewport.Width, Height: w.viewport.Height}).Contains(point) && w.targetEligible(w.root.ID()) && !w.router.Disabled(w.root.ID()) {
		shape = pointer.CursorAt(w.root, point)
	}
	p.SetCursor(shape)
}
