package sdl3

import (
	"fmt"
	"math"
	"slices"

	"github.com/jupiterrider/purego-sdl3/ttf"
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
	size64 uint16
}

func newGPUFontKey(path string, pixels float32) (gpuFontKey, error) {
	face := newFontSource(path)
	if face.embeddedData() == nil {
		return gpuFontKey{}, fmt.Errorf("sdl3 gpu: unsupported font %q", path)
	}
	if !(pixels >= gpuFontMinPixels && pixels <= gpuFontMaxPixels) {
		return gpuFontKey{}, fmt.Errorf("sdl3 gpu: unsupported font size %g px (want %d–%d px)", pixels, gpuFontMinPixels, gpuFontMaxPixels)
	}
	return gpuFontKey{face: face, size64: uint16(math.Round(float64(pixels) * 64))}, nil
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
		if err := font.open(key.face.embeddedData(), size); err != nil {
			return fmt.Errorf("sdl3 gpu: face %q at %g px: %w", key.face, size, err)
		}
		r.fonts = append(r.fonts, gpuFontEntry{key: key, font: font})
	}
	return nil
}
