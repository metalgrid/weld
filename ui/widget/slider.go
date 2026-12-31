package widget

import (
	"errors"
	"math"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/presentation"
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
	bindingSlot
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
	thumb       ui.Rect // Thumb at the minimum value, in content coordinates.
	cssPaint    sliderCSSPaint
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
	if scoped, ok := presentation.TakeLayoutStyle(s, context); ok {
		return s.layout(context, constraints, nil, &scoped)
	}
	return s.layout(context, constraints, nil, nil)
}

// LayoutResolved lays out the slider with a complete style, bypassing
// the file theme without changing constructor defaults or selector metadata.
func (s *Slider) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return s.layout(context, constraints, &style, nil)
}

func (s *Slider) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style, scoped *presentation.LayoutStyle) (ui.Size, error) {
	if s.state == nil {
		return ui.Size{}, errors.New("widget: slider state is required")
	}
	if err := s.validateRange(); err != nil {
		return ui.Size{}, err
	}
	var (
		style   Style
		binding presentation.Binding
		err     error
	)
	switch {
	case scoped != nil:
		binding = scoped.Binding
		style, err = s.resolveScopedHostStyle(s.ID(), *scoped)
	case resolved != nil:
		style, err = resolved.resolvedCopy()
	case s.hostBinding != nil:
		style, binding, err = s.resolveHostAndParts(context, s, false)
	default:
		style, err = s.defaultStyle.resolvedCopy()
	}
	if err != nil {
		return ui.Size{}, err
	}

	css := newSliderCSS(binding, style)
	preferred := css.preferred
	if !finite(preferred.Width) || !finite(preferred.Height) {
		return ui.Size{}, errors.New("widget: slider preferred size must be finite")
	}
	size := style.outerSize(preferred.Constrain(style.contentConstraints(constraints))).Constrain(constraints)
	insets := style.layoutInsets()
	width, height := max(0, size.Width-insets.Horizontal()), max(0, size.Height-insets.Vertical())
	if !finite(size.Width) || !finite(size.Height) || !finite(width) || !finite(height) {
		return ui.Size{}, errors.New("widget: slider layout size must be finite")
	}
	var track, thumb ui.Rect
	if css.paint.fitted {
		padX := min(style.Padding, width/2)
		innerWidth := width - 2*padX
		thumbHeight := min(css.thumb.Height, height)
		if innerWidth == 0 && width > 0 && css.thumb.Width > 0 && thumbHeight > 0 {
			host := binding.Slots(presentation.Host)
			if host.Pixels("padding-left", -1) < 0 && host.Pixels("padding-right", -1) < 0 {
				// Default padding gives way to the thumb when it would leave no room at all.
				innerWidth = min(css.thumb.Width, width)
				padX = (width - innerWidth) / 2
			}
		}
		thumbWidth := min(css.thumb.Width, innerWidth)
		trackHeight := min(css.trackHeight, height)
		track = ui.Rect{
			X:      padX + thumbWidth/2,
			Y:      (height - trackHeight) / 2,
			Width:  innerWidth - thumbWidth,
			Height: trackHeight,
		}
		thumb = ui.Rect{X: padX, Y: (height - thumbHeight) / 2, Width: thumbWidth, Height: thumbHeight}
	} else {
		// Plain paint clips the original parts rather than shrinking them.
		indicator := style.IndicatorSize
		trackHeight := min(indicator, 4)
		track = ui.Rect{
			X:      style.Padding + indicator/2,
			Y:      (height - trackHeight) / 2,
			Width:  max(0, width-2*style.Padding-indicator),
			Height: trackHeight,
		}
	}

	// Publish the paint and pointer geometry together, only after layout succeeds.
	s.style, s.width, s.height, s.track, s.thumb = style, width, height, track, thumb
	s.trackColors = newPartColors(binding, "track")
	s.rangeColors = newPartColors(binding, "range")
	s.thumbColors = newPartColors(binding, "thumb")
	s.cssPaint = css.paint
	return size, nil
}

func (s *Slider) position() (fraction, travel float32) {
	if s.max > s.min {
		f := (float64(s.normalize(s.state.Value())) - float64(s.min)) / (float64(s.max) - float64(s.min))
		return float32(f), float32(float64(s.track.Width) * f)
	}
	return 0, 0
}

func (s *Slider) thumbAt(travel float32) ui.Rect {
	if s.cssPaint.fitted {
		thumb := s.thumb
		thumb.X += travel
		return thumb
	}
	indicator := max(0, s.style.IndicatorSize)
	return ui.Rect{
		X: s.track.X + travel - indicator/2, Y: s.track.Y + s.track.Height/2 - indicator/2,
		Width: indicator, Height: indicator,
	}
}

func (s *Slider) rangeAt(fraction, travel float32) ui.Rect {
	if s.cssPaint.fitted {
		fill := s.cssPaint.fillBox(s.track)
		fill.Width *= fraction
		return fill
	}
	fill := s.track
	fill.Width = travel
	return fill
}

// Paint emits the track, selected portion, and thumb at the live value.
func (s *Slider) Paint(context *ui.PaintContext) {
	fraction, travel := s.position()
	thumb := s.thumbAt(travel)
	content := context.Child(s.style.contentOrigin())
	// Surface effects may extend beyond the row, but not the inherited viewport.
	var effectsClip *ui.Rect
	if clip, ok := content.LocalClip(); ok {
		effectsClip = &clip
	}
	if !s.cssPaint.fitted {
		content.SetClip(ui.Rect{Width: s.width, Height: s.height})
	}
	if s.cssPaint.enabled() {
		s.paintCSS(content, thumb, s.rangeAt(fraction, travel), effectsClip)
	} else {
		s.paintPlain(content, thumb, travel)
	}
	context.Append(content.Commands())
}

func (s *Slider) paintPlain(context *ui.PaintContext, thumb ui.Rect, travel float32) {
	onTrack := context.Child(ui.Point{X: s.track.X, Y: s.track.Y})
	s.trackColors.paintFill(onTrack, ui.Rect{Width: s.track.Width, Height: s.track.Height}, s.style, s.style.BackgroundColor)
	if travel > 0 {
		s.rangeColors.paintFill(onTrack, ui.Rect{Width: travel, Height: s.track.Height}, s.style, s.style.SelectionColor)
	}
	context.Append(onTrack.Commands())

	onThumb := context.Child(ui.Point{X: thumb.X, Y: thumb.Y})
	s.thumbColors.paintFill(onThumb, ui.Rect{Width: thumb.Width, Height: thumb.Height}, s.style, s.style.SelectionColor)
	context.Append(onThumb.Commands())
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
		if capture := editor.Capture(context); capture != nil {
			// The down can move the thumb away from the original hit.
			capture.Cursor = editor.CaptureCursor(s.CursorAt(event.Pointer))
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
