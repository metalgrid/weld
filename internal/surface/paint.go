// Package surface turns resolved CSS styles into backend-neutral paint commands.
// Callers own selector matching, interaction state, and layout.
package surface

import (
	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/imageasset"
	"github.com/metalgrid/weld/internal/overlaygeom"
	"github.com/metalgrid/weld/ui"
)

// Parts holds the resolved styles for a surface's decorative layers.
type Parts struct {
	Top, Highlight, Shadow, Glow css.Style
}

// Style holds the paint values for a surface, independent of its bounds.
type Style struct {
	radius, borderWidth      float32
	border, background       ui.Color
	hasBackground, hasRadius bool
	top                      ui.Color
	hasTop                   bool
	highlight                ui.Color
	highlightHeight          float32
	effects                  [2]effect
	gradient                 *ui.Gradient
	image                    *ui.NineTile
}

type effect struct {
	color  ui.Color
	shadow ui.Shadow
}

// NewStyle resolves paint values once so drawing needs no CSS slot lookups.
// Keep geometry even for transparent layers: a later paint can replace colors
// without resolving geometry again.
func NewStyle(base css.Style, parts Parts) Style {
	top, hasTop := parts.Top.Color("background-color")
	background, hasBackground := base.Color("background-color")
	radius, hasRadius := base.Length("border-radius")
	return Style{
		radius:      min(64, radius.PX),
		hasRadius:   hasRadius && !radius.Auto,
		borderWidth: pixels(base, "border-width", 0),
		border:      paintColor(base, "border-color"),
		background:  ui.Color(background), hasBackground: hasBackground,
		top: ui.Color(top), hasTop: hasTop,
		highlight:       paintColor(parts.Highlight, "background-color"),
		highlightHeight: pixels(parts.Highlight, "height", 1),
		effects:         [2]effect{newEffect(parts.Shadow), newEffect(parts.Glow)},
	}
}

// WithBackground supplies the resolved host background and radius. CSS values
// already present in s take precedence; the host values fill missing slots.
// The optional gradient and image are copied so later caller changes do not
// alter this paint style. A nine-tile image takes precedence over all fills.
func (s Style) WithBackground(color ui.Color, radius float32, gradient *ui.Gradient, image *ui.NineTile) Style {
	if !s.hasBackground {
		s.background = color
	}
	if !s.hasRadius {
		s.radius = min(64, radius)
	}
	if gradient != nil {
		s.gradient = new(*gradient)
	} else {
		s.gradient = nil
	}
	if image != nil {
		s.image = new(*image)
	} else {
		s.image = nil
	}
	return s
}

// WithSolidBackground replaces the surface's interior fill, including its
// top stop, without changing its border, highlight, or effects.
func (s Style) WithSolidBackground(color ui.Color) Style {
	s.background, s.hasBackground = color, true
	s.hasTop, s.gradient, s.image = false, nil, nil
	return s
}

// HasLayers reports whether a visible CSS border or decorative part needs the
// surface painter. Host-only backgrounds and typed host shadows stay with the
// widget, which can paint them without the richer surface path.
func (s Style) HasLayers() bool {
	if s.border.A > 0 && s.borderWidth > 0 || s.hasTop {
		return true
	}
	if s.highlight.A > 0 && s.highlightHeight > 0 {
		return true
	}
	for _, e := range s.effects {
		if e.color.A > 0 {
			return true
		}
	}
	return false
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

// HasStops reports whether either fill stop was explicitly set, even to transparent.
func (f Fill) HasStops() bool { return f.hasTop || f.hasBottom }

// Painter appends commands to Context, which translates and clips them. Set
// EffectsClip in the same coordinate space as the draw bounds to omit shadows
// that would extend outside a viewport; it does not set the context's clip.
type Painter struct {
	Context     *ui.PaintContext
	EffectsClip *ui.Rect
}

// Surface draws the shadow, glow, border, background, and highlight in order.
func (p Painter) Surface(r ui.Rect, s Style) {
	p.SurfaceWithSkin(r, s, ui.NineSlice{})
}

// SurfaceWithSkin replaces the background with skin without changing the other
// surface layers. The skin maps to the full bounds but paints inside the border.
// A zero skin uses the normal background.
func (p Painter) SurfaceWithSkin(r ui.Rect, s Style, skin ui.NineSlice) {
	if !drawable(r) {
		return
	}
	bounds := r
	radius := min(s.radius, r.Width/2, r.Height/2)
	for _, e := range s.effects {
		e.shadow.Radius = radius
		p.Shadow(r, e.color, e.shadow)
	}
	if w := min(s.borderWidth, r.Width/2, r.Height/2); s.border.A > 0 && w > 0 {
		p.Solid(r, s.border, radius)
		r = ui.Rect{X: r.X + w, Y: r.Y + w, Width: r.Width - 2*w, Height: r.Height - 2*w}
		radius = max(0, radius-w)
	}
	if !drawable(r) {
		return
	}
	switch {
	case skin != (ui.NineSlice{}):
		if r == bounds {
			_ = p.Context.DrawNineSlice(skin, bounds)
			break
		}
		background := p.Context.Child(ui.Point{})
		// A rounded mask carries the complete interior. Keep its viewport
		// clip separate so the border and the image round it identically.
		if radius == 0 {
			background.SetClip(r)
		}
		_ = background.DrawNineSlice(skin, bounds)
		commands := background.Commands()
		origin, _, _ := overlaygeom.Geometry(background)
		inner := imageasset.RoundedMask{Left: origin.X + r.X, Top: origin.Y + r.Y, Radius: radius}
		inner.Right, inner.Bottom = inner.Left+r.Width, inner.Top+r.Height
		var mask *imageasset.RoundedMask
		if radius > 0 {
			mask = &inner
		}
		// The GPU rounds viewport clips outward. Restrict cell coverage as
		// well so a fractional inset cannot paint over a border pixel.
		for i := range commands {
			cmd := &commands[i]
			cell := imageasset.TileOf(cmd)
			left, top := max(cell.Left, inner.Left), max(cell.Top, inner.Top)
			right, bottom := min(cell.Right, inner.Right), min(cell.Bottom, inner.Bottom)
			imageasset.SetTile(cmd, &imageasset.Tile{Left: left, Top: top, Right: max(left, right), Bottom: max(top, bottom), Mask: mask})
		}
		p.Context.Append(commands)
	case s.image != nil && s.image.Path != "":
		p.Context.Add(ui.PaintCommand{Type: ui.PaintNineTile, Rect: r, NineTile: new(*s.image)})
	case s.hasTop:
		p.gradient(r, s.top, s.background, radius)
	case s.gradient != nil:
		// Match the widget's rounded base beneath a standard gradient.
		if radius > 0 {
			p.Solid(r, s.background, radius)
		}
		p.Context.Add(ui.PaintCommand{Type: ui.PaintGradient, Rect: r, Color: s.background,
			RoundedRect: ui.RoundedRect{Radius: radius}, Gradient: *s.gradient})
	default:
		p.Solid(r, s.background, radius)
	}
	x := max(1, radius*.75)
	h := min(s.highlightHeight, r.Height)
	p.Solid(ui.Rect{X: r.X + x, Y: r.Y, Width: r.Width - 2*x, Height: h}, s.highlight, min(h/2, 64))
}

// Shadow paints an effect only when it fits inside the inherited viewport.
func (p Painter) Shadow(r ui.Rect, color ui.Color, shadow ui.Shadow) {
	if color.A == 0 || !drawable(r) {
		return
	}
	// PaintContext expands shadow clips to their full bounds. Skip effects
	// crossing a viewport rather than painting over adjacent content.
	if clip := p.EffectsClip; clip != nil {
		b := shadow.Bounds(r)
		if b.X < clip.X || b.Y < clip.Y || b.X+b.Width > clip.X+clip.Width || b.Y+b.Height > clip.Y+clip.Height {
			return
		}
	}
	p.Context.Add(ui.PaintCommand{Type: ui.PaintShadow, Rect: r, Color: color, Shadow: shadow})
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
