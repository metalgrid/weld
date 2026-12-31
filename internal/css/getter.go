package css

import "image/color"

// Length is a compiled length in pixels. An automatic size has Auto set and
// PX equal to zero; an explicit zero has Auto unset.
type Length struct {
	PX   float32
	Auto bool
}

// Color returns the straight-alpha color at a canonical slot. An absent slot
// or a slot of another kind returns the zero color and false.
func (s Style) Color(slot string) (color.NRGBA, bool) {
	v, ok := s.values[propertySlot(slot)].(rgbaValue)
	return v.nrgba(), ok
}

func (v rgbaValue) nrgba() color.NRGBA {
	return color.NRGBA{R: v.r, G: v.g, B: v.b, A: v.a}
}

// Length returns the length or automatic size at a canonical slot. An absent
// slot or a slot of another kind returns the zero length and false.
func (s Style) Length(slot string) (Length, bool) {
	v, ok := s.values[propertySlot(slot)].(lengthValue)
	return Length{PX: v.px, Auto: v.auto}, ok
}

// Factor returns the unitless factor at a canonical slot. An absent slot or a
// slot of another kind returns zero and false.
func (s Style) Factor(slot string) (float32, bool) {
	v, ok := s.values[propertySlot(slot)].(factorValue)
	return float32(v), ok
}

// Alignment returns the canonical keyword for an alignment or cursor slot.
// An absent slot or a slot of another kind returns an empty string and false.
func (s Style) Alignment(slot string) (string, bool) {
	v, ok := s.values[propertySlot(slot)].(keywordValue)
	return string(v), ok
}

// FontFamily returns the case-sensitive font name, or false if undeclared.
func (s Style) FontFamily() (string, bool) {
	v, ok := s.values[fontFamilySlot].(resourceNameValue)
	return string(v), ok
}

// SkinName returns the case-sensitive skin name. An explicit none returns an
// empty name and true; an undeclared background image returns false.
func (s Style) SkinName() (string, bool) {
	v, ok := s.values[backgroundImageSlot].(resourceNameValue)
	return string(v), ok
}
