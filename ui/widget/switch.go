package widget

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/ui"
)

// SwitchState stores whether a switch is checked outside its element.
type SwitchState struct {
	checked bool
}

// NewSwitchState creates an unchecked switch state.
func NewSwitchState() *SwitchState {
	return &SwitchState{}
}

// Checked reports whether the switch is checked.
func (s *SwitchState) Checked() bool {
	return s != nil && s.checked
}

// SetChecked changes the checked state.
func (s *SwitchState) SetChecked(checked bool) {
	if s != nil {
		s.checked = checked
	}
}

// Toggle flips the checked state.
func (s *SwitchState) Toggle() {
	if s != nil {
		s.checked = !s.checked
	}
}

// Switch is an element that toggles shared state and notifies its callback.
// A nil callback still allows the state to change.
//
// Keep the pointer returned by NewSwitch; do not copy a Switch after first use.
// Multiple distinct switches may share a *SwitchState.
type Switch struct {
	styleMetadata
	bindingSlot
	accessibleName *string

	id       ui.ID
	label    string
	state    *SwitchState
	style    Style
	onChange func(bool)
	width    float32
	height   float32
	textSize ui.Size
	track    ui.Size
	laidOut  bool
	cssPaint *switchCSSPaint

	// Paint uses the binding and interaction from the last successful layout,
	// even if a different host is now attached.
	paintBinding     *hostCSSBinding
	paintInteraction presentation.State
	transitionPaint  presentation.Binding
}

// NewSwitch retains shared state so reconstructed switches observe the same
// checked value. A nil state is rejected during layout.
func NewSwitch(id ui.ID, label string, state *SwitchState, style Style, onChange func(bool)) *Switch {
	return &Switch{id: id, label: label, state: state, onChange: onChange, typeName: "switch", defaultStyle: style}
}

// ID provides the stable routing key used for event targets and focus.
func (s *Switch) ID() ui.ID {
	return s.id
}

// TabStop reports that this control participates in keyboard focus traversal.
func (*Switch) TabStop() bool { return true }

// Layout requires non-nil switch state. It leaves the last successful layout
// intact if style resolution, measurement, or track validation fails.
func (s *Switch) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return s.layout(context, constraints, nil)
}

// LayoutResolved lays out the switch with a complete style, bypassing CSS.
// Paint uses that style until a successful Layout restores the usual CSS path.
func (s *Switch) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return s.layout(context, constraints, &style)
}

func (s *Switch) checkedForStyle() (bool, error) {
	if s.state == nil {
		return false, errors.New("widget: switch state is required")
	}
	return s.state.Checked(), nil
}

func (s *Switch) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style) (ui.Size, error) {
	checked, err := s.checkedForStyle()
	if err != nil {
		return ui.Size{}, err
	}
	if resolved == nil {
		if scoped, ok := presentation.TakeLayoutStyle(s, context); ok {
			return s.layoutScopedCSS(context, constraints, checked, scoped)
		}
	}
	var style Style
	var interaction presentation.State
	var paintBinding *hostCSSBinding
	var binding presentation.Binding
	switch {
	case resolved != nil:
		style, err = resolved.resolvedCopy()
		if err != nil {
			return ui.Size{}, err
		}
	case s.hostBinding != nil:
		host := s.hostBinding
		interaction = s.interactionState()
		state := interaction | checkedState(checked)
		frame := host.frame()
		binding, err = host.lookup(frame, state)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: resolve switch style %.32q: %w", s.id, err)
		}
		// Paint can flip the checked bit without laying out again.
		other, err := host.lookup(frame, state^presentation.Checked)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: resolve switch paint pair %.32q: %w", s.id, err)
		}
		defaults := host.defaultStyle(s.defaultStyle)
		style, err = defaults.withHostSlots(binding.Slots(presentation.Host))
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: resolve switch style %.32q: %w", s.id, err)
		}
		// Paint reads colors and gradients live. Keep their constructor
		// fallbacks here, but retain the resolved shadow geometry for layout.
		style = style.withSwitchPaintDefaults(defaults)
		slots := switchSlots(binding)
		if slots.decorated() || switchSlots(other).decorated() {
			return s.layoutCSS(context, constraints, style, binding, host, interaction, nil)
		}
		paintBinding = host
	default:
		style = s.defaultStyle.clone()
		if err := style.validate(); err != nil {
			return ui.Size{}, err
		}
	}
	textSize, err := context.MeasureText(s.label, style.FontPath, style.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure switch %q: %w", s.id, err)
	}
	trackHeight := max(style.IndicatorSize, textSize.Height)
	track := ui.Size{Width: 2 * trackHeight, Height: trackHeight}
	contentSize := ui.Size{
		Width:  2*style.Padding + track.Width + style.ItemGap + textSize.Width,
		Height: 2*style.Padding + track.Height,
	}
	if !finiteDimension(contentSize.Width) || !finiteDimension(contentSize.Height) || !finiteDimension(textSize.Height) {
		return ui.Size{}, fmt.Errorf("widget: switch %q geometry must be finite", s.id)
	}
	if err := style.validateSwitchTrackHeight(trackHeight); err != nil {
		return ui.Size{}, fmt.Errorf("widget: switch %q track height %g: %w", s.id, trackHeight, err)
	}
	size, row := choiceRow(style, constraints, contentSize)
	s.commitLayout(style, row, paintBinding, interaction)
	s.transitionPaint = binding
	if paintBinding != nil {
		s.transitionPaint = paintBinding.animatePaint(context, binding, trackHeight/2, true)
	}
	s.textSize, s.track, s.cssPaint = textSize, track, nil
	return size, nil
}

func (s *Switch) commitLayout(style Style, row ui.Rect, binding *hostCSSBinding, interaction presentation.State) {
	s.style, s.width, s.height = style, row.Width, row.Height
	s.paintBinding, s.paintInteraction, s.laidOut = binding, interaction, true
}

// Both plain parts use half the full track height as their radius, even when clipped.
func (s Style) validateSwitchTrackHeight(height float32) error {
	radius := height / 2
	// An image replaces the rounded fill, but not a shadow that inherits its radius.
	if !s.hasBackgroundImage() {
		if err := (ui.RoundedRect{Radius: radius}).Validate(); err != nil {
			return err
		}
	}
	if s.Shadow != nil && s.Shadow.Radius == 0 {
		return s.shadowForPaint(radius).Validate()
	}
	return nil
}

// Paint emits the track, thumb, and label after a successful layout. The
// thumb position, colors, and gradient reflect the external checked state.
// Compiled paint values use the interaction state of the last layout. The
// host shadow keeps its laid-out offset, blur, and spread.
func (s *Switch) Paint(context *ui.PaintContext) {
	if !s.laidOut {
		return
	}
	origin := s.style.contentOrigin()
	contentContext := context.Child(origin)
	borderBox := ui.Rect{Width: s.width, Height: s.height}
	contentContext.ReportAccessibilityBounds(s.id, borderBox)
	if s.cssPaint != nil {
		s.paintCSS(contentContext, borderBox)
		context.Append(contentContext.Commands())
		return
	}
	contentContext.SetClip(borderBox)
	checked := s.state.Checked()
	track, thumb := s.trackAndThumb(checked)
	trackContext := contentContext.Child(ui.Point{X: track.X, Y: track.Y})
	trackColor := s.style.BackgroundColor
	if checked {
		trackColor = s.style.SelectionColor
	}
	thumbColor, textColor := s.style.TextColor, s.style.TextColor
	partStyle := s.style
	partStyle.BorderRadius = track.Height / 2
	trackRadius := partStyle.BorderRadius
	var layers surface.Style
	if b := s.paintBinding; b != nil {
		// Layout checked both states, and the registry is fixed across publications.
		normal, _ := b.frame().Lookup(b.key, s.paintInteraction|checkedState(checked))
		binding := normal.WithSamples(s.transitionPaint)
		host := binding.Slots(presentation.Host)
		if binding != normal {
			// Plain paint uses typed track fills and a capsule unless motion
			// actively samples those properties.
			if checked && binding.HostPropertySampled("selection-color") {
				trackColor = host.RGBA("selection-color")
			}
			if binding.HostPropertySampled("background-color") {
				trackColor = host.RGBA("background-color")
			}
			if binding.HostPropertySampled("border-radius") {
				trackRadius = min(trackRadius, host.Pixels("border-radius", trackRadius))
			}
			layers = binding.PlainSwitchSurface()
		}
		trackSlots, _ := binding.PartSlots("track")
		thumbSlots, _ := binding.PartSlots("thumb")
		if color, ok := host.Color("color"); ok {
			textColor = color
		}
		if color, ok := trackSlots.Color("background-color"); ok {
			trackColor = color
		}
		if color, ok := binding.Slots(presentation.Mark).Color("background-color"); ok {
			thumbColor = color
		}
		if color, ok := thumbSlots.Color("background-color"); ok {
			thumbColor = color
		}
		if gradient, ok := host.Gradient(); ok {
			partStyle.Gradient = gradient
		}
		if color, ok := host.Color("shadow-color"); ok {
			partStyle.ShadowColor = color
		}
	}
	trackStyle := partStyle
	trackStyle.BorderRadius = trackRadius
	trackBox := ui.Rect{Width: track.Width, Height: track.Height}
	if layers.HasLayers() {
		trackStyle.paintRectShadow(trackContext, trackBox)
		skin := layers.WithBackground(ui.Color{}, trackRadius, nil, nil)
		painter := surface.Painter{Context: trackContext}
		// Use the inherited viewport for CSS effects, not the plain row clip.
		if clip, ok := context.LocalClip(); ok {
			clip.X -= origin.X + track.X
			clip.Y -= origin.Y + track.Y
			painter.EffectsClip = &clip
		}
		painter.Surface(trackBox, skin.WithSwitchTrackPaint(layers, trackColor, trackStyle.Gradient, trackStyle.Background))
	} else {
		trackStyle.paintRect(trackContext, trackBox, trackColor)
	}
	contentContext.Append(trackContext.Commands())

	thumbContext := contentContext.Child(ui.Point{X: thumb.X, Y: thumb.Y})
	partStyle.paintRect(thumbContext, ui.Rect{Width: thumb.Width, Height: thumb.Height}, thumbColor)
	contentContext.Append(thumbContext.Commands())

	labelContext := contentContext.Child(ui.Point{
		X: s.style.Padding + track.Width + s.style.ItemGap,
		Y: (s.height - s.textSize.Height) / 2,
	})
	labelContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: s.textSize.Width, Height: s.textSize.Height},
		Color:    textColor,
		Text:     s.label,
		FontPath: s.style.FontPath,
		FontSize: s.style.FontSize,
	})
	contentContext.Append(labelContext.Commands())
	context.Append(contentContext.Commands())
}

func (s *Switch) trackAndThumb(checked bool) (ui.Rect, ui.Rect) {
	if p := s.cssPaint; p != nil {
		if checked {
			return p.track, p.thumb[1]
		}
		return p.track, p.thumb[0]
	}
	track := ui.Rect{X: s.style.Padding, Y: (s.height - s.track.Height) / 2, Width: s.track.Width, Height: s.track.Height}
	thumb := ui.Rect{X: track.X, Y: track.Y, Width: track.Height, Height: track.Height}
	if checked {
		thumb.X += track.Width - thumb.Width
	}
	return track, thumb
}

// HandleEvent toggles on pointer up, Space, or Enter and reports focus
// failures on pointer down. Events for other targets or a nil state are ignored.
func (s *Switch) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != s.id || s.state == nil {
		return false
	}
	switch event.Type {
	case ui.EventPointerDown:
		return context.Focus(s.id) == nil
	case ui.EventPointerUp:
		s.state.Toggle()
		if s.onChange != nil {
			s.onChange(s.state.Checked())
		}
		return true
	case ui.EventKeyDown:
		if event.Key != " " && event.Key != "Space" && event.Key != "Enter" {
			return false
		}
		s.state.Toggle()
		if s.onChange != nil {
			s.onChange(s.state.Checked())
		}
		return true
	}
	return false
}
