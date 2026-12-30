package widget

import (
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

// Popover is a styled panel that fits its child and scrolls vertically when
// the child exceeds the available height. OverlayHost manages its placement.
type Popover struct {
	*styleMetadata
	*localViewport
	view *ScrollView
}

// NewPopover creates a panel for one retained child. Its CSS type is popover
// and its scrollbar exposes the track and thumb parts.
func NewPopover(id ui.ID, child ui.Element, style Style) *Popover {
	view := NewScrollView(id, child, style)
	view.typeName = "popover"
	return &Popover{styleMetadata: &view.styleMetadata, localViewport: &view.localViewport, view: view}
}

// ID returns the panel's routing key.
func (p *Popover) ID() ui.ID { return p.view.ID() }

// TabStop reports whether the panel can be focused to scroll by keyboard.
func (p *Popover) TabStop() bool { return p.view.TabStop() }

// InputChildren keeps the child reachable by keyboard, even when clipped.
func (p *Popover) InputChildren(yield func(ui.Element, bool) bool) { p.view.InputChildren(yield) }

// Layout fits the panel to the child within the parent and CSS dimensions.
func (p *Popover) Layout(ctx *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	return p.view.layout(ctx, c, true)
}

// Paint draws the panel and its clipped child.
func (p *Popover) Paint(ctx *ui.PaintContext) { p.view.Paint(ctx) }

// HandleEvent routes input to the child or to the panel's scrollbar.
func (p *Popover) HandleEvent(ctx *ui.EventContext, e ui.Event) bool {
	return p.view.HandleEvent(ctx, e)
}

// CursorAt uses the panel's scroll translation for hit testing.
func (p *Popover) CursorAt(local ui.Point) ui.Cursor { return p.view.CursorAt(local) }

func (v *ScrollView) layoutPopover(child ui.LayoutContext, outer, bounds ui.Constraints, host presentation.Slots, f scrollFrame, trackWidth float32) (ui.Size, error) {
	bounds.Min.Width, bounds.Max.Width = popoverAxis(host, "width", bounds.Min.Width, bounds.Max.Width)
	bounds.Min.Height, bounds.Max.Height = popoverAxis(host, "height", bounds.Min.Height, bounds.Max.Height)
	probing := viewport.Probing(&child)
	if probing && bounds.Min == bounds.Max {
		return f.style.outerSize(bounds.Max).Constrain(outer), nil
	}

	padding := 2 * f.style.Padding
	limit := ui.Size{Width: max(0, bounds.Max.Width-padding), Height: max(0, bounds.Max.Height-padding)}
	content, err := v.measureDocument(child, limit, true)
	if err != nil {
		return ui.Size{}, err
	}
	var gutter float32
	if content.Height > limit.Height {
		gutter = min(trackWidth, limit.Width)
	}
	// Use the measured overflow to reserve a gutter, then lay out wrapping
	// content at the width it will actually get. Nested probes only measure once.
	if !probing {
		available := limit
		available.Width -= gutter
		content, err = v.measureDocument(child, available, false)
		if err != nil {
			return ui.Size{}, err
		}
		if content.Height <= limit.Height {
			gutter = 0
		}
	}
	f.box = ui.Size{Width: content.Width + gutter + padding, Height: content.Height + padding}.Constrain(bounds)
	if !probing {
		f.inner = ui.Size{Width: max(0, f.box.Width-padding), Height: max(0, f.box.Height-padding)}
		port := ui.Size{Width: max(0, f.inner.Width-gutter), Height: f.inner.Height}
		v.applyFrame(f, content, port)
	}
	return f.style.outerSize(f.box).Constrain(outer), nil
}

func popoverAxis(host presentation.Slots, dimension string, parentMin, parentMax float32) (float32, float32) {
	// CSS minimums take precedence over CSS maximums. The parent's allocation
	// is still a hard bound on the panel, including its non-content insets.
	lower := min(parentMax, max(parentMin, host.Pixels("min-"+dimension, 0)))
	upper := min(parentMax, max(lower, host.Pixels("max-"+dimension, parentMax)))
	if width, ok := host.Length(dimension); ok && !width.Auto {
		fixed := min(max(lower, width.PX), upper)
		return fixed, fixed
	}
	return lower, upper
}
