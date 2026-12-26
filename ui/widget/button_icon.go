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

type buttonIconPaint struct {
	buttonRun
	mixed bool
}

func (b *Button) measureIcon(context *ui.LayoutContext, style Style, slots presentation.Slots) (buttonIcon, error) {
	fontSize := slots.Pixels("font-size", style.FontSize)
	color, hasColor := slots.Color("color")
	if !hasColor {
		color = style.TextColor
	}
	width := slots.Pixels("width", -1)
	if width == 0 || fontSize == 0 || color.A == 0 {
		return buttonIcon{}, nil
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

func (i buttonIcon) place(box ui.Rect, mixed bool) buttonIconPaint {
	if i.text == "" || box.Height <= 0 || i.size.Width <= 0 {
		return buttonIconPaint{}
	}
	if mixed {
		// Reserve space on the caption's trailing edge when deciding whether
		// to show the icon, but don't subtract it from the caption's clip.
		if box.Width <= i.advance()+i.right {
			return buttonIconPaint{}
		}
		box.X += i.left
		box.Width = i.width
	}
	if i.size.Width > box.Width {
		return buttonIconPaint{}
	}
	i.box = box
	return buttonIconPaint{buttonRun: i.buttonRun, mixed: mixed}
}
