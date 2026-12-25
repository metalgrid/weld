package sdl3

import (
	"fmt"
	"math"
	"runtime"
	"slices"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
	"golang.org/x/image/font/gofont/goregular"
)

const (
	gpuFontMinPixels = 6
	gpuFontMaxPixels = 128
	gpuFontCapacity  = gpuAtlasMaxRuns // Every distinct font in one paint list must fit.
)

// SDL_ttf uses 72 DPI by default and rounds these scalable faces to 1/64 px
// before passing the size to FreeType. Use that same effective size as the key.
type gpuFontKey struct {
	face   gpuAtlasFontID
	size64 uint16
}

func newGPUFontKey(path string, pixels float32) (gpuFontKey, error) {
	var face gpuAtlasFontID
	switch path {
	case "":
		face = gpuAtlasRegular
	case icons.FontIdentifier:
		face = gpuAtlasIcons
	default:
		return gpuFontKey{}, fmt.Errorf("sdl3 gpu: unsupported font %q", path)
	}
	if !(pixels >= gpuFontMinPixels && pixels <= gpuFontMaxPixels) {
		return gpuFontKey{}, fmt.Errorf("sdl3 gpu: unsupported font size %g px (want %d–%d px)", pixels, gpuFontMinPixels, gpuFontMaxPixels)
	}
	return gpuFontKey{face: face, size64: uint16(math.Round(float64(pixels) * 64))}, nil
}

type gpuAtlasFont struct {
	font   *ttf.Font
	stream *sdl.IOStream
	pin    runtime.Pinner
}

func (f *gpuAtlasFont) open(data []byte, size float32) (err error) {
	defer func() {
		if err != nil {
			f.close()
		}
	}()
	// SDL may access these bytes until the stream closes, not just during OpenFontIO.
	f.pin.Pin(&data[0])
	f.stream = sdl.IOFromConstMem(data)
	if f.stream == nil {
		return gpuFailure("open embedded atlas font stream", sdl.GetError())
	}
	f.font = ttf.OpenFontIO(f.stream, false, size)
	if f.font == nil {
		return gpuFailure("open embedded atlas font", sdl.GetError())
	}
	return nil
}

func (f *gpuAtlasFont) close() {
	if f.font != nil {
		ttf.CloseFont(f.font)
		f.font = nil
	}
	if f.stream != nil {
		sdl.CloseIO(f.stream) // A read-only memory stream has no writeback.
		f.stream = nil
	}
	f.pin.Unpin()
}

type gpuFontEntry struct {
	key  gpuFontKey
	font *gpuAtlasFont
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
// between submissions, after destroying the previous batch's texts.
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
		data := goregular.TTF
		if key.face == gpuAtlasIcons {
			data = icons.FontTTF
		}
		font := new(gpuAtlasFont)
		if err := font.open(data, float32(key.size64)/64); err != nil {
			return fmt.Errorf("sdl3 gpu: face %d at %g px: %w", key.face, float32(key.size64)/64, err)
		}
		r.fonts = append(r.fonts, gpuFontEntry{key: key, font: font})
	}
	return nil
}
