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

var _ = Describe("Rounded geometry", func() {
	It("clamps an invalid radius and builds a center fan", func() {
		geometry := newRoundedGeometry(ui.Rect{X: 10, Y: 20, Width: 30, Height: 40}, -1)
		perimeter := geometry.perimeter()
		Expect(perimeter).To(Equal([]sdl.FPoint{
			{X: 10, Y: 20},
			{X: 40, Y: 20},
			{X: 40, Y: 60},
			{X: 10, Y: 60},
		}))

		vertices, indices := geometry.solid(ui.Color{R: 255, A: 255})
		Expect(vertices).To(HaveLen(5))
		Expect(vertices[0].Position).To(Equal(sdl.FPoint{X: 25, Y: 40}))
		Expect(vertices[0].Color).To(Equal(sdl.FColor{R: 1, A: 1}))
		Expect(indices).To(Equal([]int32{0, 1, 2, 0, 2, 3, 0, 3, 4, 0, 4, 1}))
	})

	It("interpolates gradient colors within the rectangle bounds", func() {
		geometry := newRoundedGeometry(ui.Rect{X: 10, Y: 20, Width: 100, Height: 200}, 0)
		gradient := ui.Gradient{
			From:      ui.Color{},
			To:        ui.Color{R: 255, G: 255, B: 255, A: 255},
			Direction: ui.GradientToRight,
		}
		color := geometry.gradientColorAt(gradient, sdl.FPoint{X: 60, Y: 20})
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
