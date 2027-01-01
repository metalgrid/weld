package sdl3

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/paintclip"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SDL paint rendering", func() {
	It("renders existing rectangle, text, and nine-slice commands", func() {
		platform, err := NewPlatform("legacy paint test", 160, 160)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(platform.Close)

		size, err := platform.MeasureText("Hello", "", 16)
		Expect(err).NotTo(HaveOccurred())
		path := filepath.Join(GinkgoT().TempDir(), "nine.png")
		file, err := os.Create(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(png.Encode(file, image.NewRGBA(image.Rect(0, 0, 12, 12)))).To(Succeed())
		Expect(file.Close()).To(Succeed())

		Expect(platform.Render([]ui.PaintCommand{
			{Type: ui.PaintRect, Rect: ui.Rect{Width: 20, Height: 20}, Color: ui.Color{R: 255, A: 255}},
			{Type: ui.PaintText, Rect: ui.Rect{X: 30, Width: size.Width, Height: size.Height}, Color: ui.Color{R: 255, A: 255}, Text: "Hello", FontSize: 16},
			{
				Type: ui.PaintNineTile,
				Rect: ui.Rect{X: 80, Width: 40, Height: 40},
				NineTile: &ui.NineTile{
					Path: path, Slice: ui.Edges{Left: 3, Right: 3, Top: 3, Bottom: 3},
				},
			},
		})).To(Succeed())
		Expect(platform.Present()).To(Succeed())
	})

	It("renders new geometry and preserves outward shadow pixels beyond the clip", func() {
		platform, err := NewPlatform("geometry paint test", 160, 160)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(platform.Close)
		Expect(platform.Clear(0, 0, 0, 255)).To(Succeed())

		Expect(platform.Render([]ui.PaintCommand{
			{
				Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 10, Y: 10, Width: 50, Height: 40},
				Color: ui.Color{R: 255, A: 255}, RoundedRect: ui.RoundedRect{Radius: 8},
				Clip: &ui.Rect{Width: 100, Height: 100},
			},
			{
				Type: ui.PaintGradient, Rect: ui.Rect{X: 70, Y: 10, Width: 50, Height: 40},
				Gradient: ui.Gradient{From: ui.Color{R: 255, A: 255}, To: ui.Color{B: 255, A: 255}, Direction: ui.GradientToRight},
				Clip:     &ui.Rect{Width: 100, Height: 100},
			},
			{
				Type: ui.PaintShadow, Rect: ui.Rect{X: 20, Y: 70, Width: 20, Height: 20},
				Color:  ui.Color{R: 255, G: 255, B: 255, A: 255},
				Shadow: ui.Shadow{Offset: ui.Point{X: 3, Y: 4}, Blur: 4, Spread: 2, Radius: 6},
				Clip:   &ui.Rect{Width: 30, Height: 30},
			},
		})).To(Succeed())

		rounded := readRenderedPixel(platform, 35, 30)
		Expect(int(rounded[0])).To(BeNumerically(">", 0))
		gradient := readRenderedPixel(platform, 95, 30)
		Expect(int(gradient[0])).To(BeNumerically(">", 0))
		Expect(int(gradient[2])).To(BeNumerically(">", 0))
		outward := readRenderedPixel(platform, 35, 75)
		Expect(int(outward[0]) + int(outward[1]) + int(outward[2])).To(BeNumerically(">", 0))
	})

	It("clips sealed descendant shadows to the viewport in rendered pixels", func() {
		platform, err := NewPlatform("sealed shadow paint test", 64, 64)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(platform.Close)
		Expect(platform.Clear(0, 0, 0, 255)).To(Succeed())

		root := ui.NewPaintContext(ui.Point{})
		viewport := root.Child(ui.Point{X: 10, Y: 10})
		viewport.SetClip(ui.Rect{Width: 20, Height: 20})
		paintclip.Seal(viewport)
		child := viewport.Child(ui.Point{})
		shadow := ui.PaintCommand{
			Type: ui.PaintShadow, Rect: ui.Rect{X: 20, Y: 4, Width: 10, Height: 10},
			Shadow: ui.Shadow{Blur: 2}, Color: ui.Color{R: 255, A: 255},
		}
		child.Add(shadow)
		shadow.Rect.X = 30
		child.Add(shadow)
		viewport.Append(child.Commands())
		root.Append(viewport.Commands())
		Expect(platform.Render(root.Commands())).To(Succeed())

		Expect(readRenderedPixel(platform, 29, 19)[0]).To(BeNumerically(">", 0))
		Expect(readRenderedPixel(platform, 30, 19)).To(BeZero())
		Expect(readRenderedPixel(platform, 45, 19)).To(BeZero())
	})

	It("fades shadow alpha toward the edges", func() {
		platform, err := NewPlatform("shadow fade test", 96, 96)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(platform.Close)
		Expect(platform.Clear(0, 0, 0, 255)).To(Succeed())
		Expect(platform.Render([]ui.PaintCommand{{
			Type:  ui.PaintShadow,
			Rect:  ui.Rect{X: 24, Y: 24, Width: 32, Height: 32},
			Color: ui.Color{R: 255, G: 255, B: 255, A: 255},
			Shadow: ui.Shadow{
				Blur:   8,
				Radius: 4,
			},
		}})).To(Succeed())
		Expect(platform.Present()).To(Succeed())
		center := readRenderedPixel(platform, 40, 40)
		edge := readRenderedPixel(platform, 16, 40)
		Expect(int(center[0])).To(BeNumerically(">", int(edge[0])))
	})

	It("rejects invalid new geometry payloads", func() {
		platform, err := NewPlatform("invalid geometry test", 64, 64)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(platform.Close)

		Expect(platform.Render([]ui.PaintCommand{{
			Type: ui.PaintRoundedRect, Rect: ui.Rect{Width: 10, Height: 10}, RoundedRect: ui.RoundedRect{Radius: 65},
		}})).To(MatchError(ContainSubstring("rounded rectangle radius")))
		Expect(platform.Render([]ui.PaintCommand{{
			Type: ui.PaintGradient, Rect: ui.Rect{Width: 10, Height: 10}, Gradient: ui.Gradient{Direction: ui.GradientDirection(9)},
		}})).To(MatchError(ContainSubstring("unknown gradient direction")))
		Expect(platform.Render([]ui.PaintCommand{{
			Type: ui.PaintShadow, Rect: ui.Rect{Width: 10, Height: 10}, Shadow: ui.Shadow{Blur: 65},
		}})).To(MatchError(ContainSubstring("shadow blur")))
	})
})

var _ = Describe("SDL rounded coverage", func() {
	It("draws odd centers once and reuses bounded scratch across shadow layers", func() {
		p, err := NewPlatform("odd diameter", 48, 48)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(p.Close)
		cmd := ui.PaintCommand{Type: ui.PaintShadow, Rect: ui.Rect{X: 2, Y: 2, Width: 1, Height: 1},
			Shadow: ui.Shadow{Radius: 64}, Color: ui.Color{G: 255, A: 128}}
		Expect(p.Clear(0, 0, 0, 255)).To(Succeed())
		Expect(p.Render([]ui.PaintCommand{cmd})).To(Succeed())
		// 208 of 256 sample points fall inside the inscribed circle.
		Expect(int(readRenderedPixel(p, 2, 2)[1])).To(BeNumerically("~", 104, 1))
		cmd.Rect.Width, cmd.Rect.Height = 15, 15
		Expect(p.Render([]ui.PaintCommand{cmd})).To(Succeed())
		for _, point := range [][2]int32{{9, 9}, {9, 7}, {7, 9}} {
			Expect(int(readRenderedPixel(p, point[0], point[1])[1])).To(BeNumerically("~", 128, 1))
		}
		cmd.Rect.Width, cmd.Rect.Height = 256, 256
		cmd.Shadow.Blur = 2
		Expect(p.Render([]ui.PaintCommand{cmd})).To(Succeed())
		first := &p.rounded.vertices[0]
		cmd.Rect.Width, cmd.Rect.Height = 2048, 2048
		Expect(p.Render([]ui.PaintCommand{cmd})).To(Succeed())
		Expect(&p.rounded.vertices[0]).To(BeIdenticalTo(first))
		Expect(len(p.rounded.vertices)).To(BeNumerically("<", 4096))
	})

	It("samples fractional gradients at pixel centers without changing the SDL viewport clip", func() {
		p, err := NewPlatform("fractional gradient", 48, 48)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(p.Close)
		cmd := ui.PaintCommand{Type: ui.PaintGradient, Rect: ui.Rect{X: 0.49, Width: 1, Height: 10},
			Gradient: ui.Gradient{Direction: ui.GradientToRight, From: ui.Color{A: 255}, To: ui.Color{R: 255, A: 255}}}
		Expect(p.Clear(0, 0, 0, 255)).To(Succeed())
		Expect(p.Render([]ui.PaintCommand{cmd})).To(Succeed())
		Expect(int(readRenderedPixel(p, 0, 4)[0])).To(BeNumerically("~", 3, 1))
		cmd.Type = ui.PaintRoundedRect
		cmd.Rect = ui.Rect{Width: 10, Height: 10}
		cmd.RoundedRect.Radius = 4.25
		cmd.Color = ui.Color{G: 255, A: 255}
		cmd.Clip = &ui.Rect{X: 0.75, Width: 2, Height: 10}
		Expect(p.Render([]ui.PaintCommand{cmd})).To(Succeed())
		Expect(readRenderedPixel(p, 0, 4)[1]).To(Equal(byte(255)))
		Expect(readRenderedPixel(p, 2, 4)[1]).To(BeZero())
	})

	It("shares one edge only when the gradient covers the same cells", func() {
		p, err := NewPlatform("shared edge", 48, 48)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(p.Close)
		base := ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: ui.Rect{Width: 24, Height: 24},
			RoundedRect: ui.RoundedRect{Radius: 12}, Color: ui.Color{R: 255, A: 255}}
		gradient := base
		gradient.Type = ui.PaintGradient
		blue := ui.Color{B: 255, A: 255}
		gradient.Gradient = ui.Gradient{From: blue, To: blue}
		gradient.Clip = &ui.Rect{Width: 30, Height: 30}
		Expect(p.Clear(0, 0, 0, 255)).To(Succeed())
		Expect(p.Render([]ui.PaintCommand{base, gradient})).To(Succeed())
		Expect(readRenderedPixel(p, 8, 0)[0]).To(BeZero())
		gradient.Clip.Width = 8
		Expect(p.Clear(0, 0, 0, 255)).To(Succeed())
		Expect(p.Render([]ui.PaintCommand{base, gradient})).To(Succeed())
		Expect(readRenderedPixel(p, 8, 0)[0]).To(BeNumerically(">", 0))
	})

	It("rejects invalid gradient radii before building the mesh", func() {
		p, err := NewPlatform("invalid radius", 48, 48)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(p.Close)
		cmd := ui.PaintCommand{Type: ui.PaintGradient, Rect: ui.Rect{Width: 10, Height: 10}, RoundedRect: ui.RoundedRect{Radius: 65}}
		Expect(p.Render([]ui.PaintCommand{cmd})).To(MatchError(ContainSubstring("invalid gradient radius")))
		Expect(p.rounded.vertices).To(BeNil())
	})

	It("blends curved edges once and preserves the center and clip", func() {
		p, err := NewPlatform("edge coverage", 48, 48)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(p.Close)
		base := ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 2, Y: 2, Width: 24, Height: 24},
			RoundedRect: ui.RoundedRect{Radius: 12}, Color: ui.Color{R: 255, A: 160}}
		gradient := base
		gradient.Type = ui.PaintGradient
		gradient.Gradient = ui.Gradient{From: ui.Color{B: 255, A: 32}, To: ui.Color{B: 255, A: 255}}
		for _, commands := range [][]ui.PaintCommand{{base}, {base, gradient}} {
			Expect(p.Clear(0, 0, 0, 255)).To(Succeed())
			Expect(p.Render(commands)).To(Succeed())
			for x := range 12 {
				// Count samples independently of the scanline implementation.
				count := 0
				for i := range 16 {
					for j := range 16 {
						dx, dy := 32*(12-x)-2*i-1, 32*12-2*j-1
						if dx*dx+dy*dy <= 384*384 {
							count++
						}
					}
				}
				coverage := float64(count) / 256
				blue := 0.0
				if len(commands) == 2 {
					blue = 32 + 223*0.5/24
				}
				for _, col := range []int32{2 + int32(x), 25 - int32(x)} {
					pixel := readRenderedPixel(p, col, 2)
					Expect(float64(pixel[0])).To(BeNumerically("~", coverage*160*(1-blue/255), 3), "x=%d", col)
					Expect(float64(pixel[2])).To(BeNumerically("~", coverage*blue, 3))
				}
			}
		}
		base.Clip = &ui.Rect{X: 14, Width: 12, Height: 26}
		Expect(p.Clear(0, 0, 0, 255)).To(Succeed())
		Expect(p.Render([]ui.PaintCommand{base})).To(Succeed())
		Expect(readRenderedPixel(p, 13, 14)[0]).To(BeZero())
		Expect(int(readRenderedPixel(p, 14, 14)[0])).To(BeNumerically("~", 160, 1))
	})
})

var _ = Describe("Rounded geometry", func() {
	It("interpolates gradient colors within the rectangle bounds", func() {
		rect := ui.Rect{X: 10, Y: 20, Width: 100, Height: 200}
		gradient := ui.Gradient{
			From:      ui.Color{},
			To:        ui.Color{R: 255, G: 255, B: 255, A: 255},
			Direction: ui.GradientToRight,
		}
		color := gradientColorAt(rect, gradient, sdl.FPoint{X: 60, Y: 20})
		Expect(color.R).To(Equal(float32(0.5)))
		Expect(color.G).To(Equal(float32(0.5)))
		Expect(color.B).To(Equal(float32(0.5)))
		Expect(color.A).To(Equal(float32(0.5)))
	})
})

func readRenderedPixel(platform *Platform, x, y int32) [3]byte {
	surface := sdl.RenderReadPixels(platform.renderer, &sdl.Rect{X: x, Y: y, W: 1, H: 1})
	Expect(surface).NotTo(BeNil())
	defer sdl.DestroySurface(surface)
	converted := sdl.ConvertSurface(surface, sdl.PixelFormatRGBA32)
	Expect(converted).NotTo(BeNil())
	if converted != surface {
		defer sdl.DestroySurface(converted)
	}
	pixels := unsafe.Slice((*byte)(converted.Pixels), int(converted.Pitch))
	return [3]byte{pixels[0], pixels[1], pixels[2]}
}
