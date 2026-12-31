package widget

import (
	"fmt"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// Label displays a single line of text.
type Label struct {
	styleMetadata
	bindingSlot
	id             ui.ID
	text           string
	accessibleName string
	style          Style
	textSize       ui.Size
	size           ui.Size
	fitted         *fittedLabel
}

// NewLabel creates a text label.
func NewLabel(id ui.ID, text string, style Style) *Label {
	return &Label{id: id, text: text, style: style, typeName: "label", defaultStyle: style}
}

// ID returns the stable label identifier.
func (l *Label) ID() ui.ID {
	return l.id
}

// SetText updates the label contents. A fitted label paints the update after
// its next successful layout.
func (l *Label) SetText(text string) {
	l.text = text
}

// SetFont updates the typed font path and size. File-theme defaults are frozen
// when attached, and a fitted label keeps its painted font until layout succeeds.
func (l *Label) SetFont(fontPath string, fontSize float32) {
	l.style.FontPath = fontPath
	l.style.FontSize = fontSize
	l.defaultStyle.FontPath = fontPath
	l.defaultStyle.FontSize = fontSize
}

// Layout measures the label and applies its padding. An explicit host
// justify-content in an attached file theme enables fitted single-line text.
func (l *Label) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	if scoped, ok := presentation.TakeLayoutStyle(l, context); ok {
		style, err := l.resolveScopedHostStyle(l.id, scoped)
		if err != nil {
			return ui.Size{}, err
		}
		return l.layoutCSS(context, constraints, style, scoped.Binding.Slots(presentation.Host), scoped.FixedBorderBox)
	}
	if l.hostBinding != nil {
		style, binding, err := l.resolveHostAndParts(context, l, false)
		if err != nil {
			return ui.Size{}, err
		}
		return l.layoutCSS(context, constraints, style, binding.Slots(presentation.Host), false)
	}
	style := l.defaultStyle.clone()
	if err := style.validate(); err != nil {
		return ui.Size{}, err
	}
	return l.layout(context, constraints, style)
}

// LayoutResolved lays out the label with a complete style for this call.
// It bypasses the file theme without changing the constructor defaults.
func (l *Label) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	resolved, err := style.resolvedCopy()
	if err != nil {
		return ui.Size{}, err
	}
	return l.layout(context, constraints, resolved)
}

func (l *Label) measureText(context *ui.LayoutContext, text string, style Style) (ui.Size, error) {
	size, err := context.MeasureText(text, style.FontPath, style.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure label %q: %w", l.id, err)
	}
	return size, nil
}

func (l *Label) layout(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	textSize, err := l.measureText(context, l.text, style)
	if err != nil {
		return ui.Size{}, err
	}
	contentSize := ui.Size{
		Width:  textSize.Width + 2*style.Padding,
		Height: textSize.Height + 2*style.Padding,
	}.Constrain(style.contentConstraints(constraints))
	size := style.outerSize(contentSize).Constrain(constraints)
	l.style, l.textSize, l.size, l.fitted = style, textSize, size, nil
	return size, nil
}

// Paint records the label text command.
func (l *Label) Paint(context *ui.PaintContext) {
	contentContext := context.Child(l.style.contentOrigin())
	if l.fitted != nil {
		l.fitted.paint(contentContext)
		if l.accessibleName != "" && l.fitted.run.Text != "" {
			l.reportAccessibilityBounds(contentContext)
		}
		context.Append(contentContext.Commands())
		return
	}
	textContext := contentContext.Child(ui.Point{X: l.style.Padding, Y: l.style.Padding})
	textContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: l.textSize.Width, Height: l.textSize.Height},
		Color:    l.style.TextColor,
		Text:     l.text,
		FontPath: l.style.FontPath,
		FontSize: l.style.FontSize,
	})
	if l.accessibleName != "" && l.text != "" && l.style.TextColor.A != 0 {
		l.reportAccessibilityBounds(contentContext)
	}
	contentContext.Append(textContext.Commands())
	context.Append(contentContext.Commands())
}

// HandleEvent ignores input for a label.
func (l *Label) HandleEvent(*ui.EventContext, ui.Event) bool {
	return false
}
