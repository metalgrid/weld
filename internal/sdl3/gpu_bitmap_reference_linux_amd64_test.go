package sdl3

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/metalgrid/weld/ui"
)

func checkBitmapPixels(renderer *gpuPaintRenderer) error {
	// Use a nonzero origin and a wider backing stride. The 3×2 crop is
	// surrounded on every side by opaque, contrasting texels.
	backing := image.NewRGBA(image.Rect(-5, 5, 7, 13))
	source := backing.SubImage(image.Rect(-3, 7, 2, 11)).(*image.RGBA)
	for y, row := range [4][5]color.RGBA{
		{{255, 0, 211, 255}, {240, 200, 0, 255}, {0, 255, 111, 255}, {90, 0, 255, 255}, {190, 255, 0, 255}},
		{{255, 199, 0, 255}, {238, 34, 12, 255}, {4, 119, 43, 128}, {}, {0, 255, 187, 255}},
		{{4, 24, 255, 255}, {19, 3, 59, 64}, {15, 47, 237, 255}, {145, 110, 30, 176}, {255, 52, 200, 255}},
		{{0, 255, 237, 255}, {250, 12, 214, 255}, {190, 255, 0, 255}, {255, 204, 3, 255}, {52, 3, 255, 255}},
	} {
		for x, pixel := range row {
			source.SetRGBA(source.Rect.Min.X+x, source.Rect.Min.Y+y, pixel)
		}
	}
	whole, err := ui.NewImage(source)
	if err != nil {
		return fmt.Errorf("bitmap pixel proof: create image: %w", err)
	}
	relative := image.Rect(1, 1, 4, 3)
	cropped, err := whole.Region(relative)
	if err != nil {
		return fmt.Errorf("bitmap pixel proof: create crop: %w", err)
	}
	inner := relative.Add(source.Rect.Min)
	nearest := &ui.ImageDraw{Image: cropped, Filter: ui.FilterNearest}
	linear := &ui.ImageDraw{Image: cropped, Filter: ui.FilterLinear}

	// None of the destination edges hit pixel centers, and neither nearest
	// destination puts a pixel center on a texel boundary at either scale.
	layers := []bitmapReferenceLayer{
		{command: ui.PaintCommand{
			Type: ui.PaintRect, Rect: ui.Rect{X: 2.125, Y: 2.125, Width: 47.875, Height: 25.25},
			Color: ui.Color{R: 36, G: 67, B: 204, A: 143},
		}},
		{source: inner, command: ui.PaintCommand{
			Type: ui.PaintImage, Rect: ui.Rect{X: 5, Y: 3.875, Width: 21, Height: 16.125}, Image: nearest,
		}},
		{source: inner, command: ui.PaintCommand{
			Type: ui.PaintImage, Rect: ui.Rect{X: 21.125, Y: 7.125, Width: 35.3125, Height: 18.75}, Image: linear,
			Clip: new(ui.Rect{X: 22.1875, Y: 7.4375, Width: 32.5, Height: 17.125}),
		}},
		{command: ui.PaintCommand{
			Type: ui.PaintRect, Rect: ui.Rect{X: 11.125, Y: 12.125, Width: 28.1875, Height: 9.25},
			Color: ui.Color{R: 227, G: 79, B: 31, A: 181},
		}},
		{source: inner, command: ui.PaintCommand{
			Type: ui.PaintImage, Rect: ui.Rect{X: 0.9375, Y: 18, Width: 18, Height: 11.875}, Image: nearest,
		}},
		{source: source.Rect, command: ui.PaintCommand{
			Type: ui.PaintImage, Rect: ui.Rect{X: 47.125, Y: 17.125, Width: 18.3125, Height: 13.0625},
			Image: &ui.ImageDraw{Image: whole, Filter: ui.FilterLinear},
			Clip:  new(ui.Rect{X: 45.1875, Y: 17.1875, Width: 22.25, Height: 16.25}),
		}},
	}
	commands := make([]ui.PaintCommand, len(layers))
	for i, layer := range layers {
		commands[i] = layer.command
	}

	width, height := renderer.frame.width, renderer.frame.height
	physical := image.Pt(int(width), int(height))
	for _, frame := range []struct {
		name    string
		logical ui.Size
	}{
		{"2x", ui.Size{Width: 64, Height: 32}},
		{"4/3x by 8/5x", ui.Size{Width: 96, Height: 40}},
		{"2x replay", ui.Size{Width: 64, Height: 32}},
	} {
		scale, err := newGPUPaintScale(frame.logical, physical)
		if err != nil {
			return fmt.Errorf("bitmap pixel proof %s: %w", frame.name, err)
		}
		draws, err := prepareGPUPaint(commands, width, height, &scale)
		if err != nil {
			return fmt.Errorf("bitmap pixel proof %s: preflight: %w", frame.name, err)
		}
		got, err := renderer.renderDraws(draws)
		if err != nil {
			return fmt.Errorf("bitmap pixel proof %s: render: %w", frame.name, err)
		}
		if renderer.bitmaps.uploads != 1 || renderer.bitmaps.bytes != 80 {
			return fmt.Errorf("bitmap pixel proof %s: %d uploads, %d resident bytes; want one 80-byte upload", frame.name, renderer.bitmaps.uploads, renderer.bitmaps.bytes)
		}
		bounds := image.Rectangle{Max: physical}
		if got == nil || got.Bounds() != bounds {
			return fmt.Errorf("bitmap pixel proof %s: expected readback bounds %v", frame.name, bounds)
		}
		sx := float64(width) / float64(frame.logical.Width)
		sy := float64(height) / float64(frame.logical.Height)
		for y := range physical.Y {
			for x := range physical.X {
				var composite [4]float64
				tolerance := 0
				for _, layer := range layers {
					src, linear := layer.sample(source, float64(x)+0.5, float64(y)+0.5, sx, sy)
					if src[3] == 0 {
						continue
					}
					for i := range composite {
						composite[i] = src[i] + composite[i]*(1-src[3]/255)
					}
					// The oracle keeps full precision until final readback. Allow
					// one byte level per RGBA8 blend, plus one for linear sample
					// interpolation. Clear pixels must match exactly.
					tolerance++
					if linear {
						tolerance++
					}
				}
				want := color.RGBA{
					R: uint8(math.Round(composite[0])), G: uint8(math.Round(composite[1])),
					B: uint8(math.Round(composite[2])), A: uint8(math.Round(composite[3])),
				}
				if pixel := got.RGBAAt(x, y); gpuPaintPixelDelta(pixel, want) > tolerance {
					return fmt.Errorf("bitmap pixel proof %s at (%d,%d): got %v, want %v (channel tolerance %d)", frame.name, x, y, pixel, want, tolerance)
				}
			}
		}
	}
	// Query only after the small-image frames. A rejected size must leave
	// the original texture and renderer available for another draw.
	if renderer.abi.bitmapLimits.width != 0 {
		return fmt.Errorf("small image unexpectedly queried Vulkan limits")
	}
	if err := renderer.abi.checkBitmapSize(renderer.frame.device, bitmapSource{width: 65536, height: 1}); err != nil && renderer.abi.bitmapLimits.width == 0 {
		return err
	}
	limits := renderer.abi.bitmapLimits
	if limits.width < 4096 || limits.height < 4096 {
		return fmt.Errorf("invalid Vulkan image limits %+v", limits)
	}
	if limits.width < 65536 {
		oversized, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, int(limits.width)+1, 1)))
		if err != nil {
			return err
		}
		_, err = renderer.render([]ui.PaintCommand{{Type: ui.PaintImage, Image: &ui.ImageDraw{Image: oversized}, Rect: ui.Rect{Width: 10, Height: 10}}})
		if err == nil || renderer.frame == nil || renderer.bitmaps.uploads != 1 {
			return fmt.Errorf("oversized image did not fail before native work: %v", err)
		}
	}
	return nil
}

// The oracle uses the original Go pixels and manually specified source
// rectangles, never the prepared draw, uploaded pixels or sampling uniforms.
type bitmapReferenceLayer struct {
	command ui.PaintCommand
	source  image.Rectangle
}

// sample returns premultiplied RGBA in byte units without rounding, and reports
// whether linear filtering was used.
func (l bitmapReferenceLayer) sample(pixels *image.RGBA, x, y, sx, sy float64) ([4]float64, bool) {
	r := l.command.Rect
	u := (x - float64(r.X)*sx) / (float64(r.Width) * sx)
	v := (y - float64(r.Y)*sy) / (float64(r.Height) * sy)
	if u < 0 || u >= 1 || v < 0 || v >= 1 {
		return [4]float64{}, false
	}
	// Scale clips outward independently of destination coverage. The loop
	// visits only the framebuffer, so clipping to its extent is implicit.
	if c := l.command.Clip; c != nil &&
		(x < math.Floor(float64(c.X)*sx) || x >= math.Ceil(float64(c.X+c.Width)*sx) ||
			y < math.Floor(float64(c.Y)*sy) || y >= math.Ceil(float64(c.Y+c.Height)*sy)) {
		return [4]float64{}, false
	}
	if l.command.Image == nil {
		c := l.command.Color
		a := float64(c.A) / 255
		return [4]float64{float64(c.R) * a, float64(c.G) * a, float64(c.B) * a, float64(c.A)}, false
	}

	w, h := l.source.Dx(), l.source.Dy()
	u *= float64(w)
	v *= float64(h)
	texel := func(x, y int) [4]float64 {
		c := pixels.RGBAAt(l.source.Min.X+x, l.source.Min.Y+y)
		return [4]float64{float64(c.R), float64(c.G), float64(c.B), float64(c.A)}
	}
	if l.command.Image.Filter == ui.FilterNearest {
		return texel(int(u), int(v)), false
	}
	// Measure from texel centers for bilinear weights and clamp both axes
	// to the selected region, not the underlying texture's extent.
	u = max(0, min(u-0.5, float64(w-1)))
	v = max(0, min(v-0.5, float64(h-1)))
	x0, y0 := int(u), int(v)
	x1, y1 := min(x0+1, w-1), min(y0+1, h-1)
	fx, fy := u-float64(x0), v-float64(y0)
	a, b, c, d := texel(x0, y0), texel(x1, y0), texel(x0, y1), texel(x1, y1)
	var rgba [4]float64
	for i := range rgba {
		rgba[i] = (1-fy)*((1-fx)*a[i]+fx*b[i]) + fy*((1-fx)*c[i]+fx*d[i])
	}
	return rgba, true
}
