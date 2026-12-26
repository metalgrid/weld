package sdl3

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/ui"
)

const (
	maxTextLayoutBytes  = 4096
	maxTextLayoutPixels = 1 << 20
)

// ShapeText returns single-line LTR text geometry in logical window units.
// Like MeasureText, it must be called on the platform's owning OS thread.
// Unsupported input does not affect the ordinary measure and paint paths.
func (p *Platform) ShapeText(text, fontPath string, fontSize float32) (ui.TextGeometry, error) {
	if p.window == nil {
		return ui.TextGeometry{}, errors.New("sdl3: Platform is closed")
	}
	if err := validateShapeText(text); err != nil {
		return ui.TextGeometry{}, err
	}
	if p.gpu != nil {
		return p.gpu.shapeText(text, fontPath, fontSize)
	}
	if err := p.requireRenderer("shape text"); err != nil {
		return ui.TextGeometry{}, err
	}
	if !(fontSize > 0 && fontSize <= math.MaxFloat32) {
		return ui.TextGeometry{}, errors.New("sdl3: text font size must be positive and finite")
	}
	if p.text == nil {
		p.text = &textRenderer{}
	}
	if err := p.text.initialize(p.renderer); err != nil {
		return ui.TextGeometry{}, err
	}
	font, err := p.text.font(fontPath, fontSize)
	if err != nil {
		return ui.TextGeometry{}, err
	}
	return shapeTextPixels(font, text)
}

// The native geometry proof covers only a limited LTR repertoire. In
// particular, SDL_ttf shaping alone does not resolve bidirectional text.
func validateShapeText(value string) error {
	// The binding uses uint64 for SDL_ttf's size_t string length.
	if strconv.IntSize != 64 {
		return fmt.Errorf("sdl3: text layout requires a 64-bit size_t binding: %w", ui.ErrTextShapeUnsupported)
	}
	if len(value) > maxTextLayoutBytes {
		return fmt.Errorf("sdl3: text layout exceeds %d bytes: %w", maxTextLayoutBytes, ui.ErrTextShapeUnsupported)
	}
	if !utf8.ValidString(value) {
		return fmt.Errorf("sdl3: text layout requires valid UTF-8: %w", ui.ErrTextShapeUnsupported)
	}
	for _, r := range value {
		// The password widget renders U+2022 as its mask glyph.
		if !(r >= ' ' && r <= '~' || unicode.IsLetter(r) && unicode.Is(unicode.Latin, r) ||
			r >= '\u0300' && r <= '\u036f' || unicode.Is(unicode.Co, r) || r == '\u2022') {
			return fmt.Errorf("sdl3: text layout does not support %U in its single-line LTR repertoire: %w", r, ui.ErrTextShapeUnsupported)
		}
	}
	return nil
}

// shapeTextPixels borrows a cached font on its owning thread. The engine-less
// text supplies SDL_ttf geometry without allocating renderer or atlas glyphs.
// The caller must validate the string with validateShapeText first.
func shapeTextPixels(font *ttf.Font, value string) (ui.TextGeometry, error) {
	if dir := ttf.GetFontDirection(font); dir != ttf.DirectionInvalid && dir != ttf.DirectionLtr {
		return ui.TextGeometry{}, fmt.Errorf("sdl3: text layout requires a default or LTR font direction: %w", ui.ErrTextShapeUnsupported)
	}
	var w, h int32
	if value == "" {
		// SDL_ttf has no empty substring. Use the same height as MeasureText
		// so a caret can still be placed in the empty line.
		if !ttf.GetStringSize(font, "", 0, &w, &h) {
			return ui.TextGeometry{}, fmt.Errorf("sdl3: measure empty layout text: %s", sdl.GetError())
		}
		if h < 0 || h > maxTextLayoutPixels {
			return ui.TextGeometry{}, fmt.Errorf("sdl3: text layout size is outside the supported pixel range: %w", ui.ErrTextShapeUnsupported)
		}
		return ui.TextGeometry{Size: ui.Size{Height: float32(h)}, EndCaret: ui.Rect{Height: float32(h)}}, nil
	}
	text := ttf.CreateText(nil, font, value, uint64(len(value)))
	if text == nil {
		return ui.TextGeometry{}, fmt.Errorf("sdl3: create layout text: %s", sdl.GetError())
	}
	defer ttf.DestroyText(text)
	if !ttf.GetTextSize(text, &w, &h) {
		return ui.TextGeometry{}, fmt.Errorf("sdl3: measure layout text: %s", sdl.GetError())
	}
	if w < 0 || w > maxTextLayoutPixels || h < 0 || h > maxTextLayoutPixels {
		return ui.TextGeometry{}, fmt.Errorf("sdl3: text layout size is outside the supported pixel range: %w", ui.ErrTextShapeUnsupported)
	}

	var sub ttf.SubString
	if !ttf.GetTextSubString(text, 0, &sub) {
		return ui.TextGeometry{}, fmt.Errorf("sdl3: read first layout cluster: %s", sdl.GetError())
	}
	layout := ui.TextGeometry{Size: ui.Size{Width: float32(w), Height: float32(h)}}
	lastX := int32(-maxTextLayoutPixels)
	// Each cluster must consume at least one byte and cover the input in order.
	for start := 0; start < len(value); {
		length := int(sub.Length)
		if int(sub.Offset) != start || length <= 0 || length > len(value)-start ||
			(start+length < len(value) && !utf8.RuneStart(value[start+length])) ||
			!supportedLayoutSubstring(sub) || sub.Rect.X < lastX {
			return ui.TextGeometry{}, fmt.Errorf("sdl3: unsupported native layout cluster at byte %d: %w", start, ui.ErrTextShapeUnsupported)
		}
		lastX = sub.Rect.X
		end := start + length
		layout.Clusters = append(layout.Clusters, ui.TextCluster{Start: start, End: end, Bounds: layoutRect(sub.Rect)})
		start = end
		if start < len(value) {
			var next ttf.SubString
			if !ttf.GetNextTextSubString(text, &sub, &next) {
				return ui.TextGeometry{}, fmt.Errorf("sdl3: read next layout cluster: %s", sdl.GetError())
			}
			sub = next
		}
	}
	// Iteration may expose a separate line-end record. The text endpoint is
	// not necessarily at the measured width, e.g. after trailing spaces.
	if !ttf.GetTextSubString(text, int32(len(value)), &sub) {
		return ui.TextGeometry{}, fmt.Errorf("sdl3: read layout endpoint: %s", sdl.GetError())
	}
	if int(sub.Offset) != len(value) || sub.Length != 0 || sub.Rect.W != 0 || sub.Rect.X < lastX ||
		sub.Flags&ttf.SubStringTextEnd == 0 || !supportedLayoutSubstring(sub) {
		return ui.TextGeometry{}, fmt.Errorf("sdl3: unsupported native layout endpoint: %w", ui.ErrTextShapeUnsupported)
	}
	layout.EndCaret = layoutRect(sub.Rect)
	return layout, nil
}

func supportedLayoutSubstring(sub ttf.SubString) bool {
	dir := ttf.Direction(sub.Flags & ttf.SubStringDirectionMask)
	r := sub.Rect
	return sub.LineIndex == 0 && (dir == ttf.DirectionInvalid || dir == ttf.DirectionLtr) &&
		r.X >= -maxTextLayoutPixels && r.X <= maxTextLayoutPixels && r.Y >= -maxTextLayoutPixels && r.Y <= maxTextLayoutPixels &&
		r.W >= 0 && r.W <= maxTextLayoutPixels && r.H >= 0 && r.H <= maxTextLayoutPixels
}

func layoutRect(r sdl.Rect) ui.Rect {
	return ui.Rect{X: float32(r.X), Y: float32(r.Y), Width: float32(r.W), Height: float32(r.H)}
}
