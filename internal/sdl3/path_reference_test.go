package sdl3

import (
	"fmt"
	"image"
	"math"
	"runtime"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The software fixture scales the coordinates explicitly. The GPU fixture
// passes unscaled commands through responsive preparation instead.
func pathScene(scale float32) ([]ui.PaintCommand, error) {
	p := func(x, y float32) ui.Point { return ui.Point{X: x * scale, Y: y * scale} }
	ctx := ui.NewPaintContext(ui.Point{})
	ctx.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{Width: 128, Height: 64}, Color: ui.Color{B: 40, A: 255}})
	if err := ctx.FillCircle(p(14, 13), 10*scale, ui.Fill{Color: ui.Color{R: 240, A: 170}}); err != nil {
		return nil, err
	}
	if err := ctx.DrawLine(p(8, 13), p(29, 13), ui.Stroke{Width: 5 * scale, Cap: ui.CapRound, Color: ui.Color{G: 204, A: 160}}); err != nil {
		return nil, err
	}
	var path ui.Path
	for _, inset := range []float32{0, 4} {
		path.MoveTo(p(35+inset, 4+inset))
		path.LineTo(p(55-inset, 4+inset))
		path.LineTo(p(55-inset, 24-inset))
		path.LineTo(p(35+inset, 24-inset))
		path.Close()
	}
	if err := ctx.FillPath(&path, ui.Fill{Rule: ui.FillEvenOdd, Color: ui.Color{R: 255, G: 255, A: 255}}); err != nil {
		return nil, err
	}
	ctx.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{X: 12 * scale, Y: 12 * scale, Width: 4 * scale, Height: 4 * scale}, Color: ui.Color{R: 20, G: 30, B: 90, A: 255}})
	var lens ui.Path
	lens.MoveTo(p(40, 18))
	lens.QuadTo(p(44.5, 6), p(49, 18))
	lens.CubicTo(p(46, 16), p(43, 16), p(40, 18))
	if err := ctx.FillPath(&lens, ui.Fill{Color: ui.Color{R: 100, B: 200, A: 255}}); err != nil {
		return nil, err
	}
	ctx.SetClip(ui.Rect{X: 36 * scale, Y: 26 * scale, Width: 12 * scale, Height: 6 * scale})
	if err := ctx.DrawLine(p(32, 29), p(54, 29), ui.Stroke{Width: 4 * scale, Color: ui.Color{B: 240, A: 255}}); err != nil {
		return nil, err
	}
	return ctx.Commands(), nil
}

// Integrate analytic circle, capsule and nested box predicates. No generated
// segments, edge bins or native paint data participate in the reference.
func checkPathScene(img *image.RGBA, scale float64, logicalWidth float32) error {
	// GPU scissoring rounds outward using the actual float32 viewport.
	// At 1.5×, 36*128/float32(128/1.5) is just below 54.
	left, right := int(36*scale), int(48*scale)
	if logicalWidth > 0 {
		left = int(math.Floor(36 * 128 / float64(logicalWidth)))
		right = int(math.Ceil(48 * 128 / float64(logicalWidth)))
	}
	if img == nil || img.Bounds() != image.Rect(0, 0, 128, 64) {
		return fmt.Errorf("path: expected a 128×64 frame")
	}
	for y := range 64 {
		for x := range 128 {
			var disk, line, hole, clip, lens, uncertain int
			for j := range 8 {
				for i := range 8 {
					u, v := (float64(x)+(float64(i)+0.5)/8)/scale, (float64(y)+(float64(j)+0.5)/8)/scale
					circleDistance := math.Hypot(u-14, v-13) - 10
					lineDistance := math.Hypot(u-min(29, max(8, u)), v-13) - 2.5
					if circleDistance < 0 {
						disk++
					}
					if lineDistance < 0 {
						line++
					}
					if u >= 35 && u < 55 && v >= 4 && v < 24 && !(u >= 39 && u < 51 && v >= 8 && v < 20) {
						hole++
					}
					// Both curves have x = 40 + 9t when read left to right.
					t := (u - 40) / 9
					// Allow samples within the flattening error of an analytic boundary.
					// The maximum absolute slope of either lens curve is below 3.
					if math.Abs(circleDistance)*scale <= 1.0/128 || math.Abs(lineDistance)*scale <= 1.0/128 || (t >= 0 && t <= 1 && min(math.Abs(v-18+24*t*(1-t)), math.Abs(v-18+6*t*(1-t)))*scale <= 4.0/128) {
						uncertain++
					}
					if t >= 0 && t <= 1 && v >= 18-24*t*(1-t) && v < 18-6*t*(1-t) {
						lens++
					}
					if x >= left && x < right && v >= 27 && v < 31 {
						clip++
					}
				}
			}
			want := [3]float64{0, 0, 40}
			over := func(rgb [3]float64, alpha float64) {
				for k := range want {
					want[k] = rgb[k]*alpha + want[k]*(1-alpha)
				}
			}
			over([3]float64{240, 0, 0}, float64(disk)*170/(64*255))
			over([3]float64{0, 204, 0}, float64(line)*160/(64*255))
			over([3]float64{255, 255, 0}, float64(hole)/64)
			if x >= int(12*scale) && x < int(16*scale) && y >= int(12*scale) && y < int(16*scale) {
				want = [3]float64{20, 30, 90}
			}
			over([3]float64{100, 0, 200}, float64(lens)/64)
			over([3]float64{0, 0, 240}, float64(clip)/64)
			pixel := img.RGBAAt(x, y)
			tolerance := 2.0 + float64(uncertain)*255/64
			for k, got := range [...]uint8{pixel.R, pixel.G, pixel.B} {
				if math.Abs(float64(got)-want[k]) > tolerance {
					return fmt.Errorf("path at %gx (%d,%d) = %v; want RGB %.1f (tolerance %g)", scale, x, y, pixel, want, tolerance)
				}
			}
		}
	}
	return nil
}

var _ = Describe("SDL path coverage", func() {
	It("composites winding, clips and curved edges at integer and fractional sizes", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		p, err := NewPlatform("path reference", 128, 64)
		Expect(err).NotTo(HaveOccurred())
		defer p.Close()
		for _, scale := range []float32{1, 1.5, 2} {
			commands, err := pathScene(scale)
			Expect(err).NotTo(HaveOccurred())
			frame, err := p.DrawFrame(ui.Color{A: 255}, commands, true)
			Expect(err).NotTo(HaveOccurred())
			Expect(checkPathScene(frame.Screenshot, float64(scale), 0)).To(Succeed())
		}
	})
})
