package widget

import (
	"fmt"

	"github.com/metalgrid/weld/ui"
)

// Button invokes its callback on pointer-up or Enter activation.
// A nil callback still consumes activation events.
type Button struct {
	styleMetadata
	accessibleName *string

	id       ui.ID
	text     string
	style    Style
	onClick  func()
	width    float32
	height   float32
	textSize ui.Size
}

// NewButton retains the supplied style and callback; a nil callback makes the
// button display-only.
func NewButton(id ui.ID, text string, style Style, onClick func()) *Button {
	return &Button{id: id, text: text, style: style, onClick: onClick, typeName: "button", defaultStyle: style}
}

// ID provides the stable routing key used for event targets and focus.
func (b *Button) ID() ui.ID {
	return b.id
}

// TabStop reports that this control participates in keyboard focus traversal.
func (*Button) TabStop() bool { return true }

// Layout resolves and validates the button style before measuring its label.
// Measurement errors are returned with the button ID so callers can identify
// the failing widget.
func (b *Button) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	if err := b.resolveStyle(context, b, &b.style); err != nil {
		return ui.Size{}, err
	}
	if err := b.style.validate(); err != nil {
		return ui.Size{}, err
	}
	return b.layout(context, constraints)
}

// LayoutResolved lays out the button with a complete style for this call.
// It bypasses stylesheet and inline declarations without changing them or the
// constructor defaults.
func (b *Button) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	resolved, err := style.resolvedCopy()
	if err != nil {
		return ui.Size{}, err
	}
	b.style = resolved
	return b.layout(context, constraints)
}

func (b *Button) layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	contentConstraints := b.style.contentConstraints(constraints)
	textSize, err := context.MeasureText(b.text, b.style.FontPath, b.style.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure button %q: %w", b.id, err)
	}
	b.textSize = textSize
	contentSize := ui.Size{
		Width:  textSize.Width + 2*b.style.Padding,
		Height: textSize.Height + 2*b.style.Padding,
	}.Constrain(contentConstraints)
	size := b.style.outerSize(contentSize).Constrain(constraints)
	insets := b.style.layoutInsets()
	b.width = max(0, size.Width-insets.Horizontal())
	b.height = max(0, size.Height-insets.Vertical())
	return size, nil
}

// Paint emits the background and centered label within the content clip. Layout
// must precede painting to provide valid dimensions.
func (b *Button) Paint(context *ui.PaintContext) {
	contentContext := context.Child(b.style.contentOrigin())
	borderBox := ui.Rect{Width: b.width, Height: b.height}
	contentContext.ReportAccessibilityBounds(b.id, borderBox)
	contentContext.SetClip(borderBox)
	b.style.paintBackground(contentContext, borderBox)
	textContext := contentContext.Child(ui.Point{
		X: (b.width - b.textSize.Width) / 2,
		Y: (b.height - b.textSize.Height) / 2,
	})
	textContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: b.textSize.Width, Height: b.textSize.Height},
		Color:    b.style.TextColor,
		Text:     b.text,
		FontPath: b.style.FontPath,
		FontSize: b.style.FontSize,
	})
	contentContext.Append(textContext.Commands())
	context.Append(contentContext.Commands())
}

// HandleEvent focuses on pointer down and activates on pointer up or Enter
// key down for the button's own target. The router filters disabled targets.
func (b *Button) HandleEvent(context *ui.EventContext, event ui.Event) bool {
	if event.Target != b.id {
		return false
	}
	switch event.Type {
	case ui.EventPointerDown:
		return context.Focus(b.id) == nil
	case ui.EventKeyDown:
		if event.Key != "Enter" {
			return false
		}
	case ui.EventPointerUp:
	default:
		return false
	}
	if b.onClick != nil {
		b.onClick()
	}
	return true
}
