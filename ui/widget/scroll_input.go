package widget

import (
	"math"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/pointer"
	"github.com/metalgrid/weld/ui"
)

type scrollDrag struct {
	bar           scrollBar
	start, offset float32
}

func (v *ScrollView) childPoint(p ui.Point) (ui.Point, bool) {
	if !v.portRect().Contains(p) {
		return ui.Point{}, false
	}
	p.X += v.x.Offset()
	p.Y += v.y.Offset()
	return p, p.X < v.content.Width && p.Y < v.content.Height
}

func (v *ScrollView) barAt(p ui.Point) (scrollBar, bool) {
	vertical, horizontal := v.bars()
	if vertical.track.Contains(p) {
		return vertical, true
	}
	return horizontal, horizontal.track.Contains(p)
}

// CursorAt uses the same clip and document position as pointer dispatch.
func (v *ScrollView) CursorAt(local ui.Point) ui.Cursor {
	if v.state.Disabled {
		return ui.CursorDefault
	}
	p := v.frame.local(local)
	if bar, ok := v.barAt(p); ok {
		if bar.thumb.Contains(p) {
			return v.resolveCursor(ui.CursorGrab, false, "thumb", "track")
		}
		return v.resolveCursor(ui.CursorPointer, false, "track")
	}
	if child, ok := v.childPoint(p); ok {
		return pointer.CursorAt(v.child, child)
	}
	return v.resolveCursor(ui.CursorDefault, false)
}

func (v *ScrollView) scrollKey(key string) bool {
	step := max(20, v.frame.style.FontSize*2)
	before := v.Offset()
	axis, page := &v.y, v.viewport.Height
	if v.axes == ScrollHorizontal {
		axis, page = &v.x, v.viewport.Width
	}
	switch key {
	case "ArrowUp":
		v.y.ScrollBy(-step)
	case "ArrowDown":
		v.y.ScrollBy(step)
	case "ArrowLeft":
		v.x.ScrollBy(-step)
	case "ArrowRight":
		v.x.ScrollBy(step)
	case "PageUp":
		axis.ScrollBy(-page)
	case "PageDown":
		axis.ScrollBy(page)
	case "Home":
		axis.SetOffset(0)
	case "End":
		axis.SetOffset(math.MaxFloat32)
	}
	return v.Offset() != before
}

func (v *ScrollView) axis(bar scrollBar, p ui.Point) (*ui.ScrollState, float32, float32, float32) {
	if bar.horizontal {
		return &v.x, p.X, bar.thumb.X, v.viewport.Width
	}
	return &v.y, p.Y, bar.thumb.Y, v.viewport.Height
}

func (v *ScrollView) pressBar(ctx *ui.EventContext, bar scrollBar, p ui.Point) bool {
	if ctx.Focus(v.id) != nil {
		return false
	}
	axis, at, thumb, page := v.axis(bar, p)
	if !bar.thumb.Contains(p) {
		if at < thumb {
			page = -page
		}
		axis.ScrollBy(page)
		return true
	}
	drag := &scrollDrag{bar, at, axis.Offset()}
	v.drag = drag
	if req := editor.Capture(ctx); req != nil {
		req.Cursor = editor.CaptureCursor(v.resolveCursor(ui.CursorGrabbing, false, "thumb", "track"))
		req.Current = func() bool { return v.drag == drag }
	}
	return true
}

// HandleEvent gives the visible child the first chance to consume a wheel
// event. A view at its limit lets its parent scroll instead.
func (v *ScrollView) HandleEvent(ctx *ui.EventContext, e ui.Event) bool {
	if e.Target != v.id {
		return false
	}
	p := v.frame.local(e.Pointer)
	switch e.Type {
	case ui.EventPointerCancel:
		active := v.drag != nil
		v.drag = nil
		return active
	case ui.EventKeyDown:
		mods := editor.Keys(ctx)
		return !mods.Ctrl && !mods.Shift && !mods.Other && v.scrollKey(string(e.Key))
	case ui.EventPointerMove, ui.EventPointerUp:
		if d := v.drag; d != nil {
			axis, at, _, _ := v.axis(d.bar, p)
			axis.SetOffset(d.bar.dragOffset(d.offset, at-d.start))
			if e.Type == ui.EventPointerUp {
				v.drag = nil
			}
			return true
		}
	case ui.EventPointerDown:
		if bar, ok := v.barAt(p); ok {
			return v.pressBar(ctx, bar, p)
		}
	case ui.EventMouseWheel:
	default:
		return false
	}
	if local, ok := v.childPoint(p); ok {
		if e.Type == ui.EventPointerDown {
			origin, offset := v.frame.origin(), v.Offset()
			editor.GuardChildren(ctx, func() bool { return origin == v.frame.origin() && offset == v.Offset() })
		}
		e.Target, e.Pointer = v.child.ID(), local
		if ctx.HandleEvent(v.child, e) {
			return true
		}
	}
	if e.Type != ui.EventMouseWheel || !(ui.Rect{Width: v.frame.inner.Width, Height: v.frame.inner.Height}).Contains(p) {
		return false
	}
	step := max(20, v.frame.style.FontSize*2)
	before := v.Offset()
	if v.axes == ScrollHorizontal && e.Wheel.X == 0 {
		v.x.ScrollBy(-e.Wheel.Y * step)
	} else {
		v.x.ScrollBy(e.Wheel.X * step)
		v.y.ScrollBy(-e.Wheel.Y * step)
	}
	return before != v.Offset()
}
