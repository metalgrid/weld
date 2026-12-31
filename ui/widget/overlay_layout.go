package widget

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/metalgrid/weld/internal/overlaygeom"
	"github.com/metalgrid/weld/internal/paintclip"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

// Layout measures the base and open layers. Only paint can place an anchored
// layer because scroll offsets and clips are applied as the tree is painted.
func (h *OverlayHost) Layout(ctx *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	var child ui.LayoutContext
	if ctx != nil {
		child = *ctx
		child.Children = nil
	}
	base := ui.Size{}
	if h.base != nil {
		var err error
		base, err = h.base.Layout(&child, c)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: layout overlay base %q: %w", h.base.ID(), err)
		}
	}
	base = base.Constrain(c)
	size := c.Max
	if size.Width == math.MaxFloat32 {
		size.Width = base.Width
	}
	if size.Height == math.MaxFloat32 {
		size.Height = base.Height
	}
	limits := ui.Constraints{Max: size}
	var hasBackdrop bool
	for _, entry := range h.stack {
		layer := h.layers[entry.layerIndex]
		hasBackdrop = hasBackdrop || (entry.point == nil && layer.Anchor == nil && !entry.anchorMissing)
		measured, err := layer.Content.Layout(&child, limits)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: layout overlay %q: %w", layer.ID, err)
		}
		measured = measured.Constrain(limits)
		if h.size != size || entry.size != measured {
			entry.rect, entry.hit = ui.Rect{}, ui.Rect{}
		}
		entry.size = measured
	}
	// Only centered overlays consume backdrop paint. Do not retain or wake
	// motion for an invisible backdrop.
	if b := h.hostBinding; b != nil && hasBackdrop && size.Width > 0 && size.Height > 0 {
		binding, _ := b.frame().Lookup(b.key, h.interactionState())
		h.transitionPaint = b.animate(ctx, binding)
	} else {
		h.transitionPaint = presentation.Binding{}
	}
	h.size, h.baseSize = size, base
	return size, nil
}

// Paint draws the base followed by layers from bottom to top. Each anchor
// lookup sees only the base and lower layers painted through this frame's scope.
func (h *OverlayHost) Paint(ctx *ui.PaintContext) {
	frame := ctx.Child(ui.Point{})
	frame.SetClip(ui.Rect{Width: h.size.Width, Height: h.size.Height})
	paintclip.Seal(frame)
	if h.contextBounds != nil {
		overlaygeom.Collect(frame)
	} else {
		for _, entry := range h.stack {
			if entry.point == nil && h.layers[entry.layerIndex].Anchor != nil {
				overlaygeom.Collect(frame)
				break
			}
		}
	}
	if h.base != nil {
		base := frame.Child(ui.Point{})
		h.base.Paint(base)
		frame.Append(base.Commands())
	}
	origin, _, valid := overlaygeom.Geometry(frame)
	visible, _ := frame.LocalClip()
	if !valid {
		visible = ui.Rect{}
	}
	for _, entry := range h.stack {
		h.paintLayer(frame, origin, visible, entry)
	}
	for i := range h.contextBounds {
		h.contextBounds[i], _ = overlaygeom.Lookup(frame, h.layers[i].Anchor)
	}
	ctx.Append(frame.Commands())
}

func (h *OverlayHost) paintLayer(frame *ui.PaintContext, origin ui.Point, visible ui.Rect, entry *overlayEntry) {
	entry.rect, entry.hit = ui.Rect{}, ui.Rect{}
	if entry.anchorMissing {
		return
	}
	layer := h.layers[entry.layerIndex]
	var point ui.Point
	switch {
	case entry.point != nil:
		if entry.trackAnchor {
			if r, ok := overlaygeom.Lookup(frame, layer.Anchor); !ok || r.Width <= 0 || r.Height <= 0 {
				entry.anchorMissing = true
				return
			}
		}
		point = ui.Point{X: entry.point.X - origin.X, Y: entry.point.Y - origin.Y}
	case layer.Anchor != nil:
		anchor, ok := overlaygeom.Lookup(frame, layer.Anchor)
		if !ok || anchor.Width <= 0 || anchor.Height <= 0 {
			entry.anchorMissing = true
			return
		}
		point = ui.Point{X: anchor.X - origin.X, Y: anchor.Y - origin.Y + anchor.Height}
		above := anchor.Y - origin.Y - entry.size.Height
		if point.Y+entry.size.Height > visible.Y+visible.Height && above >= visible.Y {
			point.Y = above
		}
	default:
		point = ui.Point{X: visible.X + (visible.Width-entry.size.Width)/2, Y: visible.Y + (visible.Height-entry.size.Height)/2}
		if dim := h.backdrop(); dim.A != 0 {
			frame.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: visible, Color: dim})
		}
	}
	point.X = overlayClamp(point.X, visible.X, visible.Width-entry.size.Width)
	point.Y = overlayClamp(point.Y, visible.Y, visible.Height-entry.size.Height)
	entry.rect = ui.Rect{X: point.X, Y: point.Y, Width: entry.size.Width, Height: entry.size.Height}
	entry.hit = overlayIntersection(entry.rect, visible)
	if entry.hit == (ui.Rect{}) {
		return
	}
	content := frame.Child(point)
	content.SetClip(ui.Rect{Width: entry.size.Width, Height: entry.size.Height})
	layer.Content.Paint(content)
	frame.Append(content.Commands())
}

func overlayClamp(value, start, span float32) float32 {
	if value <= start {
		return start
	}
	return min(value, start+max(0, span))
}

func overlayIntersection(a, b ui.Rect) ui.Rect {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	right, bottom := min(a.X+a.Width, b.X+b.Width), min(a.Y+a.Height, b.Y+b.Height)
	if !(right > x && right <= math.MaxFloat32 && bottom > y && bottom <= math.MaxFloat32) {
		return ui.Rect{}
	}
	return ui.Rect{X: x, Y: y, Width: right - x, Height: bottom - y}
}

// retireMissing applies anchor loss outside paint. Close covered entries first
// so a missing layer does not become active just to be closed immediately.
func (h *OverlayHost) retireMissing() bool {
	if !slices.ContainsFunc(h.stack, func(entry *overlayEntry) bool { return entry.anchorMissing }) {
		return false
	}
	changed := false
	for _, entry := range slices.Clone(h.stack) {
		// OnDismiss can mutate the stack, including reopening this layer.
		if entry.anchorMissing && h.closeEntry(entry) {
			changed = true
		}
	}
	return changed
}

// Layout gives the anchor the same allocation as its retained child.
func (a *Anchor) Layout(ctx *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	if a.child == nil {
		return ui.Size{}, errors.New("widget: anchor requires a child")
	}
	var child ui.LayoutContext
	if ctx != nil {
		child = *ctx
		child.Children = nil
	}
	size, err := a.child.Layout(&child, c)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: layout anchor child %q: %w", a.child.ID(), err)
	}
	viewport.Bind(&a.localViewport, a.revealChild, nil)
	a.size = size.Constrain(c)
	return a.size, nil
}

// Paint reports the anchor's clipped bounds, independently of accessibility.
func (a *Anchor) Paint(ctx *ui.PaintContext) {
	if a.child == nil {
		return
	}
	bounds := ui.Rect{Width: a.size.Width, Height: a.size.Height}
	child := ctx.Child(ui.Point{})
	child.SetClip(bounds)
	a.child.Paint(child)
	commands := child.Commands()
	if overlaygeom.Recording(ctx) {
		origin, clip, valid := overlaygeom.Geometry(ctx)
		abs := ui.Rect{X: origin.X, Y: origin.Y, Width: bounds.Width, Height: bounds.Height}
		visible := overlayIntersection(abs, abs)
		if clip != nil {
			visible = overlayIntersection(visible, *clip)
		}
		if valid && visible != (ui.Rect{}) {
			// An empty control still needs a clip to follow through Append.
			// Carry it on a transparent rectangle only during anchor collection.
			if len(commands) == 0 {
				child.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: bounds})
				commands = child.Commands()
			}
			overlaygeom.Report(ctx, a, visible, true, commands[0].Clip)
		} else {
			overlaygeom.Report(ctx, a, ui.Rect{}, false, nil)
		}
	}
	ctx.Append(commands)
}

func (a *Anchor) revealChild(id string, local ui.Rect) ui.Rect {
	if a.child == nil || string(a.child.ID()) != id {
		return ui.Rect{}
	}
	if local == (ui.Rect{}) {
		return ui.Rect{Width: a.size.Width, Height: a.size.Height}
	}
	return local
}
