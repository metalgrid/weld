package widget

import (
	"fmt"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
)

type checkboxPaintState struct {
	surface      surface.Style
	text, shadow ui.Color
}

type checkboxCSSPaint struct {
	indicator   ui.Rect
	states      [2]checkboxPaintState
	mark, label choiceText
}

type checkboxCSSSlots struct {
	width, height, minRowHeight float32
	surface                     surface.Style
	markColor                   ui.Color
	markSize                    float32
	hasMark                     bool
}

func (s checkboxCSSSlots) hasDecoration() bool {
	// Host gradient and shadow already paint in plain layout. They must not
	// change existing themes' geometry, fitting, or mark.
	return s.width >= 0 || s.height >= 0 || s.minRowHeight >= 0 || s.surface.HasLayers() || s.hasMark || s.markSize >= 0
}

func (c *Checkbox) layoutCSS(context *ui.LayoutContext, constraints ui.Constraints, checked bool) (ui.Size, error) {
	b := c.hostBinding
	frame, interaction := b.frame(), c.interactionState()
	var hosts [2]presentation.Slots
	var slots [2]checkboxCSSSlots
	active := 0
	if checked {
		active = 1
	}
	// Prepare both paint states from one publication. The live checked bit
	// can change between Layout and Paint, but palette and geometry cannot.
	for i := range slots {
		binding, err := b.lookup(frame, interaction|checkedState(i == 1))
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: resolve checkbox %q: %w", c.id, err)
		}
		host, mark := binding.Slots(presentation.Host), binding.Slots(presentation.Mark)
		hosts[i] = host
		markColor, hasMark := mark.Color("background-color")
		slots[i] = checkboxCSSSlots{
			width: host.Pixels("width", -1), height: host.Pixels("height", -1), minRowHeight: host.Pixels("min-height", -1),
			surface: binding.Surface(), markColor: markColor, markSize: mark.Pixels("font-size", -1), hasMark: hasMark,
		}
	}
	defaults := b.defaultStyle(c.defaultStyle)
	style, err := defaults.withHostSlotsFor(hosts[active], c.typeName)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: resolve checkbox %q: %w", c.id, err)
	}
	if !slots[0].hasDecoration() && !slots[1].hasDecoration() {
		return c.layoutPlain(context, constraints, style)
	}
	var styles [2]Style
	styles[active] = style
	styles[1-active], err = defaults.withHostSlotsFor(hosts[1-active], c.typeName)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: resolve checkbox %q: %w", c.id, err)
	}
	width, height := slots[active].width, slots[active].height
	minRowHeight := slots[active].minRowHeight

	textSize, err := context.MeasureText(c.label, style.FontPath, style.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure checkbox %q: %w", c.id, err)
	}
	fallback := max(style.IndicatorSize, textSize.Height)
	if width < 0 {
		width = fallback
	}
	if height < 0 {
		height = fallback
	}
	size, row := choiceRow(style, constraints, ui.Size{
		Width:  2*style.Padding + width + style.ItemGap + textSize.Width,
		Height: max(minRowHeight, 2*style.Padding+max(height, textSize.Height)),
	})
	indicator, labelBox := choiceBoxes(row, ui.Size{Width: width, Height: height}, style.Padding, style.ItemGap)
	label := choiceText{box: labelBox, font: style.FontPath, fontSize: style.FontSize}
	measure := textfit.Measurer(context.MeasureText)
	if label.box.Height > 0 && (styles[0].TextColor.A != 0 || styles[1].TextColor.A != 0) {
		label.text, label.size, err = measure.FitMeasured(c.label, label.font, label.fontSize, label.box.Width, textSize)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: fit checkbox %q label: %w", c.id, err)
		}
	}
	icon := choiceText{box: indicator, font: icons.FontIdentifier, fontSize: slots[1].markSize, color: slots[1].markColor}
	if icon.color.A != 0 && indicator.Width > 0 && indicator.Height > 0 {
		if icon.fontSize < 0 {
			// Use the caption's size when there is room, but do not generate
			// a mark smaller than the minimum readable logical size.
			const minMarkFontSize = 6
			room := min(indicator.Width, indicator.Height)
			icon.fontSize = 0
			if room >= minMarkFontSize {
				icon.fontSize = min(room, max(minMarkFontSize, style.FontSize))
			}
		}
		if icon.fontSize > 0 {
			icon.text, icon.size, err = measure.Fit(string(icons.IconCheck), icon.font, icon.fontSize, indicator.Width)
			if err != nil {
				return ui.Size{}, fmt.Errorf("widget: fit checkbox %q mark: %w", c.id, err)
			}
		}
	}

	next := checkboxCSSPaint{indicator: indicator, mark: icon, label: label}
	for i, s := range styles {
		background := s.BackgroundColor
		if i == 1 {
			background = s.SelectionColor
		}
		next.states[i] = checkboxPaintState{
			// An explicit CSS background takes precedence over the typed fallback.
			surface: slots[i].surface.WithBackground(background, s.BorderRadius, s.Gradient, s.Background),
			text:    s.TextColor, shadow: s.ShadowColor,
		}
	}
	if c.cssPaint == nil {
		c.cssPaint = new(checkboxCSSPaint)
	}
	*c.cssPaint = next
	c.style, c.width, c.height = style, row.Width, row.Height
	return size, nil
}

func (c *Checkbox) paintCSS(context *ui.PaintContext, row ui.Rect) {
	paint := c.cssPaint
	checked := c.state.Checked()
	state := paint.states[0]
	if checked {
		state = paint.states[1]
	}
	if c.style.Shadow != nil && paint.indicator.Width > 0 && paint.indicator.Height > 0 {
		background := context.Child(ui.Point{})
		background.SetClip(row)
		style := c.style
		style.ShadowColor = state.shadow
		style.paintRectShadow(background, paint.indicator)
		context.Append(background.Commands())
	}
	painter := surface.Painter{Context: context}
	if clip, ok := context.LocalClip(); ok {
		painter.EffectsClip = &clip
	}
	painter.Surface(paint.indicator, state.surface)
	if checked {
		paint.mark.paint(context, true)
	}
	label := paint.label
	label.color = state.text
	if label.color.A != 0 {
		label.paint(context, false)
	}
}
