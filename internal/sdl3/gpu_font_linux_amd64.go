package sdl3

import (
	"fmt"
	"math"
	"runtime"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
)

const (
	gpuFontMinPixels = 6
	gpuFontMaxPixels = 128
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
