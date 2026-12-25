package widget

import (
	"errors"
	"fmt"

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
}

// NewSwitch retains shared state so reconstructed switches observe the same
// checked value. A nil state is rejected during layout.
func NewSwitch(id ui.ID, label string, state *SwitchState, style Style, onChange func(bool)) *Switch {
	return &Switch{id: id, label: label, state: state, style: style, onChange: onChange, typeName: "switch", defaultStyle: style}
}

// ID provides the stable routing key used for event targets and focus.
func (s *Switch) ID() ui.ID {
	return s.id
}

func (s *Switch) trackSize() ui.Size {
	height := max(s.style.IndicatorSize, s.textSize.Height)
	return ui.Size{Width: 2 * height, Height: height}
}

// Layout requires non-nil switch state and returns style or measurement errors
// before caching the track and label dimensions.
func (s *Switch) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	if s.state == nil {
		return ui.Size{}, errors.New("widget: switch state is required")
	}
	if err := s.resolveStyle(context, s, &s.style); err != nil {
		return ui.Size{}, err
	}
	if err := s.style.validate(); err != nil {
		return ui.Size{}, err
	}
	contentConstraints := s.style.contentConstraints(constraints)
	textSize, err := context.MeasureText(s.label, s.style.FontPath, s.style.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure switch %q: %w", s.id, err)
	}
	s.textSize = textSize
	track := s.trackSize()
	contentSize := ui.Size{
		Width:  2*s.style.Padding + track.Width + s.style.ItemGap + textSize.Width,
		Height: 2*s.style.Padding + max(track.Height, textSize.Height),
	}.Constrain(contentConstraints)
	size := s.style.outerSize(contentSize).Constrain(constraints)
	insets := s.style.layoutInsets()
	s.width = max(0, size.Width-insets.Horizontal())
	s.height = max(0, size.Height-insets.Vertical())
	return size, nil
}

func (s *Switch) paintPart(context *ui.PaintContext, rect ui.Rect, color ui.Color) {
	style := s.style
	style.BorderRadius = rect.Height / 2
	style.paintRect(context, rect, color)
}

// Paint emits a rounded track, thumb, and label inside the content clip. The
// thumb position and track color reflect the external checked state.
func (s *Switch) Paint(context *ui.PaintContext) {
	contentContext := context.Child(s.style.contentOrigin())
	contentContext.SetClip(ui.Rect{Width: s.width, Height: s.height})
	track := s.trackSize()
	trackContext := contentContext.Child(ui.Point{
		X: s.style.Padding,
		Y: (s.height - track.Height) / 2,
	})
	color := s.style.BackgroundColor
	if s.state.Checked() {
		color = s.style.SelectionColor
	}
	s.paintPart(trackContext, ui.Rect{Width: track.Width, Height: track.Height}, color)
	contentContext.Append(trackContext.Commands())

	thumbContext := contentContext.Child(ui.Point{
		X: s.style.Padding,
		Y: (s.height - track.Height) / 2,
	})
	if s.state.Checked() {
		thumbContext = contentContext.Child(ui.Point{
			X: s.style.Padding + track.Width - track.Height,
			Y: (s.height - track.Height) / 2,
		})
	}
	s.paintPart(thumbContext, ui.Rect{Width: track.Height, Height: track.Height}, s.style.TextColor)
	contentContext.Append(thumbContext.Commands())

	labelContext := contentContext.Child(ui.Point{
		X: s.style.Padding + track.Width + s.style.ItemGap,
		Y: (s.height - s.textSize.Height) / 2,
	})
	labelContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: s.textSize.Width, Height: s.textSize.Height},
		Color:    s.style.TextColor,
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
