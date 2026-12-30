package sdl3

import (
	"image"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/imageasset"
	"github.com/metalgrid/weld/ui"
)

func windowIcon(w *sdl.Window, icon ui.Image) bool {
	// Bound the temporary native copy and the X11 icon property. A trusted
	// application can increase its image decoding budget independently.
	const maxIconDimension = 1024
	size := icon.Size()
	if w == nil || size.X > maxIconDimension || size.Y > maxIconDimension {
		return false
	}
	surface := newBrandingSurface(icon)
	if surface == nil {
		return false
	}
	defer sdl.DestroySurface(surface)
	return sdl.SetWindowIcon(w, surface)
}

// colorCursor returns a caller-owned cursor, or nil to use a system cursor.
func colorCursor(base, double ui.Image, hotspot image.Point) *sdl.Cursor {
	if !hotspot.In(image.Rectangle{Max: base.Size()}) {
		return nil
	}
	surface := newCursorSurface(base, double)
	if surface == nil {
		return nil
	}
	defer sdl.DestroySurface(surface)
	return sdl.CreateColorCursor(surface, int32(hotspot.X), int32(hotspot.Y))
}

func newCursorSurface(base, double ui.Image) *sdl.Surface {
	surface := newBrandingSurface(base)
	if surface == nil {
		return nil
	}
	var alternate *sdl.Surface
	if double == (ui.Image{}) {
		// Nearest-neighbor scaling preserves the cursor's colors and hard edges.
		alternate = sdl.ScaleSurface(surface, 2*surface.W, 2*surface.H, sdl.ScaleModeNearest)
	} else {
		alternate = newBrandingSurface(double)
	}
	if alternate == nil {
		sdl.DestroySurface(surface)
		return nil
	}
	// SDL holds its own reference after the alternate is attached.
	defer sdl.DestroySurface(alternate)
	if !sdl.AddSurfaceAlternateImage(surface, alternate) {
		sdl.DestroySurface(surface)
		return nil
	}
	return surface
}

func newBrandingSurface(img ui.Image) *sdl.Surface {
	root, region := imageasset.Resolve(img)
	if root == nil {
		return nil
	}
	width, height := region.Dx(), region.Dy()
	surface := sdl.CreateSurface(int32(width), int32(height), sdl.PixelFormatRGBA32)
	if surface == nil {
		return nil
	}
	if !sdl.LockSurface(surface) {
		sdl.DestroySurface(surface)
		return nil
	}
	defer sdl.UnlockSurface(surface)

	// Copy only the crop into SDL's own pixels, converting from Weld's
	// premultiplied RGBA to the straight alpha used by native icons and cursors.
	for y := range height {
		start := ((region.Min.Y+y)*root.Width + region.Min.X) * 4
		src := root.RGBA[start : start+4*width]
		dst := unsafe.Slice((*byte)(unsafe.Add(surface.Pixels, y*int(surface.Pitch))), 4*width)
		for x := range width {
			i := 4 * x
			a := int(src[i+3])
			if a == 0 {
				clear(dst[i : i+4])
				continue
			}
			for channel := range 3 {
				dst[i+channel] = byte((255*int(src[i+channel]) + a/2) / a)
			}
			dst[i+3] = byte(a)
		}
	}
	return surface
}
