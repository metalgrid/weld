package presentation

import "github.com/metalgrid/weld/ui"

// LayoutStyle supplies an already resolved binding and the composing frame's
// text defaults. A zero FontSize leaves the validated CSS font size unchanged.
type LayoutStyle struct {
	Binding           Binding
	TextColorFallback ui.Color
	FontSize          float32

	// FixedBorderBox requires the widget's border box to occupy its layout
	// bounds, without reserving any external space for margins or shadows.
	FixedBorderBox bool
}

// LayoutSlot lets a widget accept a binding for one layout without attaching a
// theme. Embed it under a private alias; it has no public methods to promote.
type LayoutSlot struct {
	pending *boundLayout
}

type boundLayout struct {
	target  layoutTarget
	context *ui.LayoutContext
	style   LayoutStyle
}

type layoutTarget interface {
	boundLayoutSlot() *LayoutSlot
	Layout(*ui.LayoutContext, ui.Constraints) (ui.Size, error)
}

func (s *LayoutSlot) boundLayoutSlot() *LayoutSlot { return s }

// LayoutBound supplies style to the target's next Layout call only. Like
// ordinary widget layout it must run on the UI thread.
func LayoutBound(target layoutTarget, context *ui.LayoutContext, constraints ui.Constraints, style LayoutStyle) (ui.Size, error) {
	slot := target.boundLayoutSlot()
	previous := slot.pending
	defer func() { slot.pending = previous }()
	slot.pending = &boundLayout{target: target, context: context, style: style}
	return target.Layout(context, constraints)
}

// TakeLayoutStyle consumes the binding before layout can invoke text services
// or recurse. Paint uses the resulting widget geometry, not the scoped binding.
func TakeLayoutStyle(target layoutTarget, context *ui.LayoutContext) (LayoutStyle, bool) {
	slot := target.boundLayoutSlot()
	pending := slot.pending
	if pending == nil || pending.target != target || pending.context != context {
		return LayoutStyle{}, false
	}
	slot.pending = nil
	return pending.style, true
}
