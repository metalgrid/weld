package widget

import (
	"errors"
	"math"

	"github.com/metalgrid/weld/ui"
)

// SliderState stores a slider value outside the element. Range and step are
// configuration for each Slider that observes the state.
type SliderState struct {
	value float32
}

// NewSliderState creates slider state with a zero value.
func NewSliderState() *SliderState {
	return &SliderState{}
}

// Value returns the current value, or zero for nil state.
func (s *SliderState) Value() float32 {
	if s == nil {
		return 0
	}
	return s.value
}

// SetValue replaces the current value. A Slider clamps and snaps the value
// when handling input or painting it.
func (s *SliderState) SetValue(value float32) {
	if s != nil {
		s.value = value
	}
}

// Slider is an element that changes shared numeric state through pointer
// dragging or keyboard input. Its range and step are fixed at construction.
type Slider struct {
	styleMetadata
	id          ui.ID
	state       *SliderState
	style       Style
	trackColors partColors
	rangeColors partColors
	thumbColors partColors
	onChange    func(float32)
	min         float32
	max         float32
	step        float32
	width       float32
	height      float32
	track       ui.Rect
	dragging    bool
}

// NewSlider creates a slider with persistent external state. The callback
// receives the clamped, step-aligned value whenever that value changes.
func NewSlider(id ui.ID, state *SliderState, min, max, step float32, style Style, onChange func(float32)) *Slider {
	return &Slider{
		id:           id,
		state:        state,
		style:        style,
		onChange:     onChange,
		min:          min,
		max:          max,
		step:         step,
		typeName:     "slider",
		defaultStyle: style,
	}
}

// ID provides the stable routing key used for event targets and focus.
func (s *Slider) ID() ui.ID {
	return s.id
}

// TabStop reports that this control participates in keyboard focus traversal.
func (*Slider) TabStop() bool { return true }

func (s *Slider) validateRange() error {
	var errs []error
	if !finite(s.min) {
		errs = append(errs, errors.New("widget: slider minimum must be finite"))
	}
	if !finite(s.max) {
		errs = append(errs, errors.New("widget: slider maximum must be finite"))
	}
	if finite(s.min) && finite(s.max) && s.min >= s.max {
		errs = append(errs, errors.New("widget: slider minimum must be less than maximum"))
	}
	if !finite(s.step) || s.step <= 0 {
		errs = append(errs, errors.New("widget: slider step must be positive and finite"))
	}
	return errors.Join(errs...)
}

func finite(value float32) bool {
	return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}

func (s *Slider) normalize(value float32) float32 {
	if math.IsNaN(float64(value)) {
		return s.min
	}
	value = max(s.min, min(s.max, value))
	if value == s.min || value == s.max {
		return value
	}
	offset := (float64(value) - float64(s.min)) / float64(s.step)
	normalized := float64(s.min) + math.Round(offset)*float64(s.step)
	normalized = max(float64(s.min), min(float64(s.max), normalized))
	return float32(normalized)
}

func (s *Slider) stepValue(value float32, direction int) float32 {
	if math.IsNaN(float64(value)) {
		value = s.min
	}
	value = max(s.min, min(s.max, value))
	offset := (float64(value) - float64(s.min)) / float64(s.step)
	steps := math.Floor(offset) + 1
	if direction < 0 {
		steps = math.Ceil(offset) - 1
	}
	return float32(float64(s.min) + steps*float64(s.step))
}

func (s *Slider) setValue(value float32) {
	value = s.normalize(value)
	if s.state.Value() == value {
		return
	}
	s.state.SetValue(value)
	if s.onChange != nil {
		s.onChange(value)
	}
}

// Layout validates state, range, and style before caching the geometry used
// for painting and pointer conversion.
func (s *Slider) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return s.layout(context, constraints, nil)
}

// LayoutResolved lays out the slider with a complete style, bypassing legacy
// CSS without changing the constructor defaults or selector metadata.
func (s *Slider) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return s.layout(context, constraints, &style)
}

func (s *Slider) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style) (ui.Size, error) {
	if s.state == nil {
		return ui.Size{}, errors.New("widget: slider state is required")
	}
	if err := s.validateRange(); err != nil {
		return ui.Size{}, err
	}
	var trackColors, rangeColors, thumbColors partColors
	if resolved == nil {
		binding, err := s.resolveStyleWithParts(context, s, &s.style)
		if err != nil {
			return ui.Size{}, err
		}
		if err := s.style.validate(); err != nil {
			return ui.Size{}, err
		}
		trackColors = newPartColors(binding, "track")
		rangeColors = newPartColors(binding, "range")
		thumbColors = newPartColors(binding, "thumb")
	} else {
		style, err := resolved.resolvedCopy()
		if err != nil {
			return ui.Size{}, err
		}
		s.style = style
	}
	contentConstraints := s.style.contentConstraints(constraints)
	thumb := max(0, s.style.IndicatorSize)
	contentSize := ui.Size{
		Width:  max(160, 4*thumb+2*s.style.Padding),
		Height: max(thumb, 4) + 2*s.style.Padding,
	}.Constrain(contentConstraints)
	size := s.style.outerSize(contentSize).Constrain(constraints)
	insets := s.style.layoutInsets()
	s.width = max(0, size.Width-insets.Horizontal())
	s.height = max(0, size.Height-insets.Vertical())
	trackWidth := max(0, s.width-2*s.style.Padding-thumb)
	trackHeight := min(thumb, 4)
	s.track = ui.Rect{
		X:      s.style.Padding + thumb/2,
		Y:      (s.height - trackHeight) / 2,
		Width:  trackWidth,
		Height: trackHeight,
	}
	s.trackColors, s.rangeColors, s.thumbColors = trackColors, rangeColors, thumbColors
	return size, nil
}

// Paint emits a track, the selected portion, and a thumb inside the content
// clip. The thumb position reflects the normalized external value.
func (s *Slider) Paint(context *ui.PaintContext) {
	contentContext := context.Child(s.style.contentOrigin())
	contentContext.SetClip(ui.Rect{Width: s.width, Height: s.height})
	trackContext := contentContext.Child(ui.Point{X: s.track.X, Y: s.track.Y})
	s.trackColors.paintFill(trackContext, ui.Rect{Width: s.track.Width, Height: s.track.Height}, s.style, s.style.BackgroundColor)
	contentContext.Append(trackContext.Commands())

	fraction := float64(0)
	if s.max > s.min {
		fraction = (float64(s.normalize(s.state.Value())) - float64(s.min)) / (float64(s.max) - float64(s.min))
	}
	fillWidth := float32(float64(s.track.Width) * fraction)
	if fillWidth > 0 {
		fillContext := contentContext.Child(ui.Point{X: s.track.X, Y: s.track.Y})
		s.rangeColors.paintFill(fillContext, ui.Rect{Width: fillWidth, Height: s.track.Height}, s.style, s.style.SelectionColor)
		contentContext.Append(fillContext.Commands())
	}
	thumb := max(0, s.style.IndicatorSize)
	thumbContext := contentContext.Child(ui.Point{
		X: s.track.X + fillWidth - thumb/2,
		Y: s.track.Y + s.track.Height/2 - thumb/2,
	})
	s.thumbColors.paintFill(thumbContext, ui.Rect{Width: thumb, Height: thumb}, s.style, s.style.SelectionColor)
	contentContext.Append(thumbContext.Commands())
	context.Append(contentContext.Commands())
}

func (s *Slider) updateFromPointer(pointer ui.Point) {
	pointer.X -= s.style.contentOrigin().X
	if s.track.Width <= 0 {
		s.setValue(s.min)
		return
	}
	fraction := (pointer.X - s.track.X) / s.track.Width
	if fraction <= 0 {
		s.setValue(s.min)
		return
	}
	if fraction >= 1 {
		s.setValue(s.max)
		return
	}
	value := float32(float64(s.min) + float64(fraction)*(float64(s.max)-float64(s.min)))
	s.setValue(value)
}

// HandleEvent focuses and updates on pointer down, continues dragging through
// pointer move and up, and supports arrows, Home, and End. Cancellation ends
// the drag without updating the value, even if the slider has been disabled.
func (s *Slider) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != s.id {
		return false
	}
	if event.Type == ui.EventPointerCancel {
		wasDragging := s.dragging
		s.dragging = false
		return wasDragging
	}
	if s.state == nil || s.validateRange() != nil {
		return false
	}
	switch event.Type {
	case ui.EventPointerDown:
		if context.Focus(s.id) != nil {
			return false
		}
		s.dragging = true
		s.updateFromPointer(event.Pointer)
		return true
	case ui.EventPointerMove:
		if !s.dragging {
			return false
		}
		s.updateFromPointer(event.Pointer)
		return true
	case ui.EventPointerUp:
		if !s.dragging {
			return false
		}
		s.dragging = false
		s.updateFromPointer(event.Pointer)
		return true
	case ui.EventKeyDown:
		current := s.state.Value()
		switch event.Key {
		case "ArrowLeft", "ArrowDown":
			s.setValue(s.stepValue(current, -1))
		case "ArrowRight", "ArrowUp":
			s.setValue(s.stepValue(current, 1))
		case "Home":
			s.setValue(s.min)
		case "End":
			s.setValue(s.max)
		default:
			return false
		}
		return true
	}
	return false
}
