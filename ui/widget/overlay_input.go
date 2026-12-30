package widget

import (
	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/pointer"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

// CursorAt uses the same top layer and clipped rectangle as pointer dispatch.
func (h *OverlayHost) CursorAt(p ui.Point) ui.Cursor {
	child, local := h.hit(h.top(), p)
	return pointer.CursorAt(child, local)
}

func (h *OverlayHost) hit(entry *overlayEntry, p ui.Point) (ui.Element, ui.Point) {
	if entry == nil {
		if (ui.Rect{Width: h.baseSize.Width, Height: h.baseSize.Height}).Contains(p) {
			return h.base, p
		}
	} else if entry.hit.Contains(p) {
		return h.layers[entry.layerIndex].Content, ui.Point{X: p.X - entry.rect.X, Y: p.Y - entry.rect.Y}
	}
	return nil, ui.Point{}
}

// HandleEvent forwards positional input only. Keyboard, text and cancellation
// are routed directly to their focused or captured owner by the router.
func (h *OverlayHost) HandleEvent(ctx *ui.EventContext, event ui.Event) bool {
	if event.Target != h.id {
		return false
	}
	switch event.Type {
	case ui.EventPointerMove, ui.EventPointerDown, ui.EventPointerUp, ui.EventMouseWheel:
	default:
		return false
	}
	entry := h.top()
	child, local := h.hit(entry, event.Pointer)
	if child == nil {
		if entry == nil {
			return false
		}
		if event.Type == ui.EventPointerDown && !entry.anchorMissing && (entry.point != nil || h.layers[entry.layerIndex].Anchor != nil) {
			h.dismiss(entry)
		}
		// The router records the host, not any newly uncovered child, as
		// the press owner. A veto or dismissal never leaks the gesture.
		return true
	}
	if event.Type == ui.EventPointerDown {
		var rect ui.Rect
		if entry != nil {
			rect = entry.rect
		}
		editor.GuardChildren(ctx, func() bool {
			return h.top() == entry && (entry == nil || entry.rect == rect)
		})
	}
	event.Target, event.Pointer = child.ID(), local
	return ctx.HandleEvent(child, event)
}

// InputChildren exposes the anchor's child as an independently routed node.
func (a *Anchor) InputChildren(yield func(ui.Element, bool) bool) {
	if a.child != nil {
		yield(a.child, true)
	}
}

// CursorAt forwards cursor lookup in the anchor's unchanged local coordinates.
func (a *Anchor) CursorAt(p ui.Point) ui.Cursor {
	if !(ui.Rect{Width: a.size.Width, Height: a.size.Height}).Contains(p) {
		return ui.CursorDefault
	}
	return pointer.CursorAt(a.child, p)
}

// Match only the front child at each level. A painted anchor behind
// another child must not suppress the enclosing anchor's context menu.
func (a *Anchor) openContextAt(ctx *ui.EventContext, p ui.Point) bool {
	for child := a.child; child != nil && !ctx.IsDisabled(child); {
		if inner, ok := child.(*Anchor); ok {
			if inner.openContextAt(ctx, p) {
				return true
			}
			break
		}
		child, p = viewport.Hit[ui.Rect](child, p)
	}
	return editor.OpenContext(ctx, string(a.id))
}

// HandleEvent forwards positional input. The router sends keyboard and text
// events directly to the focused child, if any.
func (a *Anchor) HandleEvent(ctx *ui.EventContext, event ui.Event) bool {
	if a.child == nil || event.Target != a.id {
		return false
	}
	switch event.Type {
	case ui.EventPointerMove, ui.EventPointerDown, ui.EventPointerUp, ui.EventMouseWheel:
		if (ui.Rect{Width: a.size.Width, Height: a.size.Height}).Contains(event.Pointer) {
			if event.Type == ui.EventPointerDown && editor.HasContextPress(ctx) && a.openContextAt(ctx, event.Pointer) {
				return true
			}
			event.Target = a.child.ID()
			return ctx.HandleEvent(a.child, event)
		}
	}
	return false
}
