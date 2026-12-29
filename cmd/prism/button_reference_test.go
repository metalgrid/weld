package main

import "github.com/metalgrid/weld/ui"

// referenceButton freezes the f5f527c gallery button painter. Keep it independent
// of widget.Button and the retained gallery button path.
func (v *galleryView) referenceButton(r ui.Rect, id ui.ID, class, label string, glyph rune, base visualState, action func()) {
	s := v.state(id, base)
	if base&disabled == 0 {
		v.add(id, r, v.binding(class, s), action)
	}
	v.surface(r, class, s)
	inner := inset(r, 5, 0)
	if glyph != 0 && label == "" {
		v.referenceGlyph(inner, glyph, class, s)
		return
	}
	a := center
	if glyph != 0 && inner.Width > 30 {
		v.referenceGlyph(rect(inner.X+2, inner.Y, 21, inner.Height), glyph, class, s)
		inner = rect(inner.X+28, inner.Y, inner.Width-28, inner.Height)
		a = left
	}
	v.referenceText(inner, label, class, s, a)
}
