package widget

import (
	"errors"
	"fmt"
	"strings"

	"github.com/metalgrid/weld/internal/presentation"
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
type Switch struct {
	styleMetadata
	id       ui.ID
	label    string
	state    *SwitchState
	style    Style
	onChange func(bool)
	width    float32
	height   float32
	textSize ui.Size
	track    ui.Size
	compiled *switchCSSBinding
	resolved bool
	laidOut  bool
}

// switchCSSBinding can be shared by switches using the same registered identity.
// The caller chooses that identity before layout. A bound switch uses constructor
// defaults and compiled values, not legacy styles. This private proof selects
// only checked or unchecked; it does not combine checked with interaction metadata.
type switchCSSBinding struct {
	bindings *presentation.Bindings
	key      string
}

func newSwitchCSSBinding(bindings *presentation.Bindings, key string) (*switchCSSBinding, error) {
	if bindings == nil {
		return nil, errors.New("widget: compiled switch requires presentation bindings")
	}
	frame, ok := bindings.Snapshot()
	if !ok {
		return nil, errors.New("widget: compiled switch requires a published CSS snapshot")
	}
	for _, state := range [...]presentation.State{0, presentation.Checked} {
		binding, ok := frame.Lookup(key, state)
		if !ok {
			if state == 0 {
				return nil, fmt.Errorf("widget: compiled switch key %.32q is not registered (%d bytes)", key, len(key))
			}
			return nil, fmt.Errorf("widget: compiled switch key %.32q is missing the checked state", key)
		}
		for _, part := range [...]string{"track", "thumb"} {
			if _, ok := binding.PartSlots(part); !ok {
				return nil, fmt.Errorf("widget: compiled switch key %.32q is missing part %q (checked=%t)", key, part, state == presentation.Checked)
			}
		}
	}
	return &switchCSSBinding{bindings: bindings, key: strings.Clone(key)}, nil
}

// snapshot selects the host and parts from one publication for a whole operation.
func (b *switchCSSBinding) snapshot(checked bool) presentation.Binding {
	var state presentation.State
	if checked {
		state = presentation.Checked
	}
	// Publications cannot disappear, and their registry was checked at binding time.
	frame, _ := b.bindings.Snapshot()
	binding, _ := frame.Lookup(b.key, state)
	return binding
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

// Layout requires non-nil switch state. It leaves the last successful layout
// intact if style resolution, measurement, or track validation fails.
func (s *Switch) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return s.layout(context, constraints, nil)
}

// LayoutResolved lays out the switch with a complete style, bypassing both CSS
// paths. Paint uses that style until Layout restores the usual CSS path.
func (s *Switch) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return s.layout(context, constraints, &style)
}

func (s *Switch) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style) (ui.Size, error) {
	if s.state == nil {
		return ui.Size{}, errors.New("widget: switch state is required")
	}
	var style Style
	switch {
	case resolved != nil:
		var err error
		style, err = resolved.resolvedCopy()
		if err != nil {
			return ui.Size{}, err
		}
	case s.compiled != nil:
		binding := s.compiled.snapshot(s.state.Checked())
		var err error
		style, err = s.defaultStyle.withHostSlots(binding.Slots(presentation.Host))
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: resolve switch style %q: %w", s.id, err)
		}
		// Paint reads the host label and named part colors live. Keep the
		// constructor fallbacks so a removed slot cannot expose an old color.
		style.TextColor = s.defaultStyle.TextColor
		style.BackgroundColor = s.defaultStyle.BackgroundColor
		style.SelectionColor = s.defaultStyle.SelectionColor
	default:
		if err := s.resolveStyle(context, s, &style); err != nil {
			return ui.Size{}, err
		}
		if err := style.validate(); err != nil {
			return ui.Size{}, err
		}
	}
	contentConstraints := style.contentConstraints(constraints)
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
	// An image replaces the rounded fill, but not a shadow that inherits its radius.
	// Both parts use half the full track height as their radius, even when clipped.
	radius := trackHeight / 2
	if !style.hasBackgroundImage() {
		if err := (ui.RoundedRect{Radius: radius}).Validate(); err != nil {
			return ui.Size{}, fmt.Errorf("widget: switch %q track height %g: %w", s.id, trackHeight, err)
		}
	}
	if style.Shadow != nil && style.Shadow.Radius == 0 {
		if err := style.shadowForPaint(radius).Validate(); err != nil {
			return ui.Size{}, fmt.Errorf("widget: switch %q track height %g: %w", s.id, trackHeight, err)
		}
	}
	size := style.outerSize(contentSize.Constrain(contentConstraints)).Constrain(constraints)
	insets := style.layoutInsets()

	s.style = style
	s.resolved = resolved != nil
	s.textSize = textSize
	s.track = track
	s.width = max(0, size.Width-insets.Horizontal())
	s.height = max(0, size.Height-insets.Vertical())
	s.laidOut = true
	return size, nil
}

func (s *Switch) paintPart(context *ui.PaintContext, rect ui.Rect, color ui.Color) {
	style := s.style
	style.BorderRadius = rect.Height / 2
	style.paintRect(context, rect, color)
}

// Paint emits the track, thumb, and label after a successful layout. The
// thumb position and colors reflect the external checked state. Compiled paint
// values are live; track dimensions and label gap come from the last layout.
func (s *Switch) Paint(context *ui.PaintContext) {
	if !s.laidOut {
		return
	}
	contentContext := context.Child(s.style.contentOrigin())
	contentContext.SetClip(ui.Rect{Width: s.width, Height: s.height})
	track := s.track
	trackContext := contentContext.Child(ui.Point{
		X: s.style.Padding,
		Y: (s.height - track.Height) / 2,
	})
	checked := s.state.Checked()
	trackColor := s.style.BackgroundColor
	if checked {
		trackColor = s.style.SelectionColor
	}
	thumbColor, textColor := s.style.TextColor, s.style.TextColor
	if s.compiled != nil && !s.resolved {
		binding := s.compiled.snapshot(checked)
		host := binding.Slots(presentation.Host)
		trackStyle, _ := binding.PartSlots("track")
		thumb, _ := binding.PartSlots("thumb")
		if color, ok := host.Color("color"); ok {
			textColor = color
		}
		if color, ok := trackStyle.Color("background-color"); ok {
			trackColor = color
		}
		if color, ok := thumb.Color("background-color"); ok {
			thumbColor = color
		}
	}
	s.paintPart(trackContext, ui.Rect{Width: track.Width, Height: track.Height}, trackColor)
	contentContext.Append(trackContext.Commands())

	thumbContext := contentContext.Child(ui.Point{
		X: s.style.Padding,
		Y: (s.height - track.Height) / 2,
	})
	if checked {
		thumbContext = contentContext.Child(ui.Point{
			X: s.style.Padding + track.Width - track.Height,
			Y: (s.height - track.Height) / 2,
		})
	}
	s.paintPart(thumbContext, ui.Rect{Width: track.Height, Height: track.Height}, thumbColor)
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
