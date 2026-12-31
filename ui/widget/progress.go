package widget

import (
	"errors"
	"fmt"
	"math"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/ui"
)

// ProgressState stores a normalized progress value that one or more bars can
// display. The zero value represents empty progress. Use it only on the UI thread.
type ProgressState struct {
	value float32
}

// NewProgressState creates empty progress state.
func NewProgressState() *ProgressState {
	return &ProgressState{}
}

// Value returns the current normalized value, or zero for nil state.
func (s *ProgressState) Value() float32 {
	if s == nil {
		return 0
	}
	return s.value
}

// SetValue replaces the current value, normalized as in NewProgressBar.
// It does nothing for nil state. Bars use the new value the next time they
// paint, without another layout.
func (s *ProgressState) SetValue(value float32) {
	if s != nil {
		s.value = clampProgressValue(value)
	}
}

// ProgressBar displays a normalized progress value, either fixed at
// construction or read from shared ProgressState.
type ProgressBar struct {
	styleMetadata
	bindingSlot
	id    ui.ID
	value float32
	state *ProgressState
	paint progressPaint
}

type progressPaint struct {
	style                    Style
	trackColors, rangeColors partColors
	track                    surface.Style
	fill                     surface.Fill
	decoratedTrack           bool
	box                      ui.Rect
}

// NewProgressBar creates a progress bar with a fixed value normalized to [0, 1].
// Negative values (including negative infinity) and NaN clamp to zero. Values
// above one (including positive infinity) clamp to one.
func NewProgressBar(id ui.ID, value float32, style Style) *ProgressBar {
	bar := NewProgressBarWithState(id, nil, style)
	bar.value = clampProgressValue(value)
	return bar
}

// NewProgressBarWithState creates a progress bar that displays the current
// value of shared state. Nil state displays zero.
func NewProgressBarWithState(id ui.ID, state *ProgressState, style Style) *ProgressBar {
	return &ProgressBar{
		id:           id,
		state:        state,
		typeName:     "progress-bar",
		defaultStyle: style,
	}
}

// Value returns the current normalized progress, or zero for a nil bar.
func (p *ProgressBar) Value() float32 {
	if p == nil {
		return 0
	}
	if p.state != nil {
		return p.state.Value()
	}
	return p.value
}

func clampProgressValue(value float32) float32 {
	if math.IsNaN(float64(value)) || math.IsInf(float64(value), -1) || value < 0 {
		return 0
	}
	if math.IsInf(float64(value), 1) || value > 1 {
		return 1
	}
	return value
}

// ID provides the stable routing key used for event targets and focus.
func (p *ProgressBar) ID() ui.ID {
	return p.id
}

// Layout commits the bar's geometry and paint on success. File theme width
// and height are preferred border-box sizes, subject to parent constraints.
// Auto uses the typed defaults: 120 units by the indicator size, plus padding.
func (p *ProgressBar) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	if scoped, ok := presentation.TakeLayoutStyle(p, context); ok {
		return p.layout(context, constraints, nil, &scoped)
	}
	return p.layout(context, constraints, nil, nil)
}

// LayoutResolved lays out the progress bar with a complete style, bypassing
// the file theme without changing constructor defaults or selector metadata.
func (p *ProgressBar) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return p.layout(context, constraints, &style, nil)
}

func (p *ProgressBar) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style, scoped *presentation.LayoutStyle) (ui.Size, error) {
	if err := p.validateConstraints(constraints); err != nil {
		return ui.Size{}, err
	}
	var paint progressPaint
	width, height := float32(-1), float32(-1)
	var binding presentation.Binding
	var err error
	switch {
	case scoped != nil:
		binding = scoped.Binding
		paint.style, err = p.resolveScopedHostStyle(p.ID(), *scoped)
	case resolved != nil:
		paint.style, err = resolved.resolvedCopy()
	default:
		binding, err = p.resolveStyleWithParts(context, p, &paint.style)
	}
	if err != nil {
		return ui.Size{}, err
	}
	if resolved == nil {
		if err := p.validateStyle(paint.style); err != nil {
			return ui.Size{}, err
		}
		host := binding.Slots(presentation.Host)
		width, height = host.Pixels("width", -1), host.Pixels("height", -1)
		paint.trackColors = newPartColors(binding, "track")
		paint.rangeColors = newPartColors(binding, "range")
		paint.track = binding.Surface()
		paint.decoratedTrack = paint.track.HasLayers()
		if paint.decoratedTrack {
			s := paint.style
			paint.track = paint.track.WithBackground(s.BackgroundColor, s.BorderRadius, s.Gradient, s.Background)
			if paint.trackColors.hasFill {
				paint.track = paint.track.WithSolidBackground(paint.trackColors.fill)
			}
		}
		if !paint.rangeColors.hasFill {
			paint.fill = binding.Fill()
		}
	}

	s := paint.style
	preferred := ui.Size{Width: 120 + 2*s.Padding, Height: s.IndicatorSize + 2*s.Padding}
	if width >= 0 {
		preferred.Width = width
	}
	if height >= 0 {
		preferred.Height = height
	}
	size := s.outerSize(preferred.Constrain(s.contentConstraints(constraints))).Constrain(constraints)
	insets := s.layoutInsets()
	paint.box = ui.Rect{Width: max(0, size.Width-insets.Horizontal()), Height: max(0, size.Height-insets.Vertical())}
	p.paint = paint
	return size, nil
}

func (p *ProgressBar) validateConstraints(constraints ui.Constraints) error {
	var errs []error
	dimensions := []struct {
		name  string
		value float32
	}{
		{name: "minimum width", value: constraints.Min.Width},
		{name: "minimum height", value: constraints.Min.Height},
		{name: "maximum width", value: constraints.Max.Width},
		{name: "maximum height", value: constraints.Max.Height},
	}
	valid := true
	for _, dimension := range dimensions {
		if math.IsNaN(float64(dimension.value)) || math.IsInf(float64(dimension.value), 0) {
			errs = append(errs, fmt.Errorf("widget: progress bar %s must be finite", dimension.name))
			valid = false
			continue
		}
		if dimension.value < 0 {
			errs = append(errs, fmt.Errorf("widget: progress bar %s must not be negative", dimension.name))
			valid = false
		}
	}
	if valid && (constraints.Min.Width > constraints.Max.Width || constraints.Min.Height > constraints.Max.Height) {
		errs = append(errs, errors.New("widget: progress bar minimum dimensions must not exceed maximum dimensions"))
	}
	return errors.Join(errs...)
}

func (p *ProgressBar) validateStyle(style Style) error {
	var errs []error
	if err := style.validate(); err != nil {
		errs = append(errs, err)
	}
	dimensions := []struct {
		name  string
		value float32
	}{
		{name: "font size", value: style.FontSize},
		{name: "padding", value: style.Padding},
		{name: "indicator size", value: style.IndicatorSize},
		{name: "item gap", value: style.ItemGap},
		{name: "margin top", value: style.Margin.Top},
		{name: "margin right", value: style.Margin.Right},
		{name: "margin bottom", value: style.Margin.Bottom},
		{name: "margin left", value: style.Margin.Left},
	}
	for _, dimension := range dimensions {
		if math.IsNaN(float64(dimension.value)) || math.IsInf(float64(dimension.value), 0) {
			errs = append(errs, fmt.Errorf("widget: progress bar style %s must be finite", dimension.name))
		}
	}
	return errors.Join(errs...)
}

// Paint emits the track and, for nonzero progress, the filled portion of its
// padded interior, using the current value and the last successful layout.
func (p *ProgressBar) Paint(context *ui.PaintContext) {
	paint := &p.paint
	box := paint.box
	if context == nil || box.Width <= 0 || box.Height <= 0 {
		return
	}
	content := context.Child(paint.style.contentOrigin())
	painter := surface.Painter{Context: content}
	if paint.decoratedTrack || paint.fill.HasStops() {
		if clip, ok := content.LocalClip(); ok {
			if clip.Width <= 0 || clip.Height <= 0 || clip.X >= box.Width || clip.Y >= box.Height || clip.X+clip.Width <= 0 || clip.Y+clip.Height <= 0 {
				return
			}
			painter.EffectsClip = &clip
		}
	}
	paint.paintTrack(painter)
	paint.paintRange(painter, p.Value())
	context.Append(content.Commands())
}

func (p *progressPaint) paintTrack(painter surface.Painter) {
	if !p.decoratedTrack || p.style.Shadow != nil {
		legacy := painter.Context.Child(ui.Point{})
		legacy.SetClip(p.box)
		if p.decoratedTrack {
			p.style.paintRectShadow(legacy, p.box)
		} else {
			p.trackColors.paintFill(legacy, p.box, p.style, p.style.BackgroundColor)
		}
		painter.Context.Append(legacy.Commands())
	}
	if p.decoratedTrack {
		painter.Surface(p.box, p.track)
	}
}

func (p *progressPaint) rangeBox() ui.Rect {
	padding := p.style.Padding
	return ui.Rect{X: padding, Y: padding, Width: p.box.Width - 2*padding, Height: p.box.Height - 2*padding}
}

func (p *progressPaint) paintRange(painter surface.Painter, value float32) {
	box := p.rangeBox()
	width, height := box.Width, box.Height
	if width <= 0 || height <= 0 || width*value <= 0 {
		return
	}
	if !p.fill.HasStops() || p.style.Shadow != nil {
		legacy := painter.Context.Child(ui.Point{X: box.X, Y: box.Y})
		legacy.SetClip(ui.Rect{Width: width, Height: height})
		fill := ui.Rect{Width: width * value, Height: height}
		if p.fill.HasStops() {
			p.style.paintRectShadow(legacy, fill)
		} else {
			p.rangeColors.paintFill(legacy, fill, p.style, p.style.SelectionColor)
		}
		painter.Context.Append(legacy.Commands())
	}
	if p.fill.HasStops() {
		painter.Fill(box, p.fill, value)
	}
}

// HandleEvent ignores input because a progress bar has no interaction state.
func (p *ProgressBar) HandleEvent(*ui.EventContext, ui.Event) bool {
	return false
}
