package widget

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/ui"
)

// RadioGroupState stores the selected radio identifier.
type RadioGroupState struct {
	selected ui.ID
}

// NewRadioGroupState creates an empty radio group state.
func NewRadioGroupState() *RadioGroupState {
	return &RadioGroupState{}
}

// Selected returns the selected radio identifier.
func (s *RadioGroupState) Selected() ui.ID {
	if s == nil {
		return ""
	}
	return s.selected
}

// Select changes the selected radio identifier.
func (s *RadioGroupState) Select(id ui.ID) {
	if s != nil {
		s.selected = id
	}
}

// Radio displays one option in a radio group.
//
// Keep the pointer returned by NewRadio; do not copy a Radio after first use.
// Multiple distinct radios may share a *RadioGroupState.
type Radio struct {
	styleMetadata
	bindingSlot
	id       ui.ID
	group    *RadioGroupState
	label    string
	style    Style
	onSelect func(ui.ID)
	focus    bool
	width    float32
	height   float32
	textSize ui.Size
	cssPaint *radioCSSPaint
	plainCSS presentation.Binding
}

// NewRadio creates a radio option with shared group state.
func NewRadio(id ui.ID, group *RadioGroupState, label string, style Style, onSelect func(ui.ID)) *Radio {
	return &Radio{id: id, group: group, label: label, style: style, onSelect: onSelect, focus: true, typeName: "radio", defaultStyle: style}
}

// ID returns the stable radio identifier.
func (r *Radio) ID() ui.ID {
	return r.id
}

// TabStop reports that this control participates in keyboard focus traversal.
func (*Radio) TabStop() bool { return true }

func (r *Radio) indicatorSize() float32 {
	return max(r.style.IndicatorSize, r.textSize.Height)
}

// Layout measures the whole radio row and commits its style and geometry on success.
func (r *Radio) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return r.layout(context, constraints, nil)
}

// LayoutResolved lays out the radio with a complete style, bypassing
// the file theme without changing constructor defaults or selector metadata.
func (r *Radio) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return r.layout(context, constraints, &style)
}

func (r *Radio) checkedForStyle() (bool, error) {
	if r.group == nil {
		return false, errors.New("widget: radio group state is required")
	}
	// The selected radio matches :checked.
	return r.group.Selected() == r.id, nil
}

func (r *Radio) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style) (ui.Size, error) {
	checked, err := r.checkedForStyle()
	if err != nil {
		return ui.Size{}, err
	}
	if resolved != nil {
		style, err := resolved.resolvedCopy()
		if err != nil {
			return ui.Size{}, err
		}
		return r.layoutPlain(context, constraints, style)
	}
	scoped, bound := presentation.TakeLayoutStyle(r, context)
	if bound && scoped.Choice == nil {
		return ui.Size{}, errors.New("widget: scoped radio layout requires choice bindings")
	}
	if bound || r.hostBinding != nil {
		return r.layoutCSS(context, constraints, checked, scoped)
	}
	style := r.defaultStyle.clone()
	if err := style.validate(); err != nil {
		return ui.Size{}, err
	}
	return r.layoutPlain(context, constraints, style)
}

func (r *Radio) layoutPlain(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	textSize, err := context.MeasureText(r.label, style.FontPath, style.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure radio %q: %w", r.id, err)
	}
	indicator := max(style.IndicatorSize, textSize.Height)
	size, row := choiceRow(style, constraints, ui.Size{
		Width:  2*style.Padding + indicator + style.ItemGap + textSize.Width,
		Height: 2*style.Padding + indicator,
	})
	r.style, r.textSize, r.width, r.height = style, textSize, row.Width, row.Height
	r.cssPaint = nil
	r.plainCSS = presentation.Binding{}
	return size, nil
}

type radioCSSPaint struct {
	choiceCSSPaint
	dot      ui.Rect
	dotColor ui.Color
}

func (r *Radio) layoutCSS(context *ui.LayoutContext, constraints ui.Constraints, checked bool, scoped presentation.LayoutStyle) (ui.Size, error) {
	layout := choiceCSSLayout{id: r.id, kind: r.typeName}
	decorated, err := layout.resolve(context, &r.styleMetadata, checked, "indicator-size", scoped)
	if err != nil {
		return ui.Size{}, err
	}
	style := layout.styles[layout.active]
	if !decorated {
		size, err := r.layoutPlain(context, constraints, style)
		if err == nil {
			r.plainCSS = layout.sample
		}
		return size, err
	}
	size, row, paint, err := layout.layout(context, constraints, choiceCaption(r.label, scoped))
	if err != nil {
		return ui.Size{}, err
	}
	indicator := paint.indicator
	mark := &layout.slots[1]
	room := min(indicator.Width, indicator.Height)
	diameter := mark.markSize
	if diameter < 0 {
		diameter = room / 2
	}
	// Keep the dot circular without exceeding the backend's radius limit.
	const maxDotRadius = 64
	diameter = min(diameter, room, 2*maxDotRadius)
	dot := ui.Rect{
		X: indicator.X + (indicator.Width-diameter)/2, Y: indicator.Y + (indicator.Height-diameter)/2,
		Width: diameter, Height: diameter,
	}
	if r.cssPaint == nil {
		r.cssPaint = new(radioCSSPaint)
	}
	*r.cssPaint = radioCSSPaint{choiceCSSPaint: paint, dot: dot, dotColor: mark.markColor}
	r.plainCSS = presentation.Binding{}
	r.style, r.width, r.height = style, row.Width, row.Height
	return size, nil
}

// Paint uses the live selection with geometry from the last successful layout.
func (r *Radio) Paint(context *ui.PaintContext) {
	r.paint(context, r.style.TextColor)
}

func (r *Radio) paint(context *ui.PaintContext, labelColor ui.Color) {
	content := context.Child(r.style.contentOrigin())
	row := ui.Rect{Width: r.width, Height: r.height}
	if paint := r.cssPaint; paint != nil {
		content.ReportAccessibilityBounds(r.id, row)
		paint.paint(content, row, r.style, r.group.Selected() == r.id, func(painter surface.Painter) {
			painter.Solid(paint.dot, paint.dotColor, paint.dot.Width/2)
		})
		context.Append(content.Commands())
		return
	}
	indicator := r.indicatorSize()
	layers := r.plainCSS.Surface()
	layered := layers.HasLayers()
	painter := plainChoiceIndicator(content, row, ui.Point{
		X: r.style.Padding,
		Y: (r.height - indicator) / 2,
	}, layered)
	indicatorContext := painter.Context
	mark := "○"
	color := r.style.TextColor
	background := r.style.BackgroundColor
	if r.group.Selected() == r.id {
		mark = "●"
		color = r.style.SelectionColor
		background = r.style.SelectionColor
		if sampled, ok := r.plainCSS.Slots(presentation.Mark).Color("background-color"); ok {
			color = sampled
		}
	}
	if layered {
		box := ui.Rect{Width: indicator, Height: indicator}
		r.style.paintRectShadow(indicatorContext, box)
		painter.Surface(box, layers.WithBackground(background, r.style.BorderRadius, r.style.Gradient, r.style.Background))
	}
	indicatorContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: indicator, Height: indicator},
		Color:    color,
		Text:     mark,
		FontPath: r.style.FontPath,
		FontSize: r.style.FontSize,
	})
	labelContext := content.Child(ui.Point{
		X: r.style.Padding + indicator + r.style.ItemGap,
		Y: (r.height - r.textSize.Height) / 2,
	})
	labelContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: r.textSize.Width, Height: r.textSize.Height},
		Color:    labelColor,
		Text:     r.label,
		FontPath: r.style.FontPath,
		FontSize: r.style.FontSize,
	})
	content.Append(indicatorContext.Commands())
	content.Append(labelContext.Commands())
	context.Append(content.Commands())
}

// HandleEvent selects the radio option and updates focus.
func (r *Radio) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != r.id || r.group == nil {
		return false
	}
	switch event.Type {
	case ui.EventPointerDown:
		if r.focus {
			return context.Focus(r.id) == nil
		}
		return true
	case ui.EventPointerUp:
		r.group.Select(r.id)
		if r.onSelect != nil {
			r.onSelect(r.id)
		}
		return true
	case ui.EventKeyDown:
		if event.Key == "Enter" || event.Key == " " || event.Key == "Space" {
			r.group.Select(r.id)
			if r.onSelect != nil {
				r.onSelect(r.id)
			}
			return true
		}
	}
	return false
}
