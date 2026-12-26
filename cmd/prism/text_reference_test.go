package main

import (
	"math"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/textfit"
	"github.com/metalgrid/weld/ui"
)

func (p *painter) referenceText(r ui.Rect, text, class string, state visualState, a align) {
	s := p.style(class, state)
	c, ok := s.Color("color")
	if !ok {
		c, _ = p.style("window", 0).Color("color")
	}
	p.referenceLabel(r, text, "", p.textSize(s, 14), c, a)
}

func (p *painter) referenceGlyph(r ui.Rect, glyph rune, class string, state visualState) {
	c, ok := p.style(class, state).Color("color")
	if !ok {
		c, _ = p.style("icon", 0).Color("color")
	}
	p.referenceSymbol(r, glyph, p.style("icon", 0).Pixels("font-size", 13), c)
}

func (p *painter) referenceSymbol(r ui.Rect, glyph rune, size float32, c ui.Color) {
	p.referenceLabel(r, string(glyph), icons.FontIdentifier, p.fontSize(icons.FontIdentifier, size), c, center)
}

// referenceLabel freezes the old Prism placement and command emission for
// retained widget parity checks. Fitting and font resolution are unchanged.
func (p *painter) referenceLabel(r ui.Rect, text, font string, size float32, c ui.Color, a align) {
	if !valid(r) || c.A == 0 || text == "" {
		return
	}
	measure := textfit.Measurer(func(text, font string, size float32) (ui.Size, error) {
		return p.measure(text, font, size), nil
	})
	text, m, _ := measure.Fit(text, font, size, r.Width)
	if text == "" {
		return
	}
	x := r.X
	switch a {
	case center:
		x += (r.Width - m.Width) / 2
	case right:
		x += r.Width - m.Width
	}
	y := r.Y + (r.Height-m.Height)/2
	p.ctx.Add(ui.PaintCommand{Type: ui.PaintText, Rect: rect(float32(math.Round(float64(x))), float32(math.Round(float64(y))), m.Width, m.Height),
		Color: c, Text: text, FontPath: font, FontSize: size, Clip: &r})
}
