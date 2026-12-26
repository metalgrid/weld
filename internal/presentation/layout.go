package presentation

import "github.com/metalgrid/weld/ui"

// SliderParts names the flat slider surfaces shared by widget themes and
// gallery paint. Slice this array when registering optional presentation parts.
var SliderParts = [...]string{
	"track", "range", "thumb",
	"track-top", "track-highlight", "track-shadow", "track-glow",
	"thumb-top", "thumb-highlight", "thumb-shadow", "thumb-glow",
}

// LayoutStyle supplies an already resolved binding and the composing frame's
// text defaults. A zero FontSize leaves the validated CSS font size unchanged.
type LayoutStyle struct {
	Binding           Binding
	TextColorFallback ui.Color
	FontSize          float32

	// SizeIconFont applies the frame's text budget to a visible Button icon.
	SizeIconFont func(font string, size float32) float32

	// IconOnlyUsesHostPadding keeps caption-only insets out of a Button's
	// icon-only layout. The host padding still applies.
	IconOnlyUsesHostPadding bool

	// FixedBorderBox requires the widget's border box to occupy its layout
	// bounds, without reserving any external space for margins or shadows.
	FixedBorderBox bool

	Choice *ChoiceLayoutStyle
}

// ChoiceLayoutStyle supplies a caption and both selection states from one
// frame. A choice uses the live selection for paint, but does not read a theme.
type ChoiceLayoutStyle struct {
	Bindings [2]Binding // Unchecked, checked.
	Caption  string

	// SizeMarkFont applies the frame's text budget to a visible glyph mark.
	SizeMarkFont func(float32) float32
}

// LayoutSlot lets a widget accept a binding for one layout without attaching a
// theme. Embed it under a private alias; it has no public methods to promote.
type LayoutSlot struct {
	pending *boundLayout
}

type boundLayout struct {
	target  LayoutTarget
	context *ui.LayoutContext
	style   LayoutStyle
}

// LayoutTarget is a widget that accepts a scoped binding in ordinary Layout.
type LayoutTarget interface {
	boundLayoutSlot() *LayoutSlot
	Layout(*ui.LayoutContext, ui.Constraints) (ui.Size, error)
}

func (s *LayoutSlot) boundLayoutSlot() *LayoutSlot { return s }

// LayoutBound supplies style to the target's next Layout call only. Like
// ordinary widget layout it must run on the UI thread.
func LayoutBound(target LayoutTarget, context *ui.LayoutContext, constraints ui.Constraints, style LayoutStyle) (ui.Size, error) {
	slot := target.boundLayoutSlot()
	previous := slot.pending
	defer func() { slot.pending = previous }()
	slot.pending = &boundLayout{target: target, context: context, style: style}
	return target.Layout(context, constraints)
}

// TakeLayoutStyle consumes the binding before layout can invoke text services
// or recurse. Paint uses the resulting widget geometry, not the scoped binding.
func TakeLayoutStyle(target LayoutTarget, context *ui.LayoutContext) (LayoutStyle, bool) {
	slot := target.boundLayoutSlot()
	pending := slot.pending
	if pending == nil || pending.target != target || pending.context != context {
		return LayoutStyle{}, false
	}
	slot.pending = nil
	return pending.style, true
}
