package widget

import (
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// partColors retains only paint overrides, including the presence of explicit
// transparent values. A zero value keeps the widget's normal paint.
type partColors struct {
	text, fill       ui.Color
	hasText, hasFill bool
}

func newPartColors(binding presentation.Binding, name string) partColors {
	slots, _ := binding.PartSlots(name)
	return partColorsFromSlots(slots)
}

func partColorsFromSlots(slots presentation.Slots) partColors {
	text, hasText := slots.Color("color")
	fill, hasFill := slots.Color("background-color")
	return partColors{text: text, fill: fill, hasText: hasText, hasFill: hasFill}
}

func (m *styleMetadata) resolveStyleWithParts(ctx *ui.LayoutContext, element ui.Element, target *Style) (presentation.Binding, error) {
	if m.hostBinding == nil {
		*target = m.defaultStyle.clone()
		return presentation.Binding{}, nil
	}
	style, binding, err := m.resolveHostAndParts(ctx, element, false)
	if err != nil {
		return presentation.Binding{}, err
	}
	*target = style
	return binding, nil
}

func (p partColors) textColor(fallback ui.Color) ui.Color {
	if p.hasText {
		return p.text
	}
	return fallback
}

// withOverrides preserves each base field unless the overlay declares it.
func (p partColors) withOverrides(overlay partColors) partColors {
	if overlay.hasText {
		p.text, p.hasText = overlay.text, true
	}
	if overlay.hasFill {
		p.fill, p.hasFill = overlay.fill, true
	}
	return p
}

func (p partColors) paintSelectableFill(context *ui.PaintContext, rect ui.Rect, style Style, selected bool) {
	if !p.hasFill && !selected {
		return
	}
	if !selected {
		style.Shadow = nil
	}
	p.paintFill(context, rect, style, style.SelectionColor)
}

func (p partColors) paintFill(context *ui.PaintContext, rect ui.Rect, style Style, fallback ui.Color) {
	if !p.hasFill {
		style.paintRect(context, rect, fallback)
		return
	}
	// Preserve any existing shadow independently of the overridden fill.
	if p.fill.A == 0 {
		style.paintRectShadow(context, rect)
		return
	}
	style.Background, style.Gradient = nil, nil
	style.paintRect(context, rect, p.fill)
}
