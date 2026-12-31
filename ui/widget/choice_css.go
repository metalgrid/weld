package widget

import (
	"fmt"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
)

type choiceCSSSlots struct {
	width, height, minRowHeight float32
	surface                     surface.Style
	markColor                   ui.Color
	markSize                    float32
	hasMark                     bool
}

func (s *choiceCSSSlots) hasDecoration() bool {
	// Host-only paint values don't change the legacy geometry, fitting, or mark.
	return s.width >= 0 || s.height >= 0 || s.minRowHeight >= 0 || s.surface.HasLayers() || s.hasMark || s.markSize >= 0
}

type choiceCSSLayout struct {
	id     ui.ID
	kind   string
	active int
	slots  [2]choiceCSSSlots
	styles [2]Style
	sample presentation.Binding
}

func choiceCaption(fallback string, scoped presentation.LayoutStyle) string {
	if scoped.Choice != nil {
		return scoped.Choice.Caption
	}
	return fallback
}

func (l *choiceCSSLayout) resolve(ctx *ui.LayoutContext, m *styleMetadata, checked bool, markSizeProperty string, scoped presentation.LayoutStyle) (decorated bool, err error) {
	if checked {
		l.active = 1
	}
	var bindings [2]presentation.Binding
	b := m.hostBinding
	if scoped.Choice != nil {
		bindings = scoped.Choice.Bindings
	} else {
		// Read both states from one publication so Paint can follow a live checked
		// bit without changing the last successful layout's palette or geometry.
		frame, interaction := b.frame(), m.interactionState()
		for _, i := range [2]int{l.active, 1 - l.active} {
			bindings[i], err = b.lookup(frame, interaction|checkedState(i == 1))
			if err != nil {
				return false, fmt.Errorf("widget: resolve %s %q: %w", l.kind, l.id, err)
			}
		}
	}

	var hosts [2]presentation.Slots
	for i, binding := range bindings {
		host, mark := binding.Slots(presentation.Host), binding.Slots(presentation.Mark)
		hosts[i] = host
		markColor, hasMark := mark.Color("background-color")
		l.slots[i] = choiceCSSSlots{
			width: host.Pixels("width", -1), height: host.Pixels("height", -1), minRowHeight: host.Pixels("min-height", -1),
			surface: binding.Surface(), markColor: markColor, markSize: mark.Pixels(markSizeProperty, -1), hasMark: hasMark,
		}
	}
	if scoped.Choice != nil {
		for _, i := range [2]int{l.active, 1 - l.active} {
			scoped.Binding = bindings[i]
			l.styles[i], err = m.resolveScopedHostStyle(l.id, scoped)
			if err != nil {
				return false, err
			}
		}
		return true, nil
	}
	// Select layout using normal slots; visibility of sampled paint must
	// not switch between the plain and fitted geometry.
	decorated = l.slots[0].hasDecoration() || l.slots[1].hasDecoration()
	active := b.animate(ctx, bindings[l.active])
	if active != bindings[l.active] {
		hosts[l.active] = active.Slots(presentation.Host)
		if decorated {
			l.slots[l.active].surface = active.Surface()
			l.slots[l.active].markColor, _ = active.Slots(presentation.Mark).Color("background-color")
		} else {
			l.sample = active
		}
	}
	defaults := b.defaultStyle(m.defaultStyle)
	l.styles[l.active], err = defaults.withHostSlotsFor(hosts[l.active], l.kind)
	if err != nil {
		return false, fmt.Errorf("widget: resolve %s %q: %w", l.kind, l.id, err)
	}
	if !decorated {
		return false, nil
	}
	other := 1 - l.active
	l.styles[other], err = defaults.withHostSlotsFor(hosts[other], l.kind)
	if err != nil {
		return false, fmt.Errorf("widget: resolve %s %q: %w", l.kind, l.id, err)
	}
	return true, nil
}

type choicePaintState struct {
	surface      surface.Style
	text, shadow ui.Color
}

type choiceCSSPaint struct {
	indicator ui.Rect
	states    [2]choicePaintState
	label     choiceText
}

func (l *choiceCSSLayout) layout(context *ui.LayoutContext, constraints ui.Constraints, caption string) (ui.Size, ui.Rect, choiceCSSPaint, error) {
	style, slots := &l.styles[l.active], &l.slots[l.active]
	textSize, err := context.MeasureText(caption, style.FontPath, style.FontSize)
	if err != nil {
		return ui.Size{}, ui.Rect{}, choiceCSSPaint{}, fmt.Errorf("widget: measure %s %q: %w", l.kind, l.id, err)
	}
	fallback := max(style.IndicatorSize, textSize.Height)
	width, height := slots.width, slots.height
	if width < 0 {
		width = fallback
	}
	if height < 0 {
		height = fallback
	}
	size, row := choiceRow(*style, constraints, ui.Size{
		Width:  2*style.Padding + width + style.ItemGap + textSize.Width,
		Height: max(slots.minRowHeight, 2*style.Padding+max(height, textSize.Height)),
	})
	indicator, labelBox := choiceBoxes(row, ui.Size{Width: width, Height: height}, style.Padding, style.ItemGap)
	label := choiceText{box: labelBox, caption: caption, font: style.FontPath, fontSize: style.FontSize}
	if label.box.Height > 0 && (l.styles[0].TextColor.A != 0 || l.styles[1].TextColor.A != 0) {
		measure := textfit.Measurer(context.MeasureText)
		label.text, label.size, err = measure.FitMeasured(caption, label.font, label.fontSize, label.box.Width, textSize)
		if err != nil {
			return ui.Size{}, ui.Rect{}, choiceCSSPaint{}, fmt.Errorf("widget: fit %s %q label: %w", l.kind, l.id, err)
		}
	}
	paint := choiceCSSPaint{indicator: indicator, label: label}
	for i := range l.styles {
		s := &l.styles[i]
		background := s.BackgroundColor
		if i == 1 {
			background = s.SelectionColor
		}
		paint.states[i] = choicePaintState{
			// An explicit CSS background takes precedence over the typed fallback.
			surface: l.slots[i].surface.WithBackground(background, s.BorderRadius, s.Gradient, s.Background),
			text:    s.TextColor, shadow: s.ShadowColor,
		}
	}
	return size, row, paint, nil
}

func (p *choiceCSSPaint) paint(context *ui.PaintContext, row ui.Rect, style Style, checked bool, paintMark func(surface.Painter)) {
	state := p.states[0]
	if checked {
		state = p.states[1]
	}
	if style.Shadow != nil && p.indicator.Width > 0 && p.indicator.Height > 0 {
		background := context.Child(ui.Point{})
		background.SetClip(row)
		style.ShadowColor = state.shadow
		style.paintRectShadow(background, p.indicator)
		context.Append(background.Commands())
	}
	painter := surface.Painter{Context: context}
	if clip, ok := context.LocalClip(); ok {
		painter.EffectsClip = &clip
	}
	painter.Surface(p.indicator, state.surface)
	if checked {
		paintMark(painter)
	}
	label := p.label
	label.color = state.text
	if label.color.A != 0 {
		label.paint(context, false)
	}
}

// plainChoiceIndicator keeps the row clip for normal paint, but decorative
// effects may extend beyond the row as long as they fit in the inherited clip.
func plainChoiceIndicator(content *ui.PaintContext, row ui.Rect, origin ui.Point, layered bool) surface.Painter {
	var painter surface.Painter
	if layered {
		if clip, ok := content.LocalClip(); ok {
			clip.X -= origin.X
			clip.Y -= origin.Y
			painter.EffectsClip = &clip
		}
	}
	content.SetClip(row)
	painter.Context = content.Child(origin)
	return painter
}

// choiceRow applies the parent constraints to the whole control, not just its
// indicator. Margin and the typed host shadow sit outside the row border box.
func choiceRow(style Style, constraints ui.Constraints, preferred ui.Size) (ui.Size, ui.Rect) {
	size := style.outerSize(preferred.Constrain(style.contentConstraints(constraints))).Constrain(constraints)
	insets := style.layoutInsets()
	return size, ui.Rect{Width: max(0, size.Width-insets.Horizontal()), Height: max(0, size.Height-insets.Vertical())}
}

// choiceBoxes fits a left-hand indicator and the remaining caption inside a
// padded row. Each is vertically centered independently of the other.
func choiceBoxes(row ui.Rect, preferred ui.Size, padding, gap float32) (indicator, label ui.Rect) {
	w := max(0, row.Width-2*padding)
	h := max(0, row.Height-2*padding)
	indicator = ui.Rect{X: padding, Width: min(w, preferred.Width), Height: min(h, preferred.Height)}
	indicator.Y = padding + (h-indicator.Height)/2
	label = ui.Rect{X: padding + indicator.Width + gap, Y: padding, Width: max(0, w-indicator.Width-gap), Height: h}
	return indicator, label
}

type choiceText struct {
	box        ui.Rect
	size       ui.Size
	caption    string // Full name, even when the displayed text is elided.
	text, font string
	fontSize   float32
	color      ui.Color
}

func (t choiceText) paint(context *ui.PaintContext, centered bool) {
	if t.text == "" {
		return
	}
	x := t.box.X
	if centered {
		x += (t.box.Width - t.size.Width) / 2
	}
	label := context.Child(ui.Point{})
	label.SetClip(t.box)
	label.AddPixelAligned(ui.PaintCommand{Type: ui.PaintText,
		Rect: ui.Rect{X: x, Y: t.box.Y + (t.box.Height-t.size.Height)/2, Width: t.size.Width, Height: t.size.Height},
		Text: t.text, FontPath: t.font, FontSize: t.fontSize, Color: t.color,
	})
	context.Append(label.Commands())
}
