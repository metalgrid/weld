package main

import (
	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
)

func (d *demo) syncCursor(result sdl3.EventResult) {
	platform, ok := d.platform.(interface {
		MousePosition() (ui.Point, bool)
		SetCursor(ui.Cursor)
	})
	if !ok {
		return
	}
	if result.MouseLeft || result.CancelPointer || result.FocusLost || d.viewport == (ui.Size{}) {
		platform.SetCursor(ui.CursorDefault)
		return
	}

	if shape := editor.CapturedCursor(&d.router); shape != 0 {
		platform.SetCursor(ui.Cursor(shape))
		return
	}
	point := result.Event.Pointer
	switch result.Event.Type {
	case ui.EventPointerMove, ui.EventPointerDown, ui.EventPointerUp:
	default:
		// Mouse enter and layout changes have no pointer event coordinates.
		point, ok = platform.MousePosition()
		if !ok {
			return
		}
	}
	cursor := ui.CursorDefault
	if (ui.Rect{Width: d.viewport.Width, Height: d.viewport.Height}).Contains(point) {
		if provider, ok := d.content.(ui.CursorProvider); ok {
			if shape := provider.CursorAt(point); shape != ui.CursorAuto {
				cursor = shape
			}
		}
	}
	platform.SetCursor(cursor)
}
