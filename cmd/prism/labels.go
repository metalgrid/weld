package main

import (
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const chromeFontSize = 14

type chromeLabel struct {
	*widget.Label
	class string
}

func newChromeLabel(id ui.ID, class, text string) chromeLabel {
	return chromeLabel{Label: widget.NewLabel(id, text, widget.Style{FontSize: chromeFontSize}), class: class}
}

func (l chromeLabel) layoutInCell(ctx *ui.LayoutContext, box ui.Size, style presentation.LayoutStyle) error {
	style.FixedBorderBox = true
	_, err := presentation.LayoutBound(l.Label, ctx, ui.Constraints{Min: box, Max: box}, style)
	return err
}

func (p *painter) paintChromeLabel(r ui.Rect, l chromeLabel) {
	binding := p.binding(l.class, 0)
	host := binding.Slots(presentation.Host)
	fallback := p.style("window", 0).RGBA("color")
	fontSize := p.textSize(host, chromeFontSize)
	ink, ok := host.Color("color")
	if !ok {
		ink = fallback
	}
	// As with the legacy text painter, reserve the font key but do not
	// measure labels that cannot paint.
	if !valid(r) || ink.A == 0 {
		return
	}
	box := ui.Size{Width: r.Width, Height: r.Height}
	if err := l.layoutInCell(p.cachedLayout(), box, presentation.LayoutStyle{
		Binding: binding, TextColorFallback: fallback, FontSize: fontSize,
	}); err != nil {
		if p.err == nil {
			p.err = err
		}
		return
	}
	ctx := p.ctx.Child(ui.Point{X: r.X, Y: r.Y})
	l.Paint(ctx)
	p.ctx.Append(ctx.Commands())
}
