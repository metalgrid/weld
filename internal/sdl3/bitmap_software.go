package sdl3

import (
	"fmt"
	"image"
	"math"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/imageasset"
	"github.com/metalgrid/weld/ui"
)

// SDL's software scaler truncates fractional rectangles. It can also allocate
// the whole scaled destination before clipping it to the target.
func needsSoftwareSampling(dst, src sdl.FRect) bool {
	// Only use a native copy for an integer translation without scaling.
	// Changing the clip must not change nearest-neighbor tie breaking.
	return dst.W != src.W || dst.H != src.H ||
		dst.X != float32(math.Trunc(float64(dst.X))) || dst.Y != float32(math.Trunc(float64(dst.Y)))
}

// sampleBitmap limits temporary storage to a single 256 KiB tile. Only the
// visible pixels need sampling, even when the image covers a much larger box.
func (p *Platform) sampleBitmap(c ui.PaintCommand, pixels *imageasset.Pixels, src image.Rectangle, clip sdl.Rect, mask *bitmapCorners) error {
	w, h := min(256, clip.W), min(256, clip.H)
	tile := sdl.CreateTexture(p.renderer, sdl.PixelFormatRGBA32, sdl.TextureAccessStreaming, w, h)
	if tile == nil {
		return fmt.Errorf("sdl3: create software image tile: %s", sdl.GetError())
	}
	defer sdl.DestroyTexture(tile)
	if !sdl.SetTextureBlendMode(tile, sdl.BlendModeBlendPremultiplied) {
		return fmt.Errorf("sdl3: set image tile blend: %s", sdl.GetError())
	}
	linear := c.Image.Filter == ui.FilterLinear
	for y := clip.Y; y < clip.Y+clip.H; {
		rows := min(h, clip.Y+clip.H-y)
		for x := clip.X; x < clip.X+clip.W; {
			cols := min(w, clip.X+clip.W-x)
			var data unsafe.Pointer
			var pitch int32
			rect := sdl.Rect{W: cols, H: rows}
			if !sdl.LockTexture(tile, &rect, &data, &pitch) {
				return fmt.Errorf("sdl3: lock image tile: %s", sdl.GetError())
			}
			for j := range rows {
				row := unsafe.Slice((*byte)(unsafe.Add(data, int(j)*int(pitch))), int(cols)*4)
				y0, y1, fy := bitmapSampleAxis(y+j, c.Rect.Y, c.Rect.Height, src.Min.Y, src.Max.Y, linear)
				for i := range cols {
					x0, x1, fx := bitmapSampleAxis(x+i, c.Rect.X, c.Rect.Width, src.Min.X, src.Max.X, linear)
					a, b := (y0*pixels.Width+x0)*4, (y0*pixels.Width+x1)*4
					offset := (y1 - y0) * pixels.Width * 4
					coverage := 1.0
					if mask != nil {
						coverage = mask.coverage(x+i, y+j)
					}
					for k := range 4 {
						top := float64(pixels.RGBA[a+k])*(1-fx) + float64(pixels.RGBA[b+k])*fx
						bottom := float64(pixels.RGBA[a+offset+k])*(1-fx) + float64(pixels.RGBA[b+offset+k])*fx
						row[int(i)*4+k] = byte((top*(1-fy)+bottom*fy)*coverage + 0.5)
					}
				}
			}
			sdl.UnlockTexture(tile)
			from := sdl.FRect{W: float32(cols), H: float32(rows)}
			to := sdl.FRect{X: float32(x), Y: float32(y), W: from.W, H: from.H}
			if !sdl.RenderTexture(p.renderer, tile, &from, &to) {
				return fmt.Errorf("sdl3: draw image tile: %s", sdl.GetError())
			}
			x += cols
		}
		y += rows
	}
	return nil
}

func bitmapSampleAxis(pixel int32, origin, span float32, start, end int, linear bool) (int, int, float64) {
	coord := (float64(pixel) + 0.5 - float64(origin)) / float64(span) * float64(end-start)
	if !linear {
		i := start + min(end-start-1, max(0, int(coord)))
		return i, i, 0
	}
	coord = min(float64(end-start-1), max(0, coord-0.5))
	i := start + int(coord)
	return i, min(end-1, i+1), coord - float64(int(coord))
}
