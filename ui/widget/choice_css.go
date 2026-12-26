package widget

import "github.com/metalgrid/weld/ui"

// choiceRow applies the parent constraints to the whole control, not just its
// indicator. Margin and the typed host shadow sit outside the row border box.
func choiceRow(style Style, constraints ui.Constraints, preferred ui.Size) (ui.Size, ui.Rect) {
	size := style.outerSize(preferred.Constrain(style.contentConstraints(constraints))).Constrain(constraints)
	insets := style.layoutInsets()
	return size, ui.Rect{Width: max(0, size.Width-insets.Horizontal()), Height: max(0, size.Height-insets.Vertical())}
}

// choiceBoxes fits a left-hand indicator and the remaining caption inside a
// padded row. Each is vertically centered independently of the other.
func choiceBoxes(row ui.Rect, preferred ui.Size, padding, gap float32) (indicator, label ui.Rect) {
	w := max(0, row.Width-2*padding)
	h := max(0, row.Height-2*padding)
	indicator = ui.Rect{X: padding, Width: min(w, preferred.Width), Height: min(h, preferred.Height)}
	indicator.Y = padding + (h-indicator.Height)/2
	label = ui.Rect{X: padding + indicator.Width + gap, Y: padding, Width: max(0, w-indicator.Width-gap), Height: h}
	return indicator, label
}

type choiceText struct {
	box        ui.Rect
	size       ui.Size
	text, font string
	fontSize   float32
	color      ui.Color
}

func (t choiceText) paint(context *ui.PaintContext, centered bool) {
	if t.text == "" {
		return
	}
	x := t.box.X
	if centered {
		x += (t.box.Width - t.size.Width) / 2
	}
	label := context.Child(ui.Point{})
	label.SetClip(t.box)
	label.AddPixelAligned(ui.PaintCommand{Type: ui.PaintText,
		Rect: ui.Rect{X: x, Y: t.box.Y + (t.box.Height-t.size.Height)/2, Width: t.size.Width, Height: t.size.Height},
		Text: t.text, FontPath: t.font, FontSize: t.fontSize, Color: t.color,
	})
	context.Append(label.Commands())
}
