package widget

import (
	"fmt"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

type bindingSlot = presentation.LayoutSlot

// Button invokes its callback on pointer-up or Enter activation.
// A nil callback still consumes activation events.
type Button struct {
	styleMetadata
	bindingSlot
	accessibleName *string

	id       ui.ID
	text     string
	style    Style
	onClick  func()
	width    float32
	height   float32
	textSize ui.Size
	cssPaint *buttonCSSPaint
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
	if scoped, ok := presentation.TakeLayoutStyle(b, context); ok {
		slots := scoped.Binding.Slots(presentation.Host)
		defaults := b.defaultStyle
		defaults.TextColor = scoped.TextColorFallback
		style, err := defaults.withHostSlotsFor(slots, b.typeName)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: resolve style %.32q: %w", b.ID(), err)
		}
		if scoped.FixedBorderBox && style.layoutInsets() != (ui.Edges{}) {
			return ui.Size{}, fmt.Errorf("widget: button %.32q: fixed border box does not support nonzero margin or outward host shadow", b.ID())
		}
		if scoped.FontSize > 0 {
			style.FontSize = scoped.FontSize
		}
		return b.layoutCSS(context, constraints, style, scoped.Binding, true)
	}
	if b.hostBinding != nil {
		style, binding, err := b.resolveHostAndParts(b, false)
		if err != nil {
			return ui.Size{}, err
		}
		return b.layoutCSS(context, constraints, style, binding, false)
	}
	style := b.defaultStyle.clone()
	if err := style.validate(); err != nil {
		return ui.Size{}, err
	}
	return b.layout(context, constraints, style, nil)
}

// LayoutResolved lays out the button with a complete style for this call.
// It bypasses the file theme without changing the constructor defaults.
func (b *Button) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	resolved, err := style.resolvedCopy()
	if err != nil {
		return ui.Size{}, err
	}
	return b.layout(context, constraints, resolved, nil)
}

func (b *Button) layout(context *ui.LayoutContext, constraints ui.Constraints, style Style, css *buttonCSSBox) (ui.Size, error) {
	textSize, err := context.MeasureText(b.text, style.FontPath, style.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure button %q: %w", b.id, err)
	}
	padding := uniformPadding(style.Padding)
	if css != nil {
		padding = css.padding
	}
	preferred := ui.Size{Width: textSize.Width + padding.Horizontal(), Height: textSize.Height + padding.Vertical()}
	if css != nil {
		if css.width >= 0 {
			preferred.Width = css.width
		}
		if css.height >= 0 {
			preferred.Height = css.height
		}
	}
	size := style.outerSize(preferred.Constrain(style.contentConstraints(constraints))).Constrain(constraints)
	insets := style.layoutInsets()
	width := max(0, size.Width-insets.Horizontal())
	height := max(0, size.Height-insets.Vertical())
	if css == nil {
		b.cssPaint = nil
	} else if err := b.fitLabel(context, style, css, width, height, textSize); err != nil {
		return ui.Size{}, err
	}
	b.style, b.textSize, b.width, b.height = style, textSize, width, height
	return size, nil
}

// Paint emits the button surface and its clipped, centered label. Layout must
// precede painting to provide valid dimensions.
func (b *Button) Paint(context *ui.PaintContext) {
	contentContext := context.Child(b.style.contentOrigin())
	borderBox := ui.Rect{Width: b.width, Height: b.height}
	contentContext.ReportAccessibilityBounds(b.id, borderBox)
	if b.cssPaint != nil {
		b.paintCSS(contentContext, borderBox)
		context.Append(contentContext.Commands())
		return
	}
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
