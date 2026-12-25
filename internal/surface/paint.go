// Package surface turns resolved CSS styles into backend-neutral paint commands.
// Callers own selector matching, interaction state, and layout.
package surface

import (
	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/ui"
)

// Parts holds the resolved styles for a surface's decorative layers.
type Parts struct {
	Top, Highlight, Shadow, Glow css.Style
}

// Style holds the paint values for a surface, independent of its bounds.
type Style struct {
	radius, borderWidth float32
	border, background  ui.Color
	top                 ui.Color
	hasTop              bool
	highlight           ui.Color
	highlightHeight     float32
	effects             [2]effect
}

type effect struct {
	color  ui.Color
	shadow ui.Shadow
}

// NewStyle resolves paint values once so drawing needs no CSS slot lookups.
func NewStyle(base css.Style, parts Parts) Style {
	top, hasTop := parts.Top.Color("background-color")
	return Style{
		radius:      min(64, pixels(base, "border-radius", 0)),
		borderWidth: pixels(base, "border-width", 0),
		border:      paintColor(base, "border-color"),
		background:  paintColor(base, "background-color"),
		top:         ui.Color(top), hasTop: hasTop,
		highlight:       paintColor(parts.Highlight, "background-color"),
		highlightHeight: pixels(parts.Highlight, "height", 1),
		effects:         [2]effect{newEffect(parts.Shadow), newEffect(parts.Glow)},
	}
}

func newEffect(s css.Style) effect {
	return effect{
		color: paintColor(s, "background-color"),
		shadow: ui.Shadow{
			Blur:   min(64, pixels(s, "height", 4)),
			Spread: min(64, pixels(s, "width", 0)),
			Offset: ui.Point{Y: min(128, pixels(s, "margin-top", 0))},
		},
	}
}

// Fill holds the paint values for the filled portion of a track.
type Fill struct {
	top, bottom       ui.Color
	hasTop, hasBottom bool
	radius            float32
}

// NewFill resolves both gradient stops, preserving the distinction between an
// omitted stop and an explicitly transparent one.
func NewFill(s css.Style) Fill {
	top, hasTop := s.Color("color")
	bottom, hasBottom := s.Color("background-color")
	return Fill{ui.Color(top), ui.Color(bottom), hasTop, hasBottom, min(64, pixels(s, "border-radius", 64))}
}

// Painter appends commands to Context, which translates and clips them. Set
// EffectsClip in the same coordinate space as the draw bounds to omit shadows
// that would extend outside a viewport; it does not set the context's clip.
type Painter struct {
	Context     *ui.PaintContext
	EffectsClip *ui.Rect
}

// Surface draws the shadow, glow, border, background, and highlight in order.
func (p Painter) Surface(r ui.Rect, s Style) {
	if !drawable(r) {
		return
	}
	radius := min(s.radius, r.Width/2, r.Height/2)
	for _, e := range s.effects {
		if e.color.A == 0 {
			continue
		}
		e.shadow.Radius = radius
		// PaintContext expands shadow clips to their full bounds. Skip effects
		// crossing a viewport rather than painting over adjacent content.
		if clip := p.EffectsClip; clip != nil {
			b := e.shadow.Bounds(r)
			if b.X < clip.X || b.Y < clip.Y || b.X+b.Width > clip.X+clip.Width || b.Y+b.Height > clip.Y+clip.Height {
				continue
			}
		}
		p.Context.Add(ui.PaintCommand{Type: ui.PaintShadow, Rect: r, Color: e.color, Shadow: e.shadow})
	}
	if w := min(s.borderWidth, r.Width/2, r.Height/2); s.border.A > 0 && w > 0 {
		p.Solid(r, s.border, radius)
		r = ui.Rect{X: r.X + w, Y: r.Y + w, Width: r.Width - 2*w, Height: r.Height - 2*w}
		radius = max(0, radius-w)
	}
	if !drawable(r) {
		return
	}
	if s.hasTop {
		p.gradient(r, s.top, s.background, radius)
	} else {
		p.Solid(r, s.background, radius)
	}
	x := max(1, radius*.75)
	h := min(s.highlightHeight, r.Height)
	p.Solid(ui.Rect{X: r.X + x, Y: r.Y, Width: r.Width - 2*x, Height: h}, s.highlight, min(h/2, 64))
}

// Fill paints a fraction of the supplied inner track bounds from the left.
// The caller owns any track inset and supplies a fraction between zero and one.
func (p Painter) Fill(r ui.Rect, s Fill, fraction float32) {
	r.Width *= fraction
	if !drawable(r) {
		return
	}
	radius := min(s.radius, r.Width/2, r.Height/2)
	switch {
	case s.hasTop && s.hasBottom:
		p.gradient(r, s.top, s.bottom, radius)
	case s.hasTop:
		p.Solid(r, s.top, radius)
	default:
		p.Solid(r, s.bottom, radius)
	}
}

// Solid paints a rectangle or rounded rectangle unless it is empty or invisible.
func (p Painter) Solid(r ui.Rect, c ui.Color, radius float32) {
	if c.A == 0 || !drawable(r) {
		return
	}
	cmd := ui.PaintCommand{Type: ui.PaintRect, Rect: r, Color: c}
	if radius > 0 {
		cmd.Type = ui.PaintRoundedRect
		cmd.RoundedRect.Radius = radius
	}
	p.Context.Add(cmd)
}

func (p Painter) gradient(r ui.Rect, top, bottom ui.Color, radius float32) {
	p.Context.Add(ui.PaintCommand{Type: ui.PaintGradient, Rect: r, RoundedRect: ui.RoundedRect{Radius: radius},
		Gradient: ui.Gradient{From: top, To: bottom, Direction: ui.GradientToBottom}})
}

func drawable(r ui.Rect) bool { return r.Width > 0 && r.Height > 0 }

func pixels(s css.Style, slot string, fallback float32) float32 {
	if v, ok := s.Length(slot); ok && !v.Auto {
		return v.PX
	}
	return fallback
}

func paintColor(s css.Style, slot string) ui.Color {
	v, _ := s.Color(slot)
	return ui.Color(v)
}
