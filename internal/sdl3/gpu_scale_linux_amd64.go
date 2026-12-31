package sdl3

import (
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/metalgrid/weld/internal/imageasset"
	"github.com/metalgrid/weld/ui"
)

// gpuPaintScale converts logical paint to the mixed renderer's pixel inputs.
// A single circular corner radius uses the smaller axis scale; glyph sizes
// use the vertical scale. Neither primitive stretches to an ellipse.
type gpuPaintScale struct {
	coordinates ui.Coordinates
	logical     ui.Size
	physical    image.Point
}

func newGPUPaintScale(logical ui.Size, physical image.Point) (gpuPaintScale, error) {
	coordinates, err := ui.NewCoordinates(logical, physical)
	if err != nil {
		return gpuPaintScale{}, fmt.Errorf("sdl3 gpu: paint scale: %w", err)
	}
	return gpuPaintScale{coordinates: coordinates, logical: logical, physical: physical}, nil
}

func (s gpuPaintScale) command(c *ui.PaintCommand) error {
	switch c.Type {
	case ui.PaintRect, ui.PaintRoundedRect, ui.PaintGradient, ui.PaintImage:
		if c.Type != ui.PaintImage {
			if err := validateGPURectPayload(*c); err != nil {
				return err
			}
		}
		origin, originOK := s.coordinates.ToPhysical(ui.Point{X: c.Rect.X, Y: c.Rect.Y})
		size, sizeOK := s.coordinates.ToPhysical(ui.Point{X: c.Rect.Width, Y: c.Rect.Height})
		pixel := ui.Rect{X: origin.X, Y: origin.Y, Width: size.X, Height: size.Y}
		if !originOK || !sizeOK || !newGPURectBounds(c.Rect).finite() || !newGPURectBounds(pixel).finite() ||
			(c.Rect.X != 0 && pixel.X == 0) || (c.Rect.Y != 0 && pixel.Y == 0) ||
			(c.Rect.Width != 0 && pixel.Width == 0) || (c.Rect.Height != 0 && pixel.Height == 0) {
			return errors.New("rectangle bounds cannot be scaled to finite pixel geometry")
		}
		c.Rect = pixel
		if c.Type == ui.PaintImage {
			if cell := imageasset.TileOf(c); cell != nil {
				// Scale shared edges directly. Outward rounding of adjacent clips
				// would blend the same translucent pixel twice.
				lo, okLo := s.coordinates.ToPhysical(ui.Point{X: cell.Left, Y: cell.Top})
				hi, okHi := s.coordinates.ToPhysical(ui.Point{X: cell.Right, Y: cell.Bottom})
				if !okLo || !okHi {
					return errors.New("image cell cannot be scaled to finite pixel geometry")
				}
				scaled := imageasset.Tile{Left: lo.X, Top: lo.Y, Right: hi.X, Bottom: hi.Y}
				if mask := cell.Mask; mask != nil {
					start, okStart := s.coordinates.ToPhysical(ui.Point{X: mask.Left, Y: mask.Top})
					end, okEnd := s.coordinates.ToPhysical(ui.Point{X: mask.Right, Y: mask.Bottom})
					radius, okRadius := s.coordinates.ToPhysical(ui.Point{X: mask.Radius, Y: mask.Radius})
					if !okStart || !okEnd || !okRadius {
						return errors.New("image mask cannot be scaled to finite pixel geometry")
					}
					scaled.Mask = &imageasset.RoundedMask{Left: start.X, Top: start.Y, Right: end.X, Bottom: end.Y, Radius: min(radius.X, radius.Y)}
				}
				imageasset.SetTile(c, &scaled)
			}
		}
		if c.Type == ui.PaintRoundedRect || c.Type == ui.PaintGradient {
			x := float64(c.RoundedRect.Radius) * float64(s.physical.X) / float64(s.logical.Width)
			y := float64(c.RoundedRect.Radius) * float64(s.physical.Y) / float64(s.logical.Height)
			radius := min(x, y)
			c.RoundedRect.Radius = float32(radius)
			if radius > math.MaxFloat32 || (radius > 0 && c.RoundedRect.Radius == 0) {
				return errors.New("corner radius cannot be scaled to finite pixels")
			}
		}
	case ui.PaintText:
		// Round before narrowing to float32 so a value just below a half
		// pixel cannot round up twice. The paint input must carry the integer
		// exactly and the atlas ABI uses an int32 origin.
		x := math.Round(float64(c.Rect.X) * float64(s.physical.X) / float64(s.logical.Width))
		y := math.Round(float64(c.Rect.Y) * float64(s.physical.Y) / float64(s.logical.Height))
		if !(x >= math.MinInt32 && x <= math.MaxInt32 && y >= math.MinInt32 && y <= math.MaxInt32 &&
			float64(float32(x)) == x && float64(float32(y)) == y) {
			return errors.New("scaled text origin cannot be represented as an int32 pixel origin")
		}
		c.Rect.X, c.Rect.Y = float32(x), float32(y)
		size, err := s.fontPixels(c.FontSize)
		if err != nil {
			return err
		}
		c.FontSize = size
	default:
		return fmt.Errorf("unsupported paint type %d", c.Type)
	}

	clip, err := s.clipPixels(c.Clip)
	c.Clip = clip
	return err
}

func (s gpuPaintScale) clipPixels(logical *ui.Rect) (*ui.Rect, error) {
	if logical == nil {
		return nil, nil
	}
	if !newGPURectBounds(*logical).finite() {
		return nil, errors.New("non-finite clip bounds")
	}
	clip := s.coordinates.PixelClip(*logical)
	pixel := ui.Rect{X: float32(clip.Min.X), Y: float32(clip.Min.Y), Width: float32(clip.Dx()), Height: float32(clip.Dy())}
	if int(pixel.X) != clip.Min.X || int(pixel.Y) != clip.Min.Y ||
		int(pixel.X+pixel.Width) != clip.Max.X || int(pixel.Y+pixel.Height) != clip.Max.Y {
		return nil, errors.New("pixel clip cannot be represented exactly")
	}
	// An empty clip must remain nonnil so the renderer hides the draw.
	return &pixel, nil
}

func (s gpuPaintScale) fontPixels(logicalSize float32) (float32, error) {
	size := float64(logicalSize) * float64(s.physical.Y) / float64(s.logical.Height)
	if !(size > 0 && size <= math.MaxFloat32 && float32(size) > 0) {
		return 0, errors.New("font size cannot be scaled to a positive finite pixel size")
	}
	// A value just above the ceiling can round down to it in float32.
	if size > gpuFontMaxPixels {
		return 0, fmt.Errorf("unsupported font size %g px (want %d–%d px)", size, gpuFontMinPixels, gpuFontMaxPixels)
	}
	return float32(size), nil
}

func (s gpuPaintScale) toLogicalSize(pixels ui.Size) ui.Size {
	return ui.Size{
		Width:  float32(float64(pixels.Width) * float64(s.logical.Width) / float64(s.physical.X)),
		Height: float32(float64(pixels.Height) * float64(s.logical.Height) / float64(s.physical.Y)),
	}
}
