package widget

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// CheckboxState stores the checked value independently of the widget. Its zero
// value is unchecked. Multiple checkboxes can share a state on the UI thread.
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

// SetChecked changes the value without invoking any checkbox callback.
func (s *CheckboxState) SetChecked(checked bool) {
	if s != nil {
		s.checked = checked
	}
}

// Toggle flips the value without invoking any checkbox callback.
func (s *CheckboxState) Toggle() {
	if s != nil {
		s.checked = !s.checked
	}
}

// Checkbox is an element that toggles shared state and notifies its callback.
// A nil callback still allows the state to change.
//
// Keep the pointer returned by NewCheckbox; do not copy a Checkbox after
// first use. Multiple distinct checkboxes may share a *CheckboxState.
type Checkbox struct {
	styleMetadata
	bindingSlot
	accessibleName *string

	id       ui.ID
	label    string
	state    *CheckboxState
	style    Style
	onChange func(bool)
	width    float32
	height   float32
	textSize ui.Size
	cssPaint *checkboxCSSPaint
	plainCSS presentation.Binding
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

// Layout resolves the checkbox's current state and style. On error, Paint
// still uses the geometry and style of the last successful layout.
func (c *Checkbox) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	checked, err := c.checkedForStyle()
	if err != nil {
		return ui.Size{}, err
	}
	scoped, bound := presentation.TakeLayoutStyle(c, context)
	if bound && scoped.Choice == nil {
		return ui.Size{}, errors.New("widget: scoped checkbox layout requires choice bindings")
	}
	if bound || c.hostBinding != nil {
		return c.layoutCSS(context, constraints, checked, scoped)
	}
	style := c.defaultStyle.clone()
	if err := style.validate(); err != nil {
		return ui.Size{}, err
	}
	return c.layoutPlain(context, constraints, style)
}

// LayoutResolved lays out the checkbox with a complete style, bypassing
// the file theme without changing constructor defaults or selector metadata.
func (c *Checkbox) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	if _, err := c.checkedForStyle(); err != nil {
		return ui.Size{}, err
	}
	resolved, err := style.resolvedCopy()
	if err != nil {
		return ui.Size{}, err
	}
	return c.layoutPlain(context, constraints, resolved)
}

func (c *Checkbox) checkedForStyle() (bool, error) {
	if c.state == nil {
		return false, errors.New("widget: checkbox state is required")
	}
	return c.state.Checked(), nil
}

func (c *Checkbox) layoutPlain(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	textSize, err := context.MeasureText(c.label, style.FontPath, style.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure checkbox %q: %w", c.id, err)
	}
	indicator := max(style.IndicatorSize, textSize.Height)
	preferred := ui.Size{
		Width:  2*style.Padding + indicator + style.ItemGap + textSize.Width,
		Height: 2*style.Padding + indicator,
	}
	size, row := choiceRow(style, constraints, preferred)
	c.style, c.textSize, c.width, c.height = style, textSize, row.Width, row.Height
	c.cssPaint = nil
	c.plainCSS = presentation.Binding{}
	return size, nil
}

// Paint uses the live checked state with geometry from the last successful
// layout. File-themed paint uses that layout's palette and interaction state.
func (c *Checkbox) Paint(context *ui.PaintContext) {
	contentContext := context.Child(c.style.contentOrigin())
	borderBox := ui.Rect{Width: c.width, Height: c.height}
	contentContext.ReportAccessibilityBounds(c.id, borderBox)
	if c.cssPaint != nil {
		c.paintCSS(contentContext, borderBox)
		context.Append(contentContext.Commands())
		return
	}
	indicator := c.indicatorSize()
	layers := c.plainCSS.Surface()
	layered := layers.HasLayers()
	painter := plainChoiceIndicator(contentContext, borderBox, ui.Point{
		X: c.style.Padding,
		Y: (c.height - indicator) / 2,
	}, layered)
	indicatorContext := painter.Context
	color := c.style.BackgroundColor
	mark := ""
	if c.state.Checked() {
		color = c.style.SelectionColor
		mark = "x"
	}
	box := ui.Rect{Width: indicator, Height: indicator}
	if layered {
		c.style.paintRectShadow(indicatorContext, box)
		painter.Surface(box, layers.WithBackground(color, c.style.BorderRadius, c.style.Gradient, c.style.Background))
	} else {
		c.style.paintRect(indicatorContext, box, color)
	}
	if mark != "" {
		markColor := c.style.TextColor
		if color, ok := c.plainCSS.Slots(presentation.Mark).Color("background-color"); ok {
			markColor = color
		}
		indicatorContext.Add(ui.PaintCommand{
			Type:     ui.PaintText,
			Rect:     ui.Rect{Width: indicator, Height: indicator},
			Color:    markColor,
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
