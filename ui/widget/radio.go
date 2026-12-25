package widget

import (
	"errors"
	"fmt"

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
type Radio struct {
	styleMetadata
	id       ui.ID
	group    *RadioGroupState
	label    string
	style    Style
	onSelect func(ui.ID)
	focus    bool
	width    float32
	height   float32
	textSize ui.Size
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

// Layout measures the radio option and applies its margin.
func (r *Radio) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return r.layout(context, constraints, nil)
}

// LayoutResolved lays out the radio with a complete style, bypassing legacy
// CSS without changing the constructor defaults or selector metadata.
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
	if resolved == nil {
		if err := r.resolveStyleWithChecked(context, r, &r.style, checked); err != nil {
			return ui.Size{}, err
		}
		if err := r.style.validate(); err != nil {
			return ui.Size{}, err
		}
	} else {
		style, err := resolved.resolvedCopy()
		if err != nil {
			return ui.Size{}, err
		}
		r.style = style
	}
	contentConstraints := r.style.contentConstraints(constraints)
	textSize, err := context.MeasureText(r.label, r.style.FontPath, r.style.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure radio %q: %w", r.id, err)
	}
	r.textSize = textSize
	indicator := r.indicatorSize()
	contentSize := ui.Size{
		Width:  2*r.style.Padding + indicator + r.style.ItemGap + textSize.Width,
		Height: 2*r.style.Padding + indicator,
	}.Constrain(contentConstraints)
	r.width = contentSize.Width
	r.height = contentSize.Height
	return r.style.outerSize(contentSize).Constrain(constraints), nil
}

// Paint records the radio indicator and label commands.
func (r *Radio) Paint(context *ui.PaintContext) {
	r.paint(context, r.style.TextColor)
}

func (r *Radio) paint(context *ui.PaintContext, labelColor ui.Color) {
	contentContext := context.Child(r.style.contentOrigin())
	contentContext.SetClip(ui.Rect{Width: r.width, Height: r.height})
	indicator := r.indicatorSize()
	indicatorContext := contentContext.Child(ui.Point{
		X: r.style.Padding,
		Y: (r.height - indicator) / 2,
	})
	mark := "○"
	color := r.style.TextColor
	if r.group.Selected() == r.id {
		mark = "●"
		color = r.style.SelectionColor
	}
	indicatorContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: indicator, Height: indicator},
		Color:    color,
		Text:     mark,
		FontPath: r.style.FontPath,
		FontSize: r.style.FontSize,
	})
	labelContext := contentContext.Child(ui.Point{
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
	contentContext.Append(indicatorContext.Commands())
	contentContext.Append(labelContext.Commands())
	context.Append(contentContext.Commands())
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
