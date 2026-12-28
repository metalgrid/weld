package sdl3

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/ui"
)

const (
	gpuFontMinPixels = 6
	gpuFontMaxPixels = 128
	gpuFontCapacity  = 16 // Maximum resident face/size pairs.
)

// SDL_ttf uses 72 DPI by default and rounds these scalable faces to 1/64 px
// before passing the size to FreeType. Use that same effective size as the key.
type gpuFontKey struct {
	face   fontSource
	custom ui.Font
	size64 uint16
}

func (fonts fontRegistry) gpuKey(path string, pixels float32) (gpuFontKey, error) {
	face, custom, ok := fonts.resolve(path)
	if !ok {
		return gpuFontKey{}, fmt.Errorf("sdl3 gpu: unsupported font %q", path)
	}
	if !(pixels >= gpuFontMinPixels && pixels <= gpuFontMaxPixels) {
		return gpuFontKey{}, fmt.Errorf("sdl3 gpu: unsupported font size %g px (want %d–%d px)", pixels, gpuFontMinPixels, gpuFontMaxPixels)
	}
	return gpuFontKey{face: face, custom: custom, size64: uint16(math.Round(float64(pixels) * 64))}, nil
}

type gpuFontEntry struct {
	key  gpuFontKey
	font *nativeFont
}

func (r *gpuAtlasResources) fontFor(key gpuFontKey) *ttf.Font {
	for _, entry := range r.fonts {
		if entry.key == key {
			return entry.font.font
		}
	}
	return nil
}

var errApplicationFont = errors.New("sdl3 gpu: unsupported font or glyph")

// loadFonts reserves the whole batch before creating any text. Call it only
// between submissions, after releasing the previous batch's frame references.
func (r *gpuAtlasResources) loadFonts(keys []gpuFontKey) error {
	for _, key := range keys {
		i := slices.IndexFunc(r.fonts, func(e gpuFontEntry) bool { return e.key == key })
		if i >= 0 {
			entry := r.fonts[i]
			copy(r.fonts[i:], r.fonts[i+1:])
			r.fonts[len(r.fonts)-1] = entry
			continue
		}
		if len(r.fonts) == gpuFontCapacity {
			i := slices.IndexFunc(r.fonts, func(e gpuFontEntry) bool { return !slices.Contains(keys, e.key) })
			if i < 0 {
				return fmt.Errorf("sdl3 gpu: font cache cannot fit the requested batch of sizes")
			}
			// SDL_ttf's GPU engine retains glyph entries keyed by font pointer
			// even after the font closes. Drop the engine before any pointer
			// can be reused by an open. Other cached fonts stay open and pinned.
			r.destroyEngine()
			r.fonts[i].font.close()
			r.fonts = slices.Delete(r.fonts, i, i+1)
		}
		font := new(nativeFont)
		size := float32(key.size64) / 64
		if err := font.open(key.face.bytes(key.custom), size); err != nil {
			if key.custom != (ui.Font{}) {
				return fmt.Errorf("%w at %g px: %w", errApplicationFont, size, err)
			}
			return fmt.Errorf("sdl3 gpu: face %q at %g px: %w", key.face, size, err)
		}
		r.fonts = append(r.fonts, gpuFontEntry{key: key, font: font})
	}
	return nil
}
