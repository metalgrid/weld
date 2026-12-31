package widget

import (
	"fmt"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
)

type switchCSSSlots struct {
	width, height, minRowHeight, radius float32
	surface                             surface.Style
	thumbInset                          ui.Edges
	hasMark                             bool
}

func switchSlots(binding presentation.Binding) switchCSSSlots {
	host, mark := binding.Slots(presentation.Host), binding.Slots(presentation.Mark)
	inset, hasInset := paddingFromSlots(mark, ui.Edges{})
	_, hasColor := mark.Color("background-color")
	return switchCSSSlots{
		width: host.Pixels("width", -1), height: host.Pixels("height", -1), minRowHeight: host.Pixels("min-height", -1),
		radius: host.Pixels("border-radius", -1), surface: binding.Surface(), thumbInset: inset, hasMark: hasInset || hasColor,
	}
}

func (s switchCSSSlots) decorated() bool {
	// The original host gradient/shadow and named fills alone do not opt in.
	return s.width >= 0 || s.height >= 0 || s.minRowHeight >= 0 || s.hasMark || s.surface.HasLayers()
}

func (s switchCSSSlots) preferredTrack(fallbackHeight float32) ui.Size {
	h := s.height
	if h < 0 {
		h = fallbackHeight
	}
	w := s.width
	if w < 0 {
		w = 2 * h
	}
	return ui.Size{Width: w, Height: h}
}

func (s switchCSSSlots) trackRadius(track ui.Rect) float32 {
	radius := min(track.Width, track.Height) / 2
	if s.radius >= 0 {
		radius = min(radius, s.radius)
	}
	return radius
}

func (s switchCSSSlots) thumb(track ui.Rect, checked bool) ui.Rect {
	inset := s.thumbInset
	w := max(0, track.Width-inset.Horizontal())
	h := max(0, track.Height-inset.Vertical())
	diameter := min(w, h)
	x := track.X + inset.Left
	if checked {
		x += w - diameter
	}
	return ui.Rect{X: x, Y: track.Y + inset.Top + (h-diameter)/2, Width: diameter, Height: diameter}
}

func (s switchCSSSlots) validateParts(style Style, track, thumb ui.Rect) error {
	for _, part := range [...]struct {
		box    ui.Rect
		radius float32
	}{{track, s.trackRadius(track)}, {thumb, thumb.Height / 2}} {
		if part.box.Width <= 0 || part.box.Height <= 0 {
			continue
		}
		if !style.hasBackgroundImage() {
			if err := (ui.RoundedRect{Radius: part.radius}).Validate(); err != nil {
				return err
			}
		}
		if style.Shadow != nil && style.Shadow.Radius == 0 {
			if err := style.shadowForPaint(part.radius).Validate(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s Style) validateSwitchBinding(binding, other presentation.Binding) error {
	slots := switchSlots(binding)
	if !slots.decorated() && !switchSlots(other).decorated() {
		// Text may make the actual track taller; Layout checks again.
		return s.validateSwitchTrackHeight(s.IndicatorSize)
	}
	size := slots.preferredTrack(s.IndicatorSize)
	track := ui.Rect{Width: size.Width, Height: size.Height}
	return slots.validateParts(s, track, slots.thumb(track, false))
}

type switchCSSPaint struct {
	scoped      [2]presentation.Binding
	track       ui.Rect
	thumb       [2]ui.Rect
	trackRadius float32
	surface     surface.Style
	label       choiceText
}

func (s *Switch) layoutScopedCSS(context *ui.LayoutContext, constraints ui.Constraints, checked bool, scoped presentation.LayoutStyle) (ui.Size, error) {
	if scoped.Choice == nil {
		return ui.Size{}, fmt.Errorf("widget: scoped switch %q layout requires choice bindings", s.id)
	}
	active := 0
	if checked {
		active = 1
	}
	scoped.Binding = scoped.Choice.Bindings[active]
	style, err := s.resolveScopedHostStyle(s.id, scoped)
	if err != nil {
		return ui.Size{}, err
	}
	activeBinding := scoped.Binding
	scoped.Binding = scoped.Choice.Bindings[1-active]
	if _, err := s.resolveScopedHostStyle(s.id, scoped); err != nil {
		return ui.Size{}, err
	}
	defaults := s.defaultStyle
	defaults.TextColor = scoped.TextColorFallback
	style = style.withSwitchPaintDefaults(defaults)
	return s.layoutCSS(context, constraints, style, activeBinding, nil, 0, scoped.Choice)
}

func (s Style) withSwitchPaintDefaults(defaults Style) Style {
	s.TextColor = defaults.TextColor
	s.BackgroundColor = defaults.BackgroundColor
	s.SelectionColor = defaults.SelectionColor
	s.ShadowColor = defaults.ShadowColor
	s.Gradient = nil
	if defaults.Gradient != nil {
		s.Gradient = new(*defaults.Gradient)
	}
	return s
}

func (s *Switch) layoutCSS(context *ui.LayoutContext, constraints ui.Constraints, style Style,
	active presentation.Binding, binding *hostCSSBinding, interaction presentation.State, scoped *presentation.ChoiceLayoutStyle) (ui.Size, error) {
	caption := s.label
	if scoped != nil {
		caption = scoped.Caption
	}
	textSize, err := context.MeasureText(caption, style.FontPath, style.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure switch %q: %w", s.id, err)
	}
	slots := switchSlots(active)
	preferred := slots.preferredTrack(max(style.IndicatorSize, textSize.Height))
	natural := ui.Size{
		Width:  2*style.Padding + preferred.Width + style.ItemGap + textSize.Width,
		Height: max(slots.minRowHeight, 2*style.Padding+max(preferred.Height, textSize.Height)),
	}
	if !finiteDimension(natural.Width) || !finiteDimension(natural.Height) || !finiteDimension(textSize.Height) {
		return ui.Size{}, fmt.Errorf("widget: switch %q geometry must be finite", s.id)
	}
	size, row := choiceRow(style, constraints, natural)
	track, labelBox := choiceBoxes(row, preferred, style.Padding, style.ItemGap)
	if binding != nil && active.HasTransitions() {
		// A missing switch radius means a capsule, not the constructor radius.
		active = binding.animatePaint(context, active, min(track.Width, track.Height)/2, false)
		slots = switchSlots(active)
	}
	thumb := slots.thumb(track, false)
	if err := slots.validateParts(style, track, thumb); err != nil {
		return ui.Size{}, fmt.Errorf("widget: switch %q parts: %w", s.id, err)
	}
	label := choiceText{box: labelBox, caption: caption, font: style.FontPath, fontSize: style.FontSize}
	if labelBox.Width > 0 && labelBox.Height > 0 {
		label.text, label.size, err = textfit.Measurer(context.MeasureText).FitMeasured(caption, label.font, label.fontSize, labelBox.Width, textSize)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: fit switch %q label: %w", s.id, err)
		}
	}
	trackRadius := slots.trackRadius(track)
	if s.cssPaint == nil {
		s.cssPaint = new(switchCSSPaint)
	}
	*s.cssPaint = switchCSSPaint{
		track: track, thumb: [2]ui.Rect{thumb, slots.thumb(track, true)}, trackRadius: trackRadius,
		surface: slots.surface.WithBackground(ui.Color{}, trackRadius, nil, nil), label: label,
	}
	if scoped != nil {
		s.cssPaint.scoped = scoped.Bindings
	}
	s.transitionPaint = active
	s.commitLayout(style, row, binding, interaction)
	return size, nil
}

func (s *Switch) paintCSS(context *ui.PaintContext, row ui.Rect) {
	paint, checked := s.cssPaint, s.state.Checked()
	style := s.style
	var binding presentation.Binding
	if b := s.paintBinding; b != nil {
		// Attached file themes keep paint values live without changing the last
		// layout's geometry.
		binding, _ = b.frame().Lookup(b.key, s.paintInteraction|checkedState(checked))
		binding = binding.WithSamples(s.transitionPaint)
	} else {
		// Scoped layouts keep both states from the composing frame.
		binding = paint.scoped[0]
		if checked {
			binding = paint.scoped[1]
		}
	}
	host, mark := binding.Slots(presentation.Host), binding.Slots(presentation.Mark)
	trackSlots, _ := binding.PartSlots("track")
	thumbSlots, _ := binding.PartSlots("thumb")

	trackColor := style.BackgroundColor
	_, thumb := s.trackAndThumb(checked)
	if checked {
		trackColor = style.SelectionColor
		if color, ok := host.Color("selection-color"); ok {
			trackColor = color
		}
	}
	if color, ok := host.Color("background-color"); ok {
		trackColor = color
	}
	if color, ok := trackSlots.Color("background-color"); ok {
		trackColor = color
	}
	if color, ok := host.Color("color"); ok {
		style.TextColor = color
	}
	thumbColor := style.TextColor
	if color, ok := mark.Color("background-color"); ok {
		thumbColor = color
	}
	if color, ok := thumbSlots.Color("background-color"); ok {
		thumbColor = color
	}
	if color, ok := host.Color("shadow-color"); ok {
		style.ShadowColor = color
	}
	if gradient, ok := host.Gradient(); ok {
		style.Gradient = gradient
	}

	painter := surface.Painter{Context: context}
	if clip, ok := context.LocalClip(); ok {
		painter.EffectsClip = &clip
	}
	// Unlike viewport-clipped CSS effects, typed shadows use the old row clip.
	shadow := func(part ui.Rect, radius float32) {
		if style.Shadow == nil || part.Width <= 0 || part.Height <= 0 {
			return
		}
		clipped := context.Child(ui.Point{})
		clipped.SetClip(row)
		style.BorderRadius = radius
		style.paintRectShadow(clipped, part)
		context.Append(clipped.Commands())
	}
	shadow(paint.track, paint.trackRadius)
	if paint.track.Width > 0 && paint.track.Height > 0 {
		painter.Surface(paint.track, paint.surface.WithSwitchTrackPaint(binding.Surface(), trackColor, style.Gradient, style.Background))
	}
	shadow(thumb, thumb.Height/2)
	if thumb.Width > 0 && thumb.Height > 0 {
		if style.hasBackgroundImage() {
			context.Add(ui.PaintCommand{Type: ui.PaintNineTile, Rect: thumb, NineTile: new(*style.Background)})
		} else {
			painter.Solid(thumb, thumbColor, thumb.Height/2)
		}
	}
	label := paint.label
	if style.TextColor.A > 0 {
		label.color = style.TextColor
		label.paint(context, false)
	}
}
