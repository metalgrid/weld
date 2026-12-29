// Package pointer resolves native pointer feedback without routing input.
package pointer

import (
	"cmp"

	"github.com/metalgrid/weld/internal/cursorstyle"
	"github.com/metalgrid/weld/ui"
)

// CursorAt applies the default arrow to inactive or unrecognized elements.
func CursorAt(element ui.Element, local ui.Point) ui.Cursor {
	if (*ui.EventContext)(nil).IsDisabled(element) {
		return ui.CursorDefault
	}
	if shape := cursorstyle.Lookup[ui.Cursor](element, false, false); shape != ui.CursorAuto {
		return shape
	}
	if p, ok := element.(ui.CursorProvider); ok {
		return cmp.Or(p.CursorAt(local), ui.CursorDefault)
	}
	return ui.CursorDefault
}

// Keyword maps canonical keywords already validated by the CSS compiler.
func Keyword(keyword string) ui.Cursor {
	switch keyword {
	case "default":
		return ui.CursorDefault
	case "pointer":
		return ui.CursorPointer
	case "text":
		return ui.CursorText
	case "ew-resize":
		return ui.CursorEWResize
	case "ns-resize":
		return ui.CursorNSResize
	case "grab":
		return ui.CursorGrab
	case "grabbing":
		return ui.CursorGrabbing
	case "not-allowed":
		return ui.CursorNotAllowed
	case "progress":
		return ui.CursorProgress
	default: // auto
		return ui.CursorAuto
	}
}
