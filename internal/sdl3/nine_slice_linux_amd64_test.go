package sdl3

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const sliceWidth, sliceHeight = 120, 80

var _ = Describe("Nine-slice pixel coverage", func() {
	It("samples each visible pixel exactly once on the SDL renderer", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		p, err := NewPlatformWithOptions(PlatformOptions{Title: "slice proof", Width: sliceWidth, Height: sliceHeight, Backend: BackendRenderer, ImageCacheBytes: 211 * 177 * 4})
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(p.Close()).To(Succeed()) }()
		Expect(checkSlicePixels(nil, p)).To(Succeed())
	})
})

func checkSlicePixels(renderer *gpuPaintRenderer, p *Platform) error {
	const width, height = sliceWidth, sliceHeight
	// Encode state in red, row in green, and column in blue. The sheet is
	// premultiplied and half-transparent throughout, so a hole reads alpha 0
	// and a double draw reads about 192 instead of 128, even at a seam.
	pixels := image.NewRGBA(image.Rect(0, 0, 211, 177))
	stateRed := [3]uint8{15, 72, 125}
	for y := range pixels.Bounds().Dy() {
		row := y % 59
		for x := range pixels.Bounds().Dx() {
			pixels.SetRGBA(x, y, color.RGBA{R: stateRed[y/59], G: uint8(6 + row/10 + 4*(row%29)), B: uint8(8 + x/11 + 4*(x%24)), A: 128})
		}
	}
	sheet, err := ui.NewImage(pixels)
	if err != nil {
		return fmt.Errorf("create nine-slice sheet: %w", err)
	}
	regular := ui.SliceInsets{Left: 44, Top: 29, Right: 44, Bottom: 29}
	unequal := ui.SliceInsets{Left: 52, Top: 36, Right: 26, Bottom: 18}

	// These are measured source/destination landmarks for the test cases,
	// not computed from emitted commands. Each row says which coordinates to
	// sample at the destination endpoints and where filtering may reach.
	normalX := []nineSlicePixelBand{{0, 22, 0, 44, 0, 44}, {22, 55.375, 44, 167, 44, 167}, {55.375, 77.375, 167, 211, 167, 211}}
	normalY := []nineSlicePixelBand{{0, 14.5, 0, 29, 0, 29}, {14.5, 29.75, 29, 30, 29, 30}, {29.75, 44.25, 30, 59, 30, 59}}
	// With the middle gone and a density of 2, each half keeps a 2:1 source
	// slope from its outer edge. The sample coordinates jump at the join.
	shortX := []nineSlicePixelBand{{0, 13.8125, 0, 27.625, 0, 44}, {13.8125, 27.625, 183.375, 211, 167, 211}}
	shortY := []nineSlicePixelBand{{0, 9.8125, 0, 19.625, 0, 29}, {9.8125, 19.625, 39.375, 59, 30, 59}}
	// For unequal insets the split is 2:1 on both axes, not halfway and not
	// the result of removing the same number of pixels from each side.
	unequalX := []nineSlicePixelBand{{0, 17, 0, 34, 0, 52}, {17, 25.5, 194, 211, 185, 211}}
	unequalY := []nineSlicePixelBand{{0, 12.5, 0, 25, 0, 36}, {12.5, 18.75, 46.5, 59, 41, 59}}
	cases := []struct {
		name   string
		w, h   float32
		clip   *ui.Rect
		insets ui.SliceInsets
		x, y   []nineSlicePixelBand
	}{
		{"near tie", 77.375, 44.25, nil, regular, normalX, normalY},
		{"half pixel", 77.375, 44.25, nil, regular, normalX, normalY},
		{"normal", 77.375, 44.25, nil, regular, normalX, normalY},
		{"normal with clip", 77.375, 44.25, new(ui.Rect{X: 11.125, Y: 7.875, Width: 60.375, Height: 32.25}), regular, normalX, normalY},
		{"narrow", 27.625, 44.25, nil, regular, shortX, normalY},
		{"short", 77.375, 19.625, nil, regular, normalX, shortY},
		{"narrow and short with clip", 27.625, 19.625, new(ui.Rect{X: 9.125, Y: 7.875, Width: 19.125, Height: 11.625}), regular, shortX, shortY},
		{"unequal insets", 25.5, 18.75, nil, unequal, unequalX, unequalY},
	}

	physical := image.Pt(width, height)
	for _, factor := range []float64{1, 1.25} {
		scale, err := newGPUPaintScale(ui.Size{Width: float32(width / factor), Height: float32(height / factor)}, physical)
		if err != nil {
			return err
		}
		for state := range stateRed {
			view, err := sheet.Region(image.Rect(0, state*59, 211, (state+1)*59))
			if err != nil {
				return fmt.Errorf("make state view %d: %w", state, err)
			}
			for _, tc := range cases {
				density := float32(2)
				if p != nil {
					density /= float32(factor)
				}
				skin, err := ui.NewNineSlice(view, tc.insets, density)
				if err != nil {
					return fmt.Errorf("make %s skin for state %d: %w", tc.name, state, err)
				}
				// The fractional origin exercises subpixel seams without ties in
				// nearest sampling. Both outer Y edges exercise linear clamping.
				dst := ui.Rect{X: 5.3125, Y: 4.3125, Width: tc.w, Height: tc.h}
				if tc.name == "near tie" {
					dst.X, dst.Y = 5.5001, 4.0001
				}
				if tc.name == "half pixel" {
					dst.X, dst.Y = 5.5, 4
				}
				ref := nineSlicePixelReference{pixels, state * 59, dst, tc.clip, tc.x, tc.y}
				for _, mode := range []struct {
					name    string
					filters []ui.ImageFilter
				}{
					{"nearest", []ui.ImageFilter{ui.FilterNearest}},
					{"default linear", nil},
				} {
					ctx := ui.NewPaintContext(ui.Point{})
					target := dst
					if p != nil {
						// The SDL renderer accepts physical coordinates. Supply the equivalent
						// density and viewport clip in those coordinates.
						f := float32(factor)
						target = ui.Rect{X: dst.X * f, Y: dst.Y * f, Width: dst.Width * f, Height: dst.Height * f}
						if tc.clip != nil {
							box := scale.coordinates.PixelClip(*tc.clip)
							ctx.SetClip(ui.Rect{X: float32(box.Min.X), Y: float32(box.Min.Y), Width: float32(box.Dx()), Height: float32(box.Dy())})
						}
					} else if tc.clip != nil {
						ctx.SetClip(*tc.clip)
					}
					label := fmt.Sprintf("%s, state %d, %g×, %s", tc.name, state, factor, mode.name)
					if err := ctx.DrawNineSlice(skin, target, mode.filters...); err != nil {
						return fmt.Errorf("%s: draw: %w", label, err)
					}
					var got *image.RGBA
					if p != nil {
						result, err := p.DrawFrame(ui.Color{A: 255}, ctx.Commands(), true)
						if err != nil {
							return err
						}
						if !result.Presented {
							return fmt.Errorf("%s: frame not presented", label)
						}
						got = result.Screenshot
					} else {
						draws, err := prepareGPUPaint(ctx.Commands(), width, height, &scale)
						if err != nil {
							return fmt.Errorf("%s: prepare: %w", label, err)
						}
						got, err = renderer.renderDraws(draws)
						if err != nil {
							return fmt.Errorf("%s: render: %w", label, err)
						}
					}
					if got == nil || got.Bounds() != (image.Rectangle{Max: physical}) {
						return fmt.Errorf("%s: missing %v readback", label, physical)
					}
					if err := ref.compare(got, factor, len(mode.filters) == 0, p != nil); err != nil {
						return fmt.Errorf("%s: %w", label, err)
					}
				}
			}
		}
	}
	if p != nil && (p.bitmaps.uploads != 1 || p.bitmaps.bytes != 211*177*4) {
		return fmt.Errorf("SDL sheet: %d uploads, %d resident bytes", p.bitmaps.uploads, p.bitmaps.bytes)
	}
	if renderer != nil && (renderer.bitmaps.uploads != 1 || renderer.bitmaps.bytes != 211*177*4) {
		return fmt.Errorf("nine-slice sheet: %d uploads, %d resident bytes", renderer.bitmaps.uploads, renderer.bitmaps.bytes)
	}
	return nil
}

// A band maps a visible destination interval to an interval in the original
// 211×59 view. The sample limits are from the whole uncropped source band.
type nineSlicePixelBand struct {
	from, to             float64
	sourceFrom, sourceTo float64
	sampleFrom, sampleTo int
}

func (b nineSlicePixelBand) texels(at float64, linear bool, bias float64) (int, int, float64) {
	s := b.sourceFrom + (at-b.from)/(b.to-b.from)*(b.sourceTo-b.sourceFrom)
	if !linear {
		i := max(b.sampleFrom, min(b.sampleTo-1, int(s+bias)))
		return i, i, 0
	}
	s = max(float64(b.sampleFrom), min(s-0.5, float64(b.sampleTo-1)))
	i := int(s)
	return i, min(i+1, b.sampleTo-1), s - float64(i)
}

type nineSlicePixelReference struct {
	pixels *image.RGBA
	row    int
	dst    ui.Rect
	clip   *ui.Rect
	x, y   []nineSlicePixelBand
}

func (r nineSlicePixelReference) compare(got *image.RGBA, scale float64, linear, opaque bool) error {
	for y := range got.Bounds().Dy() {
		for x := range got.Bounds().Dx() {
			px, py := float64(x)+0.5, float64(y)+0.5
			want := r.sample(px, py, scale, linear, 0, 0)
			tolerance := 0
			if want.A != 0 {
				// As in the bitmap proof, allow one byte for the blend and one
				// for linear filtering. Pixels outside the skin must stay clear.
				tolerance = 1
				if linear {
					tolerance++
				}
			}
			if opaque {
				want.A = 255
			}
			if actual := got.RGBAAt(x, y); gpuPaintPixelDelta(actual, want) > tolerance {
				if !linear && r.nearestTie(actual, px, py, scale, opaque) {
					continue
				}
				return fmt.Errorf("pixel (%d,%d): got %v, want %v (channel tolerance %d)", x, y, actual, want, tolerance)
			}
		}
	}
	return nil
}

// Hardware interpolation can select either adjacent texel within 1/1024
// source pixel of a nearest tie. Never change the cell, state or coverage.
func (r nineSlicePixelReference) nearestTie(actual color.RGBA, px, py, scale float64, opaque bool) bool {
	const epsilon = 1.0 / 1024
	for _, dx := range []float64{-epsilon, epsilon} {
		for _, dy := range []float64{-epsilon, epsilon} {
			alt := r.sample(px, py, scale, false, dx, dy)
			if alt.A == 0 {
				return false
			}
			if opaque {
				alt.A = 255
			}
			if gpuPaintPixelDelta(actual, alt) <= 1 {
				return true
			}
		}
	}
	return false
}

func (r nineSlicePixelReference) sample(px, py, scale float64, linear bool, dx, dy float64) color.RGBA {
	// The frame scales its viewport clip outward to whole pixels without
	// changing the logical mapping or coverage of the destination itself.
	if c := r.clip; c != nil &&
		(px < math.Floor(float64(c.X)*scale) || px >= math.Ceil(float64(c.X+c.Width)*scale) ||
			py < math.Floor(float64(c.Y)*scale) || py >= math.Ceil(float64(c.Y+c.Height)*scale)) {
		return color.RGBA{}
	}
	x, y := px/scale-float64(r.dst.X), py/scale-float64(r.dst.Y)
	for _, h := range r.y {
		if y < h.from || y >= h.to {
			continue
		}
		for _, w := range r.x {
			if x < w.from || x >= w.to {
				continue
			}
			x0, x1, fx := w.texels(x, linear, dx)
			y0, y1, fy := h.texels(y, linear, dy)
			a, b := r.pixels.RGBAAt(x0, r.row+y0), r.pixels.RGBAAt(x1, r.row+y0)
			c, d := r.pixels.RGBAAt(x0, r.row+y1), r.pixels.RGBAAt(x1, r.row+y1)
			interpolate := func(a, b, c, d uint8) uint8 {
				top := (1-fx)*float64(a) + fx*float64(b)
				bottom := (1-fx)*float64(c) + fx*float64(d)
				return uint8(math.Round((1-fy)*top + fy*bottom))
			}
			return color.RGBA{R: interpolate(a.R, b.R, c.R, d.R), G: interpolate(a.G, b.G, c.G, d.G), B: interpolate(a.B, b.B, c.B, d.B), A: interpolate(a.A, b.A, c.A, d.A)}
		}
	}
	return color.RGBA{}
}
