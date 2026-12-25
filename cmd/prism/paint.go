package main

import (
	"math"
	"strings"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
)

type align uint8

const (
	left align = iota
	center
	right
)

type painter struct {
	styledFrame
	ctx         *ui.PaintContext
	effectsClip *ui.Rect
	layout      ui.LayoutContext
	measured    map[textKey]ui.Size
	err         error
}

type textKey struct {
	text, font string
	size       float32
}

func rect(x, y, w, h float32) ui.Rect {
	return ui.Rect{X: x, Y: y, Width: max(0, w), Height: max(0, h)}
}

func inset(r ui.Rect, x, y float32) ui.Rect {
	return rect(r.X+x, r.Y+y, r.Width-2*x, r.Height-2*y)
}

func valid(r ui.Rect) bool { return r.Width > 0 && r.Height > 0 }

func (p *painter) flat(r ui.Rect, c ui.Color, radius float32) {
	if c.A == 0 || !valid(r) {
		return
	}
	cmd := ui.PaintCommand{Type: ui.PaintRect, Rect: r, Color: c}
	if radius > 0 {
		cmd.Type = ui.PaintRoundedRect
		cmd.RoundedRect.Radius = radius
	}
	p.ctx.Add(cmd)
}

func (p *painter) surface(r ui.Rect, class string, state visualState) {
	if !valid(r) {
		return
	}
	s := p.style(class, "", state)
	radius := min(64, s.px("border-radius", 0), r.Width/2, r.Height/2)
	for _, part := range []string{"shadow", "glow"} {
		a := p.style(class, part, state)
		c := a.rgba("background-color")
		if c.A == 0 {
			continue
		}
		shadow := ui.Shadow{Radius: radius, Blur: min(64, a.px("height", 4)),
			Spread: min(64, a.px("width", 0)), Offset: ui.Point{Y: min(128, a.px("margin-top", 0))}}
		// The backend deliberately expands shadow clips to their full bounds.
		// Omit shadows crossing the scroll viewport so they cannot cover chrome.
		if clip := p.effectsClip; clip != nil {
			b := shadow.Bounds(r)
			if b.X < clip.X || b.Y < clip.Y || b.X+b.Width > clip.X+clip.Width || b.Y+b.Height > clip.Y+clip.Height {
				continue
			}
		}
		p.ctx.Add(ui.PaintCommand{Type: ui.PaintShadow, Rect: r, Color: c, Shadow: shadow})
	}
	border := s.rgba("border-color")
	bw := min(s.px("border-width", 0), r.Width/2, r.Height/2)
	if border.A > 0 && bw > 0 {
		p.flat(r, border, radius)
		r = inset(r, bw, bw)
		radius = max(0, radius-bw)
	}
	if !valid(r) {
		return
	}
	bottom := s.rgba("background-color")
	if top, ok := p.style(class, "top", state).Color("background-color"); ok {
		p.ctx.Add(ui.PaintCommand{Type: ui.PaintGradient, Rect: r, RoundedRect: ui.RoundedRect{Radius: radius},
			Gradient: ui.Gradient{From: ui.Color(top), To: bottom, Direction: ui.GradientToBottom}})
	} else {
		p.flat(r, bottom, radius)
	}
	a := p.style(class, "highlight", state)
	x := max(1, radius*.75)
	h := min(a.px("height", 1), r.Height)
	p.flat(rect(r.X+x, r.Y, r.Width-2*x, h), a.rgba("background-color"), min(h/2, 64))
}

func (p *painter) separator(r ui.Rect) { p.flat(r, p.style("line", "", 0).rgba("background-color"), 0) }

func (p *painter) measure(text, font string, size float32) ui.Size {
	key := textKey{text, font, size}
	if m, ok := p.measured[key]; ok {
		return m
	}
	m, err := p.layout.MeasureText(text, font, size)
	if err != nil {
		if p.err == nil {
			p.err = err
		}
		return ui.Size{}
	}
	p.measured[key] = m
	return m
}

func (p *painter) text(r ui.Rect, text, class string, state visualState, a align) {
	s := p.style(class, "", state)
	c, ok := s.Color("color")
	if !ok {
		c, _ = p.style("window", "", 0).Color("color")
	}
	p.label(r, text, "", min(80, max(1, s.px("font-size", 14))), ui.Color(c), a)
}

func (p *painter) glyph(r ui.Rect, glyph rune, class string, state visualState) {
	s := p.style(class, "", state)
	c, ok := s.Color("color")
	if !ok {
		c, _ = p.style("icon", "", 0).Color("color")
	}
	p.symbol(r, glyph, min(48, max(1, p.style("icon", "", 0).px("font-size", 13))), ui.Color(c))
}

func (p *painter) symbol(r ui.Rect, glyph rune, size float32, c ui.Color) {
	p.label(r, string(glyph), icons.FontIdentifier, size, c, center)
}

func (p *painter) label(r ui.Rect, text, font string, size float32, c ui.Color, a align) {
	if !valid(r) || c.A == 0 || text == "" {
		return
	}
	m := p.measure(text, font, size)
	if m.Width > r.Width && font == "" {
		// Fit complete UTF-8 characters and keep the remaining width available
		// to adjacent controls, regardless of the edited font size.
		prefix := []rune(text)
		lo, hi := 0, len(prefix)
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if p.measure(string(prefix[:mid])+"…", font, size).Width <= r.Width {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		text = strings.TrimRight(string(prefix[:lo]), " ") + "…"
		m = p.measure(text, font, size)
	}
	if m.Width <= 0 || m.Width > r.Width {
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
