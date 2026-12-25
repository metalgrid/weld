package widget

import (
	"errors"
	"fmt"
	"math"

	"github.com/metalgrid/weld/ui"
)

// ProgressBar displays a normalized progress value. Its value is fixed when the
// element is constructed; use a new element to display a different value.
type ProgressBar struct {
	styleMetadata
	id          ui.ID
	value       float32
	style       Style
	trackColors partColors
	rangeColors partColors
	width       float32
	height      float32
}

// NewProgressBar creates a progress bar with a value normalized to [0, 1].
// Negative and infinite values clamp to zero, while excessive and positive
// infinite values clamp to one. NaN clamps to zero.
func NewProgressBar(id ui.ID, value float32, style Style) *ProgressBar {
	return &ProgressBar{
		id:           id,
		value:        clampProgressValue(value),
		style:        style,
		typeName:     "progress-bar",
		defaultStyle: style,
	}
}

// Value returns the normalized value fixed at construction.
func (p *ProgressBar) Value() float32 {
	if p == nil {
		return 0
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

// Layout validates the progress bar and caches its paintable content size.
// The default bar is 120 units wide; layout constraints can reduce or enlarge
// that size within their stated bounds.
func (p *ProgressBar) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return p.layout(context, constraints, nil)
}

// LayoutResolved lays out the progress bar with a complete style, bypassing legacy
// CSS without changing the constructor defaults or selector metadata.
func (p *ProgressBar) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return p.layout(context, constraints, &style)
}

func (p *ProgressBar) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style) (ui.Size, error) {
	if err := p.validateConstraints(constraints); err != nil {
		return ui.Size{}, err
	}
	var trackColors, rangeColors partColors
	if resolved == nil {
		binding, err := p.resolveStyleWithParts(context, p, &p.style)
		if err != nil {
			return ui.Size{}, err
		}
		if err := p.validateStyle(); err != nil {
			return ui.Size{}, err
		}
		trackColors = newPartColors(binding, "track")
		rangeColors = newPartColors(binding, "range")
	} else {
		style, err := resolved.resolvedCopy()
		if err != nil {
			return ui.Size{}, err
		}
		p.style = style
	}

	contentConstraints := p.style.contentConstraints(constraints)
	contentSize := ui.Size{
		Width:  120 + 2*p.style.Padding,
		Height: p.style.IndicatorSize + 2*p.style.Padding,
	}.Constrain(contentConstraints)
	size := p.style.outerSize(contentSize).Constrain(constraints)
	insets := p.style.layoutInsets()
	p.width = max(0, size.Width-insets.Horizontal())
	p.height = max(0, size.Height-insets.Vertical())
	p.trackColors, p.rangeColors = trackColors, rangeColors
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

func (p *ProgressBar) validateStyle() error {
	var errs []error
	if err := p.style.validate(); err != nil {
		errs = append(errs, err)
	}
	dimensions := []struct {
		name  string
		value float32
	}{
		{name: "font size", value: p.style.FontSize},
		{name: "padding", value: p.style.Padding},
		{name: "indicator size", value: p.style.IndicatorSize},
		{name: "item gap", value: p.style.ItemGap},
		{name: "margin top", value: p.style.Margin.Top},
		{name: "margin right", value: p.style.Margin.Right},
		{name: "margin bottom", value: p.style.Margin.Bottom},
		{name: "margin left", value: p.style.Margin.Left},
	}
	for _, dimension := range dimensions {
		if math.IsNaN(float64(dimension.value)) || math.IsInf(float64(dimension.value), 0) {
			errs = append(errs, fmt.Errorf("widget: progress bar style %s must be finite", dimension.name))
		}
	}
	return errors.Join(errs...)
}

// Paint emits the track and, when non-zero, the filled portion of the track.
// Both operations are clipped to the laid-out content and track boundaries.
func (p *ProgressBar) Paint(context *ui.PaintContext) {
	if context == nil || p.width <= 0 || p.height <= 0 {
		return
	}
	contentContext := context.Child(p.style.contentOrigin())
	contentContext.SetClip(ui.Rect{Width: p.width, Height: p.height})
	p.trackColors.paintFill(contentContext, ui.Rect{Width: p.width, Height: p.height}, p.style, p.style.BackgroundColor)

	padding := p.style.Padding
	trackWidth := max(0, p.width-2*padding)
	trackHeight := max(0, p.height-2*padding)
	fillWidth := trackWidth * p.value
	if fillWidth > 0 && trackHeight > 0 {
		fillContext := contentContext.Child(ui.Point{X: padding, Y: padding})
		fillContext.SetClip(ui.Rect{Width: trackWidth, Height: trackHeight})
		p.rangeColors.paintFill(fillContext, ui.Rect{Width: fillWidth, Height: trackHeight}, p.style, p.style.SelectionColor)
		contentContext.Append(fillContext.Commands())
	}
	context.Append(contentContext.Commands())
}

// HandleEvent ignores input because a progress bar has no interaction state.
func (p *ProgressBar) HandleEvent(*ui.EventContext, ui.Event) bool {
	return false
}
