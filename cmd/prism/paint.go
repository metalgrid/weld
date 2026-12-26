package main

import (
	"math"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/surface"
	"github.com/metalgrid/weld/internal/textfit"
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
	ctx            *ui.PaintContext
	effectsClip    *ui.Rect
	layout         ui.LayoutContext
	widgetLayout   ui.LayoutContext
	sizeChoiceMark func(float32) float32
	sizeButtonIcon func(string, float32) float32
	measured       map[textKey]ui.Size
	fonts          [16]fontKey
	fontCount      int
	err            error
}

type fontKey struct {
	font string
	size float32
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

func (p *painter) surfacePainter() surface.Painter {
	return surface.Painter{Context: p.ctx, EffectsClip: p.effectsClip}
}

func (p *painter) flat(r ui.Rect, c ui.Color, radius float32) {
	p.surfacePainter().Solid(r, c, radius)
}

func (p *painter) surface(r ui.Rect, class string, state visualState) {
	p.surfacePainter().Surface(r, p.binding(class, state).Surface())
}

func (p *painter) separator(r ui.Rect) { p.flat(r, p.style("line", 0).RGBA("background-color"), 0) }

func (p *painter) measure(text, font string, size float32) ui.Size {
	m, err := p.measureWidgetText(text, font, size)
	if err != nil && p.err == nil {
		p.err = err
	}
	return m
}

// cachedLayout shares the frame's text measurement cache across bound widgets.
func (p *painter) cachedLayout() *ui.LayoutContext {
	if p.widgetLayout.Measure == nil {
		p.widgetLayout.Measure = p.measureWidgetText
	}
	return &p.widgetLayout
}

func (p *painter) measureWidgetText(text, font string, size float32) (ui.Size, error) {
	key := textKey{text, font, size}
	if measured, ok := p.measured[key]; ok {
		return measured, nil
	}
	measured, err := p.layout.MeasureText(text, font, size)
	if err != nil {
		return ui.Size{}, err
	}
	p.measured[key] = measured
	return measured, nil
}

// fontSize keeps physical text in the GPU's 6–128px range at 1–2x.
// A mixed frame can contain at most 16 face/size pairs. Keep exact sizes
// until that budget fills, then reuse the nearest size of the same face.
func (p *painter) fontSize(font string, size float32) float32 {
	size = min(64, max(6, size))
	if p.fontCount == 0 {
		// Reserve a fallback for both faces, even if one is only used late.
		p.fonts[0] = fontKey{"", 14}
		p.fonts[1] = fontKey{icons.FontIdentifier, 13}
		p.fontCount = 2
	}
	var nearest float32
	distance := float32(65)
	for _, key := range p.fonts[:p.fontCount] {
		if key.font != font {
			continue
		}
		delta := max(size-key.size, key.size-size)
		if delta == 0 {
			return size
		}
		if delta < distance {
			nearest, distance = key.size, delta
		}
	}
	if p.fontCount < len(p.fonts) {
		p.fonts[p.fontCount] = fontKey{font, size}
		p.fontCount++
		return size
	}
	return nearest
}

func (p *painter) textSize(s presentation.Slots, fallback float32) float32 {
	return p.fontSize("", s.Pixels("font-size", fallback))
}

func (p *painter) text(r ui.Rect, text, class string, state visualState, a align) {
	s := p.style(class, state)
	c, ok := s.Color("color")
	if !ok {
		c, _ = p.style("window", 0).Color("color")
	}
	p.label(r, text, "", p.textSize(s, 14), c, a)
}

func (p *painter) glyph(r ui.Rect, glyph rune, class string, state visualState) {
	s := p.style(class, state)
	c, ok := s.Color("color")
	if !ok {
		c, _ = p.style("icon", 0).Color("color")
	}
	p.symbol(r, glyph, p.style("icon", 0).Pixels("font-size", 13), c)
}

func (p *painter) symbol(r ui.Rect, glyph rune, size float32, c ui.Color) {
	p.label(r, string(glyph), icons.FontIdentifier, p.fontSize(icons.FontIdentifier, size), c, center)
}

func (p *painter) label(r ui.Rect, text, font string, size float32, c ui.Color, a align) {
	if !valid(r) || c.A == 0 || text == "" {
		return
	}
	measure := textfit.Measurer(func(text, font string, size float32) (ui.Size, error) {
		// Prism records the first error on the frame and uses zero metrics
		// for failed measurements, including probes during truncation.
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
