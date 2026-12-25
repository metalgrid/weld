package widget

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld/ui"
)

// CheckboxState stores whether a checkbox is checked.
type CheckboxState struct {
	checked bool
}

// NewCheckboxState creates an unchecked checkbox state.
func NewCheckboxState() *CheckboxState {
	return &CheckboxState{}
}

// Checked reports whether the checkbox is checked.
func (s *CheckboxState) Checked() bool {
	return s != nil && s.checked
}

// SetChecked changes the checked state.
func (s *CheckboxState) SetChecked(checked bool) {
	if s != nil {
		s.checked = checked
	}
}

// Toggle flips the checked state.
func (s *CheckboxState) Toggle() {
	if s != nil {
		s.checked = !s.checked
	}
}

// Checkbox is an element that toggles shared state and notifies its callback.
// A nil callback still allows the state to change.
type Checkbox struct {
	styleMetadata
	accessibleName *string

	id       ui.ID
	label    string
	state    *CheckboxState
	style    Style
	onChange func(bool)
	width    float32
	height   float32
	textSize ui.Size
}

// NewCheckbox retains shared state so multiple elements can observe the same
// checked value. A nil state is rejected during layout.
func NewCheckbox(id ui.ID, label string, state *CheckboxState, style Style, onChange func(bool)) *Checkbox {
	return &Checkbox{id: id, label: label, state: state, style: style, onChange: onChange, typeName: "checkbox", defaultStyle: style}
}

// ID provides the stable routing key used for event targets and focus.
func (c *Checkbox) ID() ui.ID {
	return c.id
}

// TabStop reports that this control participates in keyboard focus traversal.
func (*Checkbox) TabStop() bool { return true }

func (c *Checkbox) indicatorSize() float32 {
	return max(c.style.IndicatorSize, c.textSize.Height)
}

// Layout requires non-nil checkbox state and returns style or measurement
// errors before caching the indicator and label dimensions.
func (c *Checkbox) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	return c.layout(context, constraints, nil)
}

// LayoutResolved lays out the checkbox with a complete style, bypassing legacy
// CSS without changing the constructor defaults or selector metadata.
func (c *Checkbox) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	return c.layout(context, constraints, &style)
}

func (c *Checkbox) checkedForStyle() (bool, error) {
	if c.state == nil {
		return false, errors.New("widget: checkbox state is required")
	}
	return c.state.Checked(), nil
}

func (c *Checkbox) layout(context *ui.LayoutContext, constraints ui.Constraints, resolved *Style) (ui.Size, error) {
	checked, err := c.checkedForStyle()
	if err != nil {
		return ui.Size{}, err
	}
	if resolved == nil {
		if err := c.resolveStyleWithChecked(context, c, &c.style, checked); err != nil {
			return ui.Size{}, err
		}
		if err := c.style.validate(); err != nil {
			return ui.Size{}, err
		}
	} else {
		style, err := resolved.resolvedCopy()
		if err != nil {
			return ui.Size{}, err
		}
		c.style = style
	}
	contentConstraints := c.style.contentConstraints(constraints)
	textSize, err := context.MeasureText(c.label, c.style.FontPath, c.style.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure checkbox %q: %w", c.id, err)
	}
	c.textSize = textSize
	indicator := c.indicatorSize()
	contentSize := ui.Size{
		Width:  2*c.style.Padding + indicator + c.style.ItemGap + textSize.Width,
		Height: 2*c.style.Padding + indicator,
	}.Constrain(contentConstraints)
	size := c.style.outerSize(contentSize).Constrain(constraints)
	insets := c.style.layoutInsets()
	c.width = max(0, size.Width-insets.Horizontal())
	c.height = max(0, size.Height-insets.Vertical())
	return size, nil
}

// Paint emits the indicator and label inside the content clip, using the
// checked state to select the indicator color.
func (c *Checkbox) Paint(context *ui.PaintContext) {
	contentContext := context.Child(c.style.contentOrigin())
	borderBox := ui.Rect{Width: c.width, Height: c.height}
	contentContext.ReportAccessibilityBounds(c.id, borderBox)
	contentContext.SetClip(borderBox)
	indicator := c.indicatorSize()
	indicatorContext := contentContext.Child(ui.Point{
		X: c.style.Padding,
		Y: (c.height - indicator) / 2,
	})
	color := c.style.BackgroundColor
	mark := ""
	if c.state.Checked() {
		color = c.style.SelectionColor
		mark = "x"
	}
	c.style.paintRect(indicatorContext, ui.Rect{Width: indicator, Height: indicator}, color)
	if mark != "" {
		indicatorContext.Add(ui.PaintCommand{
			Type:     ui.PaintText,
			Rect:     ui.Rect{Width: indicator, Height: indicator},
			Color:    c.style.TextColor,
			Text:     mark,
			FontPath: c.style.FontPath,
			FontSize: c.style.FontSize,
		})
	}
	labelContext := contentContext.Child(ui.Point{
		X: c.style.Padding + indicator + c.style.ItemGap,
		Y: (c.height - c.textSize.Height) / 2,
	})
	labelContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: c.textSize.Width, Height: c.textSize.Height},
		Color:    c.style.TextColor,
		Text:     c.label,
		FontPath: c.style.FontPath,
		FontSize: c.style.FontSize,
	})
	contentContext.Append(indicatorContext.Commands())
	contentContext.Append(labelContext.Commands())
	context.Append(contentContext.Commands())
}

// HandleEvent toggles on pointer up or Space and reports focus failures on
// pointer down. Events for other targets or a nil state are ignored.
func (c *Checkbox) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != c.id || c.state == nil {
		return false
	}
	switch event.Type {
	case ui.EventPointerDown:
		return context.Focus(c.id) == nil
	case ui.EventPointerUp:
		c.state.Toggle()
		if c.onChange != nil {
			c.onChange(c.state.Checked())
		}
		return true
	case ui.EventKeyDown:
		if event.Key == " " || event.Key == "Space" {
			c.state.Toggle()
			if c.onChange != nil {
				c.onChange(c.state.Checked())
			}
			return true
		}
	}
	return false
}
