package main

import (
	"cmp"

	"github.com/metalgrid/weld/internal/pointer"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
)

type hitCursors struct{ hover, active ui.Cursor }

// Resolve both states from the painted frame. A stationary mouse can hit
// a different control after scrolling, without changing paint hover first.
func (v *galleryView) hitCursors(id ui.ID, class string, base visualState) hitCursors {
	state := v.state(id, base)&^pressed | hovered
	keyword, _ := v.binding(class, state).Slots(presentation.Host).Alignment("cursor")
	active, _ := v.binding(class, state|pressed).Slots(presentation.Host).Alignment("cursor")
	return hitCursors{pointer.Keyword(keyword), pointer.Keyword(active)}
}

func (g *gallery) CursorAt(point ui.Point) ui.Cursor {
	if g.press != "" && (g.press == level || g.editors[g.press] != nil) {
		return g.pressCursor
	}
	return g.hitCursor(g.hitAt(point), point)
}

func (g *gallery) hitCursor(h hit, point ui.Point) ui.Cursor {
	local := ui.Point{X: point.X - h.rect.X, Y: point.Y - h.rect.Y}
	target := h.target
	fallback := ui.CursorPointer
	if ed := g.editors[h.id]; ed != nil {
		target, fallback = ed.box, ui.CursorText
	}
	if target != nil && (*ui.EventContext)(nil).IsDisabled(target) {
		return ui.CursorDefault
	}
	cursor := h.cursors.hover
	if h.id == g.press {
		cursor = h.cursors.active
	}
	if cursor != ui.CursorAuto {
		return cursor
	}
	if provider, ok := target.(ui.CursorProvider); ok {
		return cmp.Or(provider.CursorAt(local), ui.CursorDefault)
	}
	if target != nil || h.activate != nil {
		return fallback
	}
	return ui.CursorDefault
}

func (p *prism) syncCursor(result sdl3.EventResult) {
	platform, ok := p.platform.(interface {
		MousePosition() (ui.Point, bool)
		SetCursor(ui.Cursor)
	})
	if !ok {
		return
	}
	if result.MouseLeft || result.CancelPointer || result.FocusLost || p.viewport == (ui.Size{}) {
		platform.SetCursor(ui.CursorDefault)
		return
	}

	point := result.Event.Pointer
	switch result.Event.Type {
	case ui.EventPointerMove, ui.EventPointerDown, ui.EventPointerUp, ui.EventMouseWheel:
	default:
		// Mouse enter and layout changes have no pointer event coordinates.
		point, ok = platform.MousePosition()
		if !ok {
			return
		}
	}
	cursor := ui.CursorDefault
	if (ui.Rect{Width: p.viewport.Width, Height: p.viewport.Height}).Contains(point) {
		cursor = p.gallery.CursorAt(point)
	}
	platform.SetCursor(cursor)
}
