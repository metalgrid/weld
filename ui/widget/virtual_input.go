package widget

import (
	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/ui"
)

type virtualDrag struct {
	bar    scrollBar
	start  float32
	offset float64
}

func (f *virtualFrame) hit(p ui.Point) ui.ID {
	if f.body.Contains(p) {
		for _, band := range f.bands {
			if band.id != "" && band.rect.Contains(p) {
				return band.id
			}
		}
	}
	return ""
}

// CursorAt resolves parts against the same geometry used for input.
func (v *VirtualView) CursorAt(local ui.Point) ui.Cursor {
	f := &v.frame
	p := f.style.contentPoint(local)
	if v.state.Disabled || !f.box.Contains(p) {
		return ui.CursorDefault
	}
	if f.bar.track.Contains(p) {
		if f.bar.thumb.Contains(p) {
			return v.resolveCursor(ui.CursorGrab, false, "thumb", "track")
		}
		return v.resolveCursor(ui.CursorPointer, false, "track")
	}
	if p.Y < f.body.Y && p.X < f.body.Width {
		return v.resolveCursor(ui.CursorDefault, false, "header")
	}
	if id := f.hit(p); id != "" {
		part := "row"
		if len(v.columns) > 0 {
			part = "cell"
		}
		if id == v.rows.selected {
			return v.resolveCursor(ui.CursorPointer, false, "selection", part)
		}
		return v.resolveCursor(ui.CursorPointer, false, part)
	}
	return v.resolveCursor(ui.CursorDefault, false)
}

func (v *VirtualView) offset() float64 {
	return float64(v.rows.first)*float64(v.frame.height) + v.inset
}

func (v *VirtualView) scroll(delta float64) bool {
	first, inset := v.rows.first, v.inset
	return v.move(first, inset+delta) == nil && (first != v.rows.first || inset != v.inset)
}

func (v *VirtualView) move(base int, delta float64) error {
	if v.frame.body.Height <= 0 {
		return nil
	}
	first := v.rows.first
	inset, err := v.rows.position(base, delta, v.frame.height, v.frame.body.Height)
	if err != nil {
		return err
	}
	if first != v.rows.first || inset != v.inset {
		v.pressed = ""
	}
	v.inset = inset
	return nil
}

func (v *VirtualView) choose(id ui.ID) bool {
	index, err := v.rows.index(id)
	if err != nil {
		return false
	}
	h := float64(v.frame.height)
	top := float64(index-v.rows.first)*h - v.inset
	page := float64(v.frame.body.Height)
	if top < 0 || page < h {
		err = v.move(index, 0)
	} else if top+h > page {
		err = v.move(index, h-page)
	}
	if err != nil {
		return false
	}
	v.rows.selected = id
	if v.onSelect != nil {
		v.onSelect(id)
	}
	return true
}

func (v *VirtualView) key(key ui.Key) bool {
	count := v.rows.count
	if count == 0 {
		return false
	}
	var index int
	switch key {
	case "ArrowUp", "ArrowDown":
		current := -1
		if id := v.rows.selected; id != "" {
			var err error
			current, err = v.rows.index(id)
			if err != nil {
				return false
			}
		}
		index = arrowIndex(current, count, key)
	case "Home":
		index = 0
	case "End":
		index = count - 1
	case "Enter":
		return v.rows.selected != "" && v.choose(v.rows.selected)
	case "PageUp":
		return v.scroll(-float64(v.frame.body.Height))
	case "PageDown":
		return v.scroll(float64(v.frame.body.Height))
	default:
		return false
	}
	id, err := v.rows.id(index)
	return err == nil && v.choose(id)
}

// HandleEvent targets the view, never a recycled row index.
func (v *VirtualView) HandleEvent(ctx *ui.EventContext, e ui.Event) bool {
	if e.Target != v.id {
		return false
	}
	if e.Type == ui.EventPointerCancel {
		active := v.pressed != "" || v.drag != nil
		v.pressed, v.drag = "", nil
		return active
	}
	f := &v.frame
	if !v.ready || v.state.Disabled || f.height <= 0 {
		return false
	}
	p := f.style.contentPoint(e.Pointer)
	switch e.Type {
	case ui.EventKeyDown:
		mods := editor.Keys(ctx)
		if mods.Ctrl || mods.Shift || mods.Other {
			return false
		}
		// ScrollTo may still await layout. Resolve its end clamp before paging.
		if err := v.move(v.rows.first, v.inset); err != nil {
			return false
		}
		return v.key(e.Key)
	case ui.EventMouseWheel:
		return f.box.Contains(p) && v.scroll(-float64(e.Wheel.Y)*float64(f.height))
	case ui.EventPointerDown:
		v.pressed, v.drag = "", nil
		if !f.box.Contains(p) || ctx.Focus(v.id) != nil {
			return false
		}
		bar := f.bar
		if bar.thumb.Contains(p) {
			d := &virtualDrag{bar: bar, start: p.Y, offset: v.offset()}
			v.drag = d
			if req := editor.Capture(ctx); req != nil {
				req.Cursor = editor.CaptureCursor(v.resolveCursor(ui.CursorGrabbing, false, "thumb", "track"))
				req.Current = func() bool { return v.drag == d }
			}
		} else if bar.track.Contains(p) {
			page := float64(f.body.Height)
			if p.Y < bar.thumb.Y {
				page = -page
			}
			v.scroll(page)
		} else {
			v.pressed = f.hit(p)
		}
		return true
	case ui.EventPointerMove, ui.EventPointerUp:
		if d := v.drag; d != nil {
			to := d.bar.dragPosition(d.offset, p.Y-d.start, f.maximum)
			if to != v.offset() {
				_ = v.move(0, to)
			}
			if e.Type == ui.EventPointerUp {
				v.drag = nil
			}
			return true
		}
		if e.Type == ui.EventPointerUp {
			id := v.pressed
			v.pressed = ""
			return id != "" && id == f.hit(p) && v.choose(id)
		}
	}
	return false
}
