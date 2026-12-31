package widget

import (
	"fmt"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// Button invokes its callback on pointer-up or Enter activation.
// A nil callback still consumes activation events.
type Button struct {
	styleMetadata
	bindingSlot
	accessibleName *string

	id          ui.ID
	text        string
	iconText    string
	iconFont    string
	style       Style
	skin        ui.NineSlice
	paintedSkin ui.NineSlice
	onClick     func()
	width       float32
	height      float32
	paintedText string
	textSize    ui.Size
	cssPaint    *buttonCSSPaint
	iconPaint   *buttonRun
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

// SetText sets the caption and its default accessible name. The painted
// caption changes on the next successful layout.
func (b *Button) SetText(text string) { b.text = text }

// SetIcon sets a single glyph in fontPath, which may be empty for the default
// font. A zero glyph clears the icon. The painted icon changes on the next
// successful layout. It never supplies the accessible name.
func (b *Button) SetIcon(fontPath string, glyph rune) {
	if glyph == 0 {
		b.iconFont, b.iconText = "", ""
		return
	}
	b.iconFont, b.iconText = fontPath, string(glyph)
}

// SetSkin sets a nine-slice background for the next successful layout.
// A zero skin restores the normal background; the skin does not affect size.
func (b *Button) SetSkin(skin ui.NineSlice) { b.skin = skin }

// TabStop reports that this control participates in keyboard focus traversal.
func (*Button) TabStop() bool { return true }

// Layout resolves and validates the button style before measuring its label.
// Measurement errors are returned with the button ID so callers can identify
// the failing widget.
func (b *Button) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	if scoped, ok := presentation.TakeLayoutStyle(b, context); ok {
		style, err := b.resolveScopedHostStyle(b.ID(), scoped)
		if err != nil {
			return ui.Size{}, err
		}
		return b.layoutCSS(context, constraints, style, scoped.Binding, &scoped)
	}
	if b.hostBinding != nil {
		style, binding, err := b.resolveHostAndParts(context, b, false)
		if err != nil {
			return ui.Size{}, err
		}
		return b.layoutCSS(context, constraints, style, binding, nil)
	}
	style := b.defaultStyle.clone()
	if err := style.validate(); err != nil {
		return ui.Size{}, err
	}
	return b.layout(context, constraints, style, nil, b.skin)
}

// LayoutResolved lays out the button with a complete style for this call.
// It bypasses the file theme without changing the constructor defaults.
func (b *Button) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	resolved, err := style.resolvedCopy()
	if err != nil {
		return ui.Size{}, err
	}
	return b.layout(context, constraints, resolved, nil, b.skin)
}

func (b *Button) layout(context *ui.LayoutContext, constraints ui.Constraints, style Style, css *buttonCSSBox, skin ui.NineSlice) (ui.Size, error) {
	var textSize ui.Size
	// Keep the empty caption's line metrics unless a glyph replaces it.
	if b.text != "" || b.iconText == "" {
		var err error
		textSize, err = context.MeasureText(b.text, style.FontPath, style.FontSize)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: measure button %q: %w", b.id, err)
		}
	}
	padding := uniformPadding(style.Padding)
	var iconSlots presentation.Slots
	var sizeIconFont func(string, float32) float32
	if css != nil {
		padding, iconSlots, sizeIconFont = css.padding, css.icon, css.sizeIconFont
	}
	var icon buttonIcon
	if b.iconText != "" {
		var err error
		icon, err = b.measureIcon(context, style, iconSlots, sizeIconFont, css != nil && css.reserveIcon)
		if err != nil {
			return ui.Size{}, err
		}
	}
	content := textSize
	if icon.text != "" {
		if b.text == "" {
			content = icon.size
		} else {
			content.Width += icon.advance()
			content.Height = max(content.Height, icon.size.Height)
		}
	}
	preferred := ui.Size{Width: content.Width + padding.Horizontal(), Height: content.Height + padding.Vertical()}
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
	if css == nil && b.iconText != "" {
		css = &buttonCSSBox{labelPadding: padding}
	}
	if css == nil {
		b.cssPaint, b.iconPaint = nil, nil
	} else if err := b.fitLabel(context, style, css, width, height, textSize, icon); err != nil {
		return ui.Size{}, err
	}
	b.style, b.paintedText, b.textSize, b.width, b.height = style, b.text, textSize, width, height
	b.paintedSkin = skin
	return size, nil
}

// Paint emits the button surface and clipped content from the last successful
// layout.
func (b *Button) Paint(context *ui.PaintContext) {
	contentContext := context.Child(b.style.contentOrigin())
	borderBox := ui.Rect{Width: b.width, Height: b.height}
	contentContext.ReportAccessibilityBounds(b.id, borderBox)
	if b.cssPaint != nil {
		b.paintCSS(contentContext, borderBox)
		if !b.cssPaint.plainLabel {
			context.Append(contentContext.Commands())
			return
		}
	}
	contentContext.SetClip(borderBox)
	if b.cssPaint == nil {
		b.paintBackground(contentContext, borderBox)
	}
	label := b.plainLabelBox()
	textContext := contentContext.Child(ui.Point{X: label.X, Y: label.Y})
	textContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: b.textSize.Width, Height: b.textSize.Height},
		Color:    b.style.TextColor,
		Text:     b.paintedText,
		FontPath: b.style.FontPath,
		FontSize: b.style.FontSize,
	})
	contentContext.Append(textContext.Commands())
	context.Append(contentContext.Commands())
}

func (b *Button) paintBackground(context *ui.PaintContext, borderBox ui.Rect) {
	if b.paintedSkin == (ui.NineSlice{}) {
		b.style.paintBackground(context, borderBox)
		return
	}
	b.style.paintRectShadow(context, borderBox)
	// Paint has no error return, and an empty box needs no skin commands.
	if borderBox.Width > 0 && borderBox.Height > 0 {
		_ = context.DrawNineSlice(b.paintedSkin, borderBox)
	}
}

func (b *Button) plainLabelBox() ui.Rect {
	return ui.Rect{
		X: (b.width - b.textSize.Width) / 2, Y: (b.height - b.textSize.Height) / 2,
		Width: b.textSize.Width, Height: b.textSize.Height,
	}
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
