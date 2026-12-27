package sdl3

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/metalgrid/weld/ui"
	"golang.org/x/image/font/gofont/goregular"
)

func (r *gpuPaintTestResult) checkEffects(renderer *gpuPaintRenderer) error {
	text := ui.PaintCommand{Type: ui.PaintText, Text: "Ag", FontSize: 13, Rect: ui.Rect{X: 16, Y: 8}, Color: ui.Color{R: 247, G: 228, B: 31, A: 185}}
	top := text
	top.Color = ui.Color{R: 10, G: 232, B: 200, A: 137}
	commands := []ui.PaintCommand{
		{Type: ui.PaintShadow, Rect: ui.Rect{X: 14.25, Y: 5.25, Width: 34.75, Height: 20.25}, Color: ui.Color{R: 89, G: 33, B: 181, A: 157},
			Shadow: ui.Shadow{Offset: ui.Point{X: -3.25, Y: 2}, Blur: 3.25, Spread: 2.5, Radius: 7.25},
			Clip:   new(ui.Rect{X: 15, Y: 6, Width: 10, Height: 7})},
		{Type: ui.PaintRect, Rect: ui.Rect{X: 15, Y: 5, Width: 31, Height: 18}, Color: ui.Color{R: 197, G: 38, B: 92, A: 127}},
		text,
		{Type: ui.PaintGradient, Rect: ui.Rect{X: 12.25, Y: 3.5, Width: 33.25, Height: 20.125},
			RoundedRect: ui.RoundedRect{Radius: 6.25}, Clip: new(ui.Rect{X: 13.375, Y: 3.875, Width: 28.5, Height: 19.25}),
			Gradient: ui.Gradient{Direction: ui.GradientToRight, From: ui.Color{R: 228, G: 46, B: 17, A: 29}, To: ui.Color{R: 15, G: 204, B: 239, A: 222}}},
		{Type: ui.PaintGradient, Rect: ui.Rect{X: 18.625, Y: 12.75, Width: 38.125, Height: 14.625},
			Clip:     new(ui.Rect{X: 19.375, Y: 13.25, Width: 32, Height: 12.25}),
			Gradient: ui.Gradient{Direction: ui.GradientToBottom, From: ui.Color{R: 42, G: 70, B: 244, A: 166}, To: ui.Color{R: 241, G: 191, B: 56, A: 51}}},
		top,
		{Type: ui.PaintShadow, Rect: ui.Rect{X: 59.25, Y: 23, Width: 7.25, Height: 5.25}, Color: ui.Color{R: 228, G: 97, B: 22, A: 177},
			Shadow: ui.Shadow{Offset: ui.Point{X: 1, Y: -2}, Spread: 2, Radius: 2.5}},
		{Type: ui.PaintGradient, Rect: ui.Rect{X: 45, Y: 2, Width: 12, Height: 8}, Clip: new(ui.Rect{X: 5, Y: 1, Width: 2, Height: 3}),
			Gradient: ui.Gradient{From: ui.Color{A: 255}, To: ui.Color{R: 255, A: 255}}},
	}
	bounds := image.Rect(0, 0, r.width, r.height)
	for _, tc := range []struct {
		name   string
		sx, sy float64
	}{
		{name: "1×", sx: 1, sy: 1},
		{name: "unequal axes", sx: 1.6, sy: 2},
		{name: "2×", sx: 2, sy: 2},
	} {
		var scale *gpuPaintScale
		if tc.sx != 1 || tc.sy != 1 {
			s, err := newGPUPaintScale(ui.Size{Width: float32(float64(r.width) / tc.sx), Height: float32(float64(r.height) / tc.sy)}, bounds.Size())
			if err != nil {
				return err
			}
			scale = &s
		}
		reversed := slices.Clone(commands)
		slices.Reverse(reversed)
		squareShadow := slices.Clone(commands)
		squareShadow[0].Shadow.Radius = 0
		square, _, err := referenceGPUEffects(bounds, squareShadow, tc.sx, tc.sy)
		if err != nil {
			return err
		}
		var forward *image.RGBA
		for order, list := range [][]ui.PaintCommand{commands, reversed} {
			draws, err := prepareGPUPaint(list, uint32(r.width), uint32(r.height), scale)
			if err != nil {
				return err
			}
			got, err := renderer.renderDraws(draws)
			if err != nil {
				return fmt.Errorf("effects %s order %d: %w", tc.name, order, err)
			}
			if got.Bounds() != bounds {
				return fmt.Errorf("effects %s order %d: readback bounds %v, want %v", tc.name, order, got.Bounds(), bounds)
			}
			if renderer.textStats.draws != 2 || renderer.textStats.vertexUploads != 1 {
				return fmt.Errorf("effects %s order %d: text batch crossed an effect: %+v", tc.name, order, renderer.textStats)
			}
			want, tolerance, err := referenceGPUEffects(bounds, list, tc.sx, tc.sy)
			if err != nil {
				return err
			}
			if order == 0 {
				forward = want
			}
			changed := 0
			for y := range r.height {
				for x := range r.width {
					g, w := got.RGBAAt(x, y), want.RGBAAt(x, y)
					delta, allowed := gpuPaintPixelDelta(g, w), int(tolerance.AlphaAt(x, y).A)
					if delta > allowed || (g.A == 0) != (w.A == 0) {
						return fmt.Errorf("effects %s order %d pixel (%d,%d) = %v; want %v (delta %d, allowed %d)", tc.name, order, x, y, g, w, delta, allowed)
					}
					r.effectMaxDelta = max(r.effectMaxDelta, delta)
					other := square.RGBAAt(x, y)
					if order == 1 {
						other = forward.RGBAAt(x, y)
					}
					if gpuPaintPixelDelta(w, other) > 2*allowed {
						changed++
					}
				}
			}
			if changed == 0 {
				return fmt.Errorf("effects %s order %d: fixture cannot distinguish changed shadow radius or paint order", tc.name, order)
			}
			r.effectFrames++
		}
	}
	return checkGradientEdge(renderer)
}

// A gradient over a coincident rounded base covers one silhouette. Composite
// the two colors at full coverage first, then mask the result once.
func checkGradientEdge(renderer *gpuPaintRenderer) error {
	base := ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 2, Y: 2, Width: 24, Height: 24},
		RoundedRect: ui.RoundedRect{Radius: 12}, Color: ui.Color{R: 255, A: 160}}
	gradient := base
	gradient.Type = ui.PaintGradient
	for _, direction := range []ui.GradientDirection{ui.GradientToBottom, ui.GradientToRight} {
		gradient.Gradient = ui.Gradient{Direction: direction, From: ui.Color{B: 255, A: 32}, To: ui.Color{B: 255, A: 255}}
		got, err := renderer.render([]ui.PaintCommand{base, gradient})
		if err != nil {
			return err
		}
		for y := range 24 {
			for x := range 24 {
				coverage := referenceCornerCoverage(float64(x)+0.5, float64(y)+0.5, 24, 24, 12)
				axis := y
				if direction == ui.GradientToRight {
					axis = x
				}
				blue := 32 + 223*(float64(axis)+0.5)/24
				red := 160 * (1 - blue/255)
				masked := func(v float64) uint8 { return uint8(math.Round(v * coverage)) }
				want := color.RGBA{R: masked(red), B: masked(blue), A: masked(red + blue)}
				if pixel := got.RGBAAt(x+2, y+2); gpuPaintPixelDelta(pixel, want) > 2 {
					return fmt.Errorf("gradient direction %d over base at (%d,%d) = %v; want %v", direction, x, y, pixel, want)
				}
			}
		}
	}
	return nil
}

// The oracle rasterizes logical geometry at sample centers. It does not
// consume GPU draws, uniforms, scissors, atlas geometry, or scale conversion.
func referenceGPUEffects(bounds image.Rectangle, commands []ui.PaintCommand, sx, sy float64) (*image.RGBA, *image.Alpha, error) {
	out, tolerance := image.NewRGBA(bounds), image.NewAlpha(bounds)
	blend := func(x, y int, c [4]float64, coverage float64, text bool) {
		alpha := c[3] * coverage / 255
		if alpha == 0 {
			return
		}
		c[3] = 255 // Source-over uses alpha once for all four channels.
		prev := out.RGBAAt(x, y)
		channels := [4]uint8{prev.R, prev.G, prev.B, prev.A}
		for i, old := range channels {
			channels[i] = uint8(math.Round(c[i]*alpha + float64(old)*(1-alpha)))
		}
		out.SetRGBA(x, y, color.RGBA{R: channels[0], G: channels[1], B: channels[2], A: channels[3]})
		steps := tolerance.AlphaAt(x, y).A + 1
		if text {
			steps++
		}
		tolerance.SetAlpha(x, y, color.Alpha{A: steps})
	}

	var font gpuAtlasFont
	defer font.close()
	if err := font.open(goregular.TTF, float32(13*sy)); err != nil {
		return nil, nil, err
	}
	colorAt := func(s ui.Color) [4]float64 {
		return [4]float64{float64(s.R), float64(s.G), float64(s.B), float64(s.A)}
	}
	for _, c := range commands {
		from, to := colorAt(c.Color), [4]float64{}
		if c.Type == ui.PaintGradient {
			from, to = colorAt(c.Gradient.From), colorAt(c.Gradient.To)
		}
		inClip := func(x, y float64) bool {
			// The shadow's entire geometry is inside the expanded clip, so
			// only target edges can cut its layers, regardless of the input clip.
			if c.Clip == nil || c.Type == ui.PaintShadow {
				return true
			}
			left, top := float64(c.Clip.X)*sx, float64(c.Clip.Y)*sy
			right, bottom := left+float64(c.Clip.Width)*sx, top+float64(c.Clip.Height)*sy
			if sx != 1 || sy != 1 {
				left, top, right, bottom = math.Floor(left), math.Floor(top), math.Ceil(right), math.Ceil(bottom)
			}
			return x >= left && x < right && y >= top && y < bottom
		}
		if c.Type == ui.PaintText {
			ink := image.NewRGBA(bounds)
			origin := image.Pt(int(math.Round(float64(c.Rect.X)*sx)), int(math.Round(float64(c.Rect.Y)*sy)))
			if _, _, err := referenceGPUAtlasRun(ink, font.font, gpuAtlasRun{text: c.Text, origin: origin, tint: color.NRGBA{A: 255}}); err != nil {
				return nil, nil, err
			}
			for y := range bounds.Dy() {
				for x := range bounds.Dx() {
					if inClip(float64(x)+.5, float64(y)+.5) {
						blend(x, y, from, float64(ink.RGBAAt(x, y).A)/255, true)
					}
				}
			}
			continue
		}

		layers := 1
		if c.Type == ui.PaintShadow {
			layers += int(math.Ceil(float64(c.Shadow.Blur)))
			if layers > 1 && from[3] > 0 {
				from[3] = max(1, math.Round(from[3]/float64(layers)))
			}
		}
		for layer := range layers {
			left, top := float64(c.Rect.X), float64(c.Rect.Y)
			w, h := float64(c.Rect.Width), float64(c.Rect.Height)
			radius := float64(c.RoundedRect.Radius)
			if c.Type == ui.PaintShadow {
				outset := float64(c.Shadow.Spread)
				if layers > 1 {
					outset += float64(c.Shadow.Blur) * (1 - float64(layer)/float64(layers-1))
				}
				left += float64(c.Shadow.Offset.X) - outset
				top += float64(c.Shadow.Offset.Y) - outset
				w, h = w+2*outset, h+2*outset
				radius = min(64, float64(c.Shadow.Radius)+outset)
			}
			left, top, w, h = left*sx, top*sy, w*sx, h*sy
			radius = min(radius*min(sx, sy), w/2, h/2)
			for y := range bounds.Dy() {
				for x := range bounds.Dx() {
					px, py := float64(x)+.5, float64(y)+.5
					dx, dy := px-left, py-top
					if dx < 0 || dy < 0 || dx >= w || dy >= h || !inClip(px, py) {
						continue
					}
					coverage := referenceCornerCoverage(dx, dy, w, h, radius)
					ink := from
					if c.Type == ui.PaintGradient {
						f := dy / h
						if c.Gradient.Direction == ui.GradientToRight {
							f = dx / w
						}
						for i := range ink {
							ink[i] = from[i]*(1-f) + to[i]*f
						}
					}
					blend(x, y, ink, coverage, false)
				}
			}
		}
	}
	return out, tolerance, nil
}
