package surface

import "github.com/metalgrid/weld/ui"

// WithSwitchTrackPaint applies current paint values to a Switch's laid-out
// track surface. A named track fill can replace the host color (including the
// bottom of a top-to-bottom fill) without changing the other layers.
func (s Style) WithSwitchTrackPaint(live Style, fill ui.Color, gradient *ui.Gradient, image *ui.NineTile) Style {
	s.background, s.hasBackground = fill, true
	s.border, s.top, s.hasTop, s.highlight = live.border, live.top, live.hasTop, live.highlight
	for i := range s.effects {
		s.effects[i].color = live.effects[i].color
	}
	return s.WithBackground(fill, s.radius, gradient, image)
}
