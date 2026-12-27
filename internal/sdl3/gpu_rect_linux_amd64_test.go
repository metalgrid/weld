package sdl3

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"slices"
	"testing"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("offscreen rectangle preparation", func() {
	It("matches the shader's four std140 vec4 offsets and block size", func() {
		var uniform gpuRectUniform
		Expect(unsafe.Offsetof(uniform.bounds)).To(Equal(uintptr(0)))
		Expect(unsafe.Offsetof(uniform.rgba)).To(Equal(uintptr(16)))
		Expect(unsafe.Offsetof(uniform.shape)).To(Equal(uintptr(32)))
		Expect(unsafe.Offsetof(uniform.stop)).To(Equal(uintptr(48)))
		Expect(unsafe.Sizeof(uniform)).To(Equal(uintptr(64)))
	})

	It("preserves list order and original geometry while clipping pixel centers to the target", func() {
		r := gpuRectRenderer{frame: &gpuFrame{width: 10, height: 8}}
		draws, err := r.prepare([]ui.PaintCommand{
			{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: -2, Y: 1, Width: 12, Height: 6},
				Clip:  new(ui.Rect{X: -4, Y: 2.5, Width: 8.5, Height: 10}),
				Color: ui.Color{R: 255, G: 128, A: 64}, RoundedRect: ui.RoundedRect{Radius: 8}},
			{Type: ui.PaintRect, Rect: ui.Rect{X: 9.5, Y: -2, Width: 20, Height: 5}, Color: ui.Color{B: 255, A: 255}},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(draws).To(Equal([]gpuRectDraw{
			{scissor: sdl.Rect{Y: 2, W: 4, H: 5}, uniform: gpuRectUniform{
				bounds: gpuRectBounds{-2, 1, 10, 7}, rgba: [4]float32{1, 128.0 / 255, 0, 64.0 / 255}, shape: [4]float32{3}}},
			{scissor: sdl.Rect{X: 9, W: 1, H: 3}, uniform: gpuRectUniform{
				bounds: gpuRectBounds{9.5, -2, 29.5, 3}, rgba: [4]float32{0, 0, 1, 1}}},
		}))
	})

	DescribeTable("skips commands that cover no target pixel centers", func(rect ui.Rect, clip *ui.Rect) {
		r := gpuRectRenderer{frame: &gpuFrame{width: 10, height: 8}}
		draws, err := r.prepare([]ui.PaintCommand{{Type: ui.PaintRect, Rect: rect, Clip: clip}})
		Expect(err).NotTo(HaveOccurred())
		Expect(draws).To(BeEmpty())
	},
		Entry("zero area", ui.Rect{Height: 4}, nil),
		Entry("negative area", ui.Rect{X: 3, Width: -2, Height: 2}, nil),
		Entry("outside the target", ui.Rect{X: 1e30, Width: 1e29, Height: 1}, nil),
		Entry("disjoint clip", ui.Rect{Width: 3, Height: 3}, new(ui.Rect{X: 3, Width: 2, Height: 2})),
		Entry("subpixel rectangle between centers", ui.Rect{X: 0.6, Width: 0.8, Height: 3}, nil),
	)

	DescribeTable("rejects invalid paint after a valid draw without acquiring a command buffer", func(command ui.PaintCommand, diagnostic string) {
		// Native calls are deliberately unwired: any attempt to acquire a
		// command buffer would fail the spec before returning an error.
		r := gpuRectRenderer{frame: &gpuFrame{width: 10, height: 8}}
		frame, err := r.render([]ui.PaintCommand{{Type: ui.PaintRect, Rect: ui.Rect{Width: 4, Height: 4}}, command})
		Expect(frame).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring(diagnostic)))
		Expect(r.frame).NotTo(BeNil())
	},
		Entry("clipped-out text", ui.PaintCommand{Type: ui.PaintText}, "command 1 has unsupported paint type"),
		Entry("unknown type", ui.PaintCommand{Type: 255}, "command 1 has unsupported paint type"),
		Entry("invalid rounded radius", ui.PaintCommand{Type: ui.PaintRoundedRect, RoundedRect: ui.RoundedRect{Radius: 65}}, "command 1: ui: rounded rectangle radius"),
		Entry("NaN rectangle", ui.PaintCommand{Rect: ui.Rect{X: float32(math.NaN())}}, "command 1 has non-finite rectangle bounds"),
		Entry("infinite clip", ui.PaintCommand{Clip: new(ui.Rect{Width: float32(math.Inf(1))})}, "command 1 has non-finite clip bounds"),
	)
})

const (
	gpuRectChild = "weld-gpu-rect-child"
	gpuRectPass  = "WELD_GPU_RECT_VALIDATED"
)

var (
	gpuRectEvidence gpuRectTestResult
	gpuRectError    error
)

type gpuRectTestResult struct {
	gpuDeviceInfo
	frames, width, height, maxDelta int
}

func TestGPUOffscreenRects(t *testing.T) {
	if !superviseGPU(t, gpuRectChild, gpuRectPass) {
		return
	}
	r := gpuRectEvidence
	t.Logf("SDL %s video=%q backend=%q physical=%q driver=%q version=%q info=%q",
		r.version, r.video, r.backend, r.device, r.driver, r.driverVersion, r.driverInfo)
	if gpuRectError != nil {
		t.Fatal(gpuRectError)
	}
	t.Logf("%d %dx%d RGBA8 frames on one renderer; %d pixels matched the reference (maximum channel delta %d)",
		r.frames, r.width, r.height, r.frames*r.width*r.height, r.maxDelta)
	fmt.Println(gpuRectPass)
}

func checkGPURectFrames() (gpuRectTestResult, error) {
	result := gpuRectTestResult{width: 37, height: 23}
	info, err := withHardwareGPU(result.check)
	result.gpuDeviceInfo = info
	return result, err
}

func (r *gpuRectTestResult) check(abi *gpuABI, device *sdl.GPUDevice) error {
	renderer, err := newGPURectRenderer(abi, device, r.width, r.height)
	if err != nil {
		return err
	}
	defer renderer.close()

	commands := []ui.PaintCommand{
		{Type: ui.PaintRect, Rect: ui.Rect{X: 2, Y: 3, Width: 13, Height: 11}, Color: ui.Color{R: 48, G: 83, B: 171, A: 255}},
		{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 6, Y: 5, Width: 20, Height: 13}, RoundedRect: ui.RoundedRect{Radius: 5},
			Color: ui.Color{R: 255, G: 53, B: 17, A: 120}},
		{Type: ui.PaintRect, Rect: ui.Rect{X: 10, Y: 8, Width: 15, Height: 14}, Clip: new(ui.Rect{X: 12, Y: 0, Width: 9, Height: 19}),
			Color: ui.Color{R: 27, G: 235, B: 81, A: 170}},
		{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 31, Y: -2, Width: 10, Height: 9}, RoundedRect: ui.RoundedRect{Radius: 64},
			Clip: new(ui.Rect{X: 32.5, Y: 0, Width: 5, Height: 5}), Color: ui.Color{R: 89, G: 162, B: 230, A: 255}},
		{Type: ui.PaintRect, Rect: ui.Rect{X: 20, Y: 4, Width: 9, Height: 6}, Clip: new(ui.Rect{X: 31, Width: 3, Height: 10}),
			Color: ui.Color{R: 255, A: 255}},
	}
	reordered := slices.Clone(commands)
	reordered[1], reordered[2] = reordered[2], reordered[1]
	changed := []ui.PaintCommand{
		{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: -2, Y: 14, Width: 10, Height: 10}, RoundedRect: ui.RoundedRect{Radius: 3},
			Color: ui.Color{R: 41, G: 50, B: 238, A: 205}},
		{Type: ui.PaintRect, Rect: ui.Rect{X: 22.5, Y: 17.25, Width: 7, Height: 2.25}, Color: ui.Color{R: 231, B: 121, A: 255}},
	}
	// The top row starts on a pixel center. Its tangent must not jump
	// from half to full alpha where the arc joins the straight edge.
	tangent := []ui.PaintCommand{{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 1.5, Y: 2.5, Width: 32, Height: 16},
		RoundedRect: ui.RoundedRect{Radius: 8}, Color: ui.Color{R: 255, A: 255}}}
	var first *image.RGBA
	var saved []byte
	for i, frame := range [][]ui.PaintCommand{commands, reordered, changed, tangent, nil} {
		got, err := renderer.render(frame)
		if err != nil {
			return fmt.Errorf("frame %d: %w", i, err)
		}
		if got.Bounds() != image.Rect(0, 0, r.width, r.height) || got.Stride != 4*r.width || len(got.Pix) != 4*r.width*r.height {
			return fmt.Errorf("frame %d: unexpected readback layout: bounds %v, stride %d, bytes %d", i, got.Bounds(), got.Stride, len(got.Pix))
		}
		if i == 0 {
			first, saved = got, bytes.Clone(got.Pix)
		} else if !bytes.Equal(first.Pix, saved) || bytes.Equal(got.Pix, saved) {
			return fmt.Errorf("frame %d: changed paint did not produce fresh independent pixels", i)
		}
		for y := range r.height {
			for x := range r.width {
				want, blended := referenceGPURectPixel(frame, x, y)
				off := got.PixOffset(x, y)
				for channel, expected := range want {
					delta := int(math.Abs(float64(int(got.Pix[off+channel]) - int(expected))))
					r.maxDelta = max(r.maxDelta, delta)
					// Allow one UNORM step for fixed-function blend precision;
					// clear and opaque-only pixels must match exactly.
					if delta > 1 || !blended && delta != 0 {
						return fmt.Errorf("frame %d pixel (%d,%d) = %v; want %v (channel %d, delta %d)",
							i, x, y, got.Pix[off:off+4], want, channel, delta)
					}
				}
			}
		}
		r.frames++
	}
	return nil
}

// referenceCornerCoverage counts a 16 by 16 grid of subpixel centers against
// the four corner circles. Clipping and straight edges use the pixel center.
func referenceCornerCoverage(dx, dy, w, h, radius float64) float64 {
	// Count whole pixel cells between the first and last included centers.
	// Use those edges for the curve, independently of any clip.
	left, top := math.Floor(dx), math.Floor(dy)
	w, h = left+math.Ceil(w-dx), top+math.Ceil(h-dy)
	dx, dy = left+0.5, top+0.5
	radius = min(radius, w/2, h/2)
	if min(dx, w-dx) >= radius+0.5 || min(dy, h-dy) >= radius+0.5 {
		return 1
	}
	const n = 16
	inside := 0
	for j := range n {
		y := dy - 0.5 + (float64(j)+0.5)/n
		for i := range n {
			x := dx - 0.5 + (float64(i)+0.5)/n
			cx := max(0, radius-min(x, w-x))
			cy := max(0, radius-min(y, h-y))
			if cx*cx+cy*cy <= radius*radius {
				inside++
			}
		}
	}
	return float64(inside) / (n * n)
}

// referenceGPURectPixel composites the original commands without using GPU
// scissors, prepared geometry or shader uniforms.
func referenceGPURectPixel(commands []ui.PaintCommand, x, y int) (dst [4]byte, blended bool) {
	px, py := float64(x)+0.5, float64(y)+0.5
	inside := func(rect ui.Rect) bool {
		localX, localY := px-float64(rect.X), py-float64(rect.Y)
		return localX >= 0 && localX < float64(rect.Width) && localY >= 0 && localY < float64(rect.Height)
	}
	for _, c := range commands {
		if !inside(c.Rect) || c.Clip != nil && !inside(*c.Clip) {
			continue
		}
		a := int(c.Color.A)
		if c.Type == ui.PaintRoundedRect {
			w, h := float64(c.Rect.Width), float64(c.Rect.Height)
			radius := min(float64(c.RoundedRect.Radius), w/2, h/2)
			coverage := referenceCornerCoverage(px-float64(c.Rect.X), py-float64(c.Rect.Y), w, h, radius)
			a = int(math.Round(float64(a) * coverage))
		}
		// Composite over the previous RGBA8 value, rounding after each draw.
		if a != 0 {
			blended = a != 255
		}
		for i, src := range [4]byte{c.Color.R, c.Color.G, c.Color.B, 255} {
			dst[i] = byte((int(src)*a + int(dst[i])*(255-a) + 127) / 255)
		}
	}
	return dst, blended
}
