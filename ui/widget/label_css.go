package widget

import (
	"fmt"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/textcell"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
)

// fittedLabel retains the complete run so setters and failed layouts cannot
// change its payload independently of the measured geometry.
type fittedLabel struct {
	run   textcell.Run
	cell  ui.Rect
	align textcell.Align
}

func (l *Label) layoutCSS(context *ui.LayoutContext, constraints ui.Constraints, style Style, host presentation.Slots, fixedBox bool) (ui.Size, error) {
	justify, explicit := host.Alignment("justify-content")
	if !explicit && !fixedBox {
		return l.layout(context, constraints, style)
	}

	// A caller's measurer may call SetText. Fit and commit the same text we
	// measured; the replacement is for the next layout.
	text := l.text
	textSize, err := l.measureText(context, text, style)
	if err != nil {
		return ui.Size{}, err
	}
	padding, _ := paddingFromSlots(host, uniformPadding(style.Padding))
	preferredWidth := host.Pixels("width", -1)
	autoWidth := preferredWidth < 0
	if autoWidth {
		preferredWidth = textSize.Width + padding.Horizontal()
	}
	preferred := ui.Size{Width: preferredWidth, Height: host.Pixels("height", textSize.Height+padding.Vertical())}
	size := style.outerSize(preferred.Constrain(style.contentConstraints(constraints))).Constrain(constraints)
	insets := style.layoutInsets()
	paint := fittedLabel{cell: ui.Rect{
		X: padding.Left, Y: padding.Top,
		Width:  size.Width - insets.Horizontal() - padding.Horizontal(),
		Height: size.Height - insets.Vertical() - padding.Vertical(),
	}}
	// With one item, space-between is start, while around and evenly center it.
	switch justify {
	case "center", "space-around", "space-evenly":
		paint.align = textcell.Center
	case "end":
		paint.align = textcell.Right
	}
	if paint.cell.Width > 0 && paint.cell.Height > 0 && finiteDimension(paint.cell.Width) && finiteDimension(paint.cell.Height) && style.TextColor.A != 0 {
		fitWidth := paint.cell.Width
		// An auto box that reached its natural outer width already includes the
		// full run. Subtracting fractional insets can lose a bit of that width;
		// keep the measured run eligible without enlarging the paint clip.
		if autoWidth && size.Width >= preferredWidth+insets.Horizontal() {
			fitWidth = max(fitWidth, textSize.Width)
		}
		fittedText, fittedSize, err := textfit.Measurer(context.MeasureText).FitMeasured(text, style.FontPath, style.FontSize, fitWidth, textSize)
		if err != nil {
			return ui.Size{}, fmt.Errorf("widget: fit label %q: %w", l.id, err)
		}
		paint.run = textcell.Run{Text: fittedText, Font: style.FontPath, FontSize: style.FontSize, Color: style.TextColor, Size: fittedSize}
	}
	if l.fitted == nil {
		l.fitted = new(fittedLabel)
	}
	*l.fitted, l.style, l.size = paint, style, size
	return size, nil
}

func (f *fittedLabel) paint(context *ui.PaintContext) {
	f.run.Paint(context, f.cell, f.align, textcell.SnapWindow)
}
