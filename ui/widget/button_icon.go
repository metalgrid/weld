package widget

import (
	"fmt"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

type buttonRun struct {
	text, font string
	fontSize   float32
	color      ui.Color
	size       ui.Size
	box        ui.Rect
}

func (r buttonRun) paint(context *ui.PaintContext, leftAligned bool) {
	if r.text == "" {
		return
	}
	x := r.box.X
	if !leftAligned {
		x += (r.box.Width - r.size.Width) / 2
	}
	label := context.Child(ui.Point{})
	label.SetClip(r.box)
	label.AddPixelAligned(ui.PaintCommand{
		Type: ui.PaintText,
		Rect: ui.Rect{X: x, Y: r.box.Y + (r.box.Height-r.size.Height)/2,
			Width: r.size.Width, Height: r.size.Height},
		Color: r.color, Text: r.text, FontPath: r.font, FontSize: r.fontSize,
	})
	context.Append(label.Commands())
}

type buttonIcon struct {
	buttonRun
	width, left, right, gap float32
}

func (b *Button) measureIcon(context *ui.LayoutContext, style Style, slots presentation.Slots, sizeFont func(string, float32) float32) (buttonIcon, error) {
	fontSize := slots.Pixels("font-size", style.FontSize)
	color, hasColor := slots.Color("color")
	if !hasColor {
		color = style.TextColor
	}
	width := slots.Pixels("width", -1)
	if width == 0 || fontSize == 0 || color.A == 0 {
		return buttonIcon{}, nil
	}
	if sizeFont != nil {
		fontSize = sizeFont(b.iconFont, fontSize)
	}
	size, err := context.MeasureText(b.iconText, b.iconFont, fontSize)
	if err != nil {
		return buttonIcon{}, fmt.Errorf("widget: measure button %q icon: %w", b.id, err)
	}
	if width < 0 {
		width = size.Width
	}
	return buttonIcon{
		buttonRun: buttonRun{text: b.iconText, font: b.iconFont, fontSize: fontSize, color: color, size: size},
		width:     width, left: slots.Pixels("padding-left", 0), right: slots.Pixels("padding-right", 0), gap: slots.Pixels("gap", 0),
	}, nil
}

func (i buttonIcon) advance() float32 { return i.left + i.width + i.right + i.gap }

// place reports whether a mixed icon reserves space independently of whether
// its measured glyph fits in that space.
func (i buttonIcon) place(box ui.Rect, mixed bool) (buttonRun, bool) {
	if i.text == "" || box.Height <= 0 {
		return buttonRun{}, false
	}
	if mixed {
		// Leave room beyond the caption's trailing reserve before using the
		// mixed layout, but don't subtract that reserve from its clip.
		if box.Width <= i.advance()+i.right {
			return buttonRun{}, false
		}
		box.X += i.left
		box.Width = i.width
	}
	if i.size.Width <= 0 || i.size.Width > box.Width {
		return buttonRun{}, mixed
	}
	i.box = box
	return i.buttonRun, mixed
}
