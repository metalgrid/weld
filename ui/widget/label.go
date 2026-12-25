package widget

import (
	"fmt"

	"github.com/metalgrid/weld/ui"
)

// Label displays a single line of text.
type Label struct {
	styleMetadata
	id       ui.ID
	text     string
	style    Style
	textSize ui.Size
}

// NewLabel creates a text label.
func NewLabel(id ui.ID, text string, style Style) *Label {
	return &Label{id: id, text: text, style: style, typeName: "label", defaultStyle: style}
}

// ID returns the stable label identifier.
func (l *Label) ID() ui.ID {
	return l.id
}

// SetText updates the label contents.
func (l *Label) SetText(text string) {
	l.text = text
}

// SetFont changes the label font path and size.
func (l *Label) SetFont(fontPath string, fontSize float32) {
	l.style.FontPath = fontPath
	l.style.FontSize = fontSize
	l.defaultStyle.FontPath = fontPath
	l.defaultStyle.FontSize = fontSize
}

// Layout measures the label and applies its padding.
func (l *Label) Layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	if err := l.resolveStyle(context, l, &l.style); err != nil {
		return ui.Size{}, err
	}
	if err := l.style.validate(); err != nil {
		return ui.Size{}, err
	}
	return l.layout(context, constraints)
}

// LayoutResolved lays out the label with a complete style for this call.
// It bypasses stylesheet and inline declarations without changing them or the
// constructor defaults.
func (l *Label) LayoutResolved(context *ui.LayoutContext, constraints ui.Constraints, style Style) (ui.Size, error) {
	resolved, err := style.resolvedCopy()
	if err != nil {
		return ui.Size{}, err
	}
	l.style = resolved
	return l.layout(context, constraints)
}

func (l *Label) layout(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
	contentConstraints := l.style.contentConstraints(constraints)
	textSize, err := context.MeasureText(l.text, l.style.FontPath, l.style.FontSize)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: measure label %q: %w", l.id, err)
	}
	l.textSize = textSize
	contentSize := ui.Size{
		Width:  textSize.Width + 2*l.style.Padding,
		Height: textSize.Height + 2*l.style.Padding,
	}.Constrain(contentConstraints)
	return l.style.outerSize(contentSize).Constrain(constraints), nil
}

// Paint records the label text command.
func (l *Label) Paint(context *ui.PaintContext) {
	contentContext := context.Child(l.style.contentOrigin())
	textContext := contentContext.Child(ui.Point{X: l.style.Padding, Y: l.style.Padding})
	textContext.Add(ui.PaintCommand{
		Type:     ui.PaintText,
		Rect:     ui.Rect{Width: l.textSize.Width, Height: l.textSize.Height},
		Color:    l.style.TextColor,
		Text:     l.text,
		FontPath: l.style.FontPath,
		FontSize: l.style.FontSize,
	})
	contentContext.Append(textContext.Commands())
	context.Append(contentContext.Commands())
}

// HandleEvent ignores input for a label.
func (l *Label) HandleEvent(*ui.EventContext, ui.Event) bool {
	return false
}
