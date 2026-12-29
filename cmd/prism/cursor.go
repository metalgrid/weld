package main

import (
	"cmp"

	"github.com/metalgrid/weld/internal/pointer"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
)

func boundCursor(binding presentation.Binding) ui.Cursor {
	keyword, _ := binding.Slots(presentation.Host).Alignment("cursor")
	return pointer.Keyword(keyword)
}

func (g *gallery) CursorAt(point ui.Point) ui.Cursor {
	h := g.hitAt(point)
	local := ui.Point{X: point.X - h.rect.X, Y: point.Y - h.rect.Y}
	target := h.target
	fallback := ui.CursorPointer
	if ed := g.editors[h.id]; ed != nil {
		target, fallback = ed.box, ui.CursorText
	}
	if target != nil && (*ui.EventContext)(nil).IsDisabled(target) {
		return ui.CursorDefault
	}
	if h.cursor != ui.CursorAuto {
		return h.cursor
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
