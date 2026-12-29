package main

import (
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// referenceChoice is the frozen Prism painter from 9d17458. Keep this
// independent of widget layout so the parity checks catch shared regressions.
func (v *galleryView) referenceChoice(r ui.Rect, target ui.Element, class, label string, activationKey ui.Key, selected bool) {
	base := on(selected)
	if (*ui.EventContext)(nil).IsDisabled(target) {
		base |= disabled
	}
	s := v.state(target.ID(), base)
	if base&disabled == 0 {
		v.addElement(r, target, activationKey, v.binding(class, s))
	}
	style := v.style(class, s)
	h := min(r.Height, style.Pixels("height", 18))
	w := min(r.Width, style.Pixels("width", 18))
	b := rect(r.X, r.Y+(r.Height-h)/2, w, h)
	v.surface(b, class, s)
	mark := v.binding(class, s).Slots(presentation.Mark)
	c := mark.RGBA("background-color")
	switch class {
	case "check":
		if s&checked != 0 {
			v.referenceSymbol(b, icons.IconCheck, min(12, h*.63), c)
		}
	case "radio":
		if s&checked != 0 {
			dot := min(w, h) * .47
			v.flat(rect(b.X+(w-dot)/2, b.Y+(h-dot)/2, dot, dot), c, dot/2)
		}
	case "switch":
		dot := max(0, min(w, h)-4)
		x := b.X + 2
		if s&checked != 0 {
			x = b.X + w - dot - 2
		}
		v.flat(rect(x, b.Y+(h-dot)/2, dot, dot), c, dot/2)
	}
	v.referenceText(rect(r.X+w+9, r.Y, r.Width-w-9, r.Height), label, class, s, left)
}
