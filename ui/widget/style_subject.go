package widget

import (
	"errors"
	"strings"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

// ThemeOptions registers custom subjects and named resources for both loaders.
// Loaders snapshot the registrations. Supply the same Fonts to the window.
type ThemeOptions struct {
	Subjects []StyleSubject
	Fonts    map[string]ui.Font
	Skins    map[string]ui.NineSlice
}

// StyleSubject describes one custom drawing target. Key identifies it to
// StyleFrame, not to CSS. Key and Type are required. States admits every
// combination of the listed flags, including zero.
type StyleSubject struct {
	Key, Type, ID string
	Classes       []string
	States        StyleState
	Parts         []string
}

// StyleState combines CSS pseudo-classes for a custom subject.
type StyleState uint8

const (
	StyleHover    StyleState = StyleState(presentation.Hovered)
	StyleFocus    StyleState = StyleState(presentation.Focused)
	StyleActive   StyleState = StyleState(presentation.Pressed)
	StyleChecked  StyleState = StyleState(presentation.Checked)
	StyleDisabled StyleState = StyleState(presentation.Disabled)
	StyleSelected StyleState = StyleState(presentation.Selected)
	styleFlags               = StyleHover | StyleFocus | StyleActive | StyleChecked | StyleDisabled | StyleSelected
)

func (s StyleSubject) spec() (presentation.SubjectSpec, error) {
	// Bound the scan before checking names for whitespace and NUL.
	const maxNameBytes = 4096
	if max(len(s.Key), len(s.Type), len(s.ID)) > maxNameBytes {
		return presentation.SubjectSpec{}, errors.New("key or selector name exceeds 4096 bytes")
	}
	if strings.TrimSpace(s.Key) == "" || strings.TrimSpace(s.Type) == "" || strings.ContainsRune(s.Key, 0) || strings.ContainsRune(s.Type, 0) || strings.ContainsRune(s.ID, 0) {
		return presentation.SubjectSpec{}, errors.New("expected a key and selector type without blank names or NUL")
	}
	if s.States&^styleFlags != 0 {
		return presentation.SubjectSpec{}, errors.New("unsupported state flags")
	}
	spec := presentation.SubjectSpec{Key: s.Key, Type: s.Type, ID: s.ID, Classes: s.Classes, OptionalParts: s.Parts, OmitDecorations: true}
	// The sparse compiler takes an explicit list of nonzero combinations.
	for state := s.States; state != 0; state = (state - 1) & s.States {
		spec.States = append(spec.States, presentation.State(state))
	}
	return spec, nil
}

// StyleFrame holds one immutable palette. Take a new frame after a theme change.
type StyleFrame struct {
	frame     presentation.Frame
	resources *themeResources
}

// Styles returns the current palette for custom drawing. It does not read files.
func (t *FileTheme) Styles() StyleFrame {
	if t == nil || t.bindings == nil {
		return StyleFrame{}
	}
	frame, _ := t.bindings.Snapshot()
	return StyleFrame{frame, t.resources}
}

func (f StyleFrame) admits(key string) bool {
	// Widget bindings use private keys that start with NUL.
	return key != "" && key[0] != 0 && f.frame != (presentation.Frame{})
}

// Lookup returns false for an unknown key or an undeclared state.
func (f StyleFrame) Lookup(key string, state StyleState) (ResolvedStyle, bool) {
	if !f.admits(key) {
		return ResolvedStyle{}, false
	}
	b, ok := f.frame.Lookup(key, presentation.State(state))
	if !ok {
		return ResolvedStyle{}, false
	}
	return ResolvedStyle{b.Slots(presentation.Host), f.resources}, true
}

// Part resolves only the named part. A declared part without matching
// rules returns an empty style and true. An unknown part returns false.
func (f StyleFrame) Part(key, name string, state StyleState) (ResolvedStyle, bool) {
	if !f.admits(key) {
		return ResolvedStyle{}, false
	}
	slots, ok := f.frame.LookupPart(key, name, presentation.State(state))
	return ResolvedStyle{slots, f.resources}, ok
}

// ResolvedStyle exposes compiled CSS declarations without widget defaults.
// Each getter reports presence separately from zero and transparent values.
type ResolvedStyle struct {
	slots     presentation.Slots
	resources *themeResources
}

// FontFamily returns the face name selected by font-family.
func (s ResolvedStyle) FontFamily() (string, bool) { return s.slots.FontFamily() }

// Skin returns the registered background-image. Explicit none returns a zero skin and true.
func (s ResolvedStyle) Skin() (ui.NineSlice, bool) {
	name, ok := s.slots.SkinName()
	if !ok || name == "" {
		return ui.NineSlice{}, ok
	}
	return s.resources.skins[name], true
}

// StyleLength distinguishes automatic sizing from an explicit pixel length.
type StyleLength struct {
	PX   float32
	Auto bool
}

// Gradient returns an independent copy. Explicit none returns nil, true.
func (s ResolvedStyle) Gradient() (*ui.Gradient, bool) { return s.slots.Gradient() }

// Shadow returns an independent copy of the shadow geometry. Use ShadowColor
// for the ink and Radius for the host corners. Explicit none returns nil, true.
func (s ResolvedStyle) Shadow() (*ui.Shadow, bool) { return s.slots.Shadow() }

// Foreground returns the color declaration.
func (s ResolvedStyle) Foreground() (ui.Color, bool) { return s.slots.Color("color") }

// Fill returns the background-color declaration.
func (s ResolvedStyle) Fill() (ui.Color, bool) { return s.slots.Color("background-color") }

// BorderColor returns the border-color declaration.
func (s ResolvedStyle) BorderColor() (ui.Color, bool) { return s.slots.Color("border-color") }

// ShadowColor returns the shadow-color declaration.
func (s ResolvedStyle) ShadowColor() (ui.Color, bool) { return s.slots.Color("shadow-color") }

// Radius returns the border-radius declaration.
func (s ResolvedStyle) Radius() (float32, bool) {
	v, ok := s.slots.Length("border-radius")
	return v.PX, ok
}

// BorderWidth returns the border-width declaration.
func (s ResolvedStyle) BorderWidth() (float32, bool) {
	v, ok := s.slots.Length("border-width")
	return v.PX, ok
}

// FontSize returns the font-size declaration.
func (s ResolvedStyle) FontSize() (float32, bool) {
	v, ok := s.slots.Length("font-size")
	return v.PX, ok
}

// PaddingTop returns the padding-top declaration.
func (s ResolvedStyle) PaddingTop() (float32, bool) {
	v, ok := s.slots.Length("padding-top")
	return v.PX, ok
}

// PaddingBottom returns the padding-bottom declaration.
func (s ResolvedStyle) PaddingBottom() (float32, bool) {
	v, ok := s.slots.Length("padding-bottom")
	return v.PX, ok
}

// PaddingLeft returns the padding-left declaration.
func (s ResolvedStyle) PaddingLeft() (float32, bool) {
	v, ok := s.slots.Length("padding-left")
	return v.PX, ok
}

// PaddingRight returns the padding-right declaration.
func (s ResolvedStyle) PaddingRight() (float32, bool) {
	v, ok := s.slots.Length("padding-right")
	return v.PX, ok
}

// Width returns the width declaration.
func (s ResolvedStyle) Width() (StyleLength, bool) {
	v, ok := s.slots.Length("width")
	return StyleLength(v), ok
}

// Height returns the height declaration.
func (s ResolvedStyle) Height() (StyleLength, bool) {
	v, ok := s.slots.Length("height")
	return StyleLength(v), ok
}

// MinWidth returns the min-width declaration.
func (s ResolvedStyle) MinWidth() (StyleLength, bool) {
	v, ok := s.slots.Length("min-width")
	return StyleLength(v), ok
}

// MinHeight returns the min-height declaration.
func (s ResolvedStyle) MinHeight() (StyleLength, bool) {
	v, ok := s.slots.Length("min-height")
	return StyleLength(v), ok
}

// MaxWidth returns the max-width declaration.
func (s ResolvedStyle) MaxWidth() (StyleLength, bool) {
	v, ok := s.slots.Length("max-width")
	return StyleLength(v), ok
}

// MaxHeight returns the max-height declaration.
func (s ResolvedStyle) MaxHeight() (StyleLength, bool) {
	v, ok := s.slots.Length("max-height")
	return StyleLength(v), ok
}
