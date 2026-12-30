package sdl3

import (
	"image"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

type cursorState struct {
	mouseFocus   func() *sdl.Window
	mouseState   func(*float32, *float32) sdl.MouseButtonFlags
	create       func(sdl.SystemCursor) *sdl.Cursor
	active       func() *sdl.Cursor
	defaultArrow func() *sdl.Cursor
	set          func(*sdl.Cursor) bool
	destroy      func(*sdl.Cursor)

	// A nil entry records a shape the driver could not create.
	handles map[sdl.SystemCursor]*sdl.Cursor
}

// CursorImage holds validated artwork and a hotspot in base-image pixels.
type CursorImage struct {
	Image   ui.Image
	Image2x ui.Image
	Hotspot image.Point
}

func (p *Platform) createCustomCursors(images map[ui.Cursor]CursorImage) {
	for role, art := range images {
		if handle := colorCursor(art.Image, art.Image2x, art.Hotspot); handle != nil {
			if p.customCursors == nil {
				p.customCursors = make(map[ui.Cursor]*sdl.Cursor, len(images))
			}
			p.customCursors[role] = handle
		}
	}
}

func (p *Platform) closeCustomCursors() {
	if len(p.customCursors) == 0 {
		return
	}
	c := &p.session.cursors
	active := c.active()
	for _, handle := range p.customCursors {
		if handle == active {
			if arrow := c.defaultArrow(); arrow == nil || !c.set(arrow) {
				// SDL still owns the active pointer. Let SDL_Quit release it.
				continue
			}
		}
		c.destroy(handle)
	}
	p.customCursors = nil
}

// SetCursor selects a native cursor only while this window has mouse focus.
// Unsupported shapes fall back to SDL's default arrow.
func (p *Platform) SetCursor(cursor ui.Cursor) {
	if !p.hasMouseFocus() {
		return
	}
	c := &p.session.cursors
	refresh := p.refreshCursor
	p.refreshCursor = false
	if handle := p.customCursors[cursor]; handle != nil {
		if c.active() == handle {
			if !refresh {
				return
			}
			// SDL Wayland keeps the old buffer for both SetCursor(nil) and
			// SetCursor(active). Deselect it before requesting the new density.
			if arrow := c.defaultArrow(); arrow != nil {
				c.set(arrow)
			}
		}
		if c.set(handle) {
			return
		}
	}
	c.selectCursor(systemCursor(cursor))
}

// MousePosition samples SDL's current mouse position in logical window
// coordinates. It reports no position unless this window has mouse focus.
func (p *Platform) MousePosition() (ui.Point, bool) {
	if !p.hasMouseFocus() {
		return ui.Point{}, false
	}
	var point ui.Point
	p.session.cursors.mouseState(&point.X, &point.Y)
	return point, true
}

func (p *Platform) hasMouseFocus() bool {
	return p.window != nil && p.session.cursors.mouseFocus() == p.window
}

func systemCursor(cursor ui.Cursor) sdl.SystemCursor {
	switch cursor {
	// SDL 3.4 has no open or closed hand. Use the nearest system shapes.
	case ui.CursorPointer, ui.CursorGrab:
		return sdl.SystemCursorPointer
	case ui.CursorGrabbing:
		return sdl.SystemCursorMove
	case ui.CursorText:
		return sdl.SystemCursorText
	case ui.CursorEWResize:
		return sdl.SystemCursorEWResize
	case ui.CursorNSResize:
		return sdl.SystemCursorNSResize
	case ui.CursorNotAllowed:
		return sdl.SystemCursorNotAllowed
	case ui.CursorProgress:
		return sdl.SystemCursorProgress
	default:
		return sdl.SystemCursorDefault
	}
}

func (c *cursorState) selectCursor(kind sdl.SystemCursor) {
	if kind != sdl.SystemCursorDefault {
		handle, cached := c.handles[kind]
		if !cached {
			if c.handles == nil {
				c.handles = make(map[sdl.SystemCursor]*sdl.Cursor)
			}
			handle = c.create(kind)
			c.handles[kind] = handle
		}
		if handle != nil && (c.active() == handle || c.set(handle)) {
			return
		}
	}
	// The arrow belongs to SDL. SetCursor(nil) would only redraw the old cursor.
	if arrow := c.defaultArrow(); arrow != nil && c.active() != arrow {
		c.set(arrow)
	}
}

func (c *cursorState) close() {
	if len(c.handles) == 0 {
		return
	}
	active := c.active()
	for _, handle := range c.handles {
		if handle == nil {
			continue
		}
		if handle == active {
			if arrow := c.defaultArrow(); arrow == nil || !c.set(arrow) {
				// If we can't detach it, leave it for the immediately following SDL_Quit.
				continue
			}
		}
		c.destroy(handle)
	}
	c.handles = nil
}
