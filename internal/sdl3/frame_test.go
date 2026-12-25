package sdl3

import (
	"image"
	"image/color"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SDL frames", func() {
	var platform *Platform
	clear := ui.Color{R: 10, G: 20, B: 30, A: 255}

	BeforeEach(func() {
		var err error
		platform, err = NewPlatform("frame test", 32, 24)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(platform.Close)
		Expect(sdl.GetCurrentVideoDriver()).To(Equal("dummy"))
	})

	It("captures the ordered paint over the clear color before presenting", func() {
		commands := []ui.PaintCommand{
			{Type: ui.PaintRect, Rect: ui.Rect{X: 2, Y: 2, Width: 12, Height: 12}, Color: ui.Color{R: 255, A: 255}},
			{Type: ui.PaintRect, Rect: ui.Rect{X: 8, Y: 8, Width: 12, Height: 12}, Color: ui.Color{G: 255, A: 255}},
		}
		result, err := platform.DrawFrame(clear, commands, true)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Presented).To(BeTrue())
		Expect(result.Screenshot).NotTo(BeNil())
		Expect(result.Screenshot.Bounds()).To(Equal(image.Rect(0, 0, 32, 24)))
		Expect(result.Screenshot.RGBAAt(0, 0)).To(Equal(color.RGBA{R: 10, G: 20, B: 30, A: 255}))
		Expect(result.Screenshot.RGBAAt(3, 3)).To(Equal(color.RGBA{R: 255, A: 255}))
		Expect(result.Screenshot.RGBAAt(10, 10)).To(Equal(color.RGBA{G: 255, A: 255}))

		_, err = platform.DrawFrame(clear, nil, false)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Screenshot.RGBAAt(10, 10)).To(Equal(color.RGBA{G: 255, A: 255}))
	})

	DescribeTable("composites rectangle alpha over an opaque frame without drawing outside the clip",
		func(alpha uint8, initialMode sdl.BlendMode, want color.RGBA) {
			if initialMode != sdl.BlendModeNone {
				Expect(sdl.SetRenderDrawBlendMode(platform.renderer, initialMode)).To(BeTrue())
			}
			var mode sdl.BlendMode
			Expect(sdl.GetRenderDrawBlendMode(platform.renderer, &mode)).To(BeTrue())
			Expect(mode).To(Equal(initialMode))

			result, err := platform.DrawFrame(ui.Color{B: 255, A: 255}, []ui.PaintCommand{{
				Type:  ui.PaintRect,
				Rect:  ui.Rect{X: 2, Y: 2, Width: 12, Height: 12},
				Color: ui.Color{R: 255, A: alpha},
				Clip:  new(ui.Rect{X: 6, Y: 6, Width: 4, Height: 4}),
			}}, true)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Presented).To(BeTrue())
			Expect(result.Screenshot).NotTo(BeNil())
			inside := result.Screenshot.RGBAAt(7, 7)
			if alpha == 0 || alpha == 255 {
				Expect(inside).To(Equal(want))
			} else {
				// SDL render drivers can round the blended RGB channels differently.
				Expect(inside.R).To(BeNumerically("~", want.R, 1), "pixel: %v", inside)
				Expect(inside.B).To(BeNumerically("~", want.B, 1), "pixel: %v", inside)
				Expect(inside.G).To(Equal(want.G))
				Expect(inside.A).To(Equal(want.A))
			}
			Expect(result.Screenshot.RGBAAt(3, 3)).To(Equal(color.RGBA{B: 255, A: 255}))
			Expect(sdl.GetRenderDrawBlendMode(platform.renderer, &mode)).To(BeTrue())
			Expect(mode).To(Equal(initialMode))
		},
		Entry("fully transparent", uint8(0), sdl.BlendMode(sdl.BlendModeNone), color.RGBA{B: 255, A: 255}),
		Entry("translucent", uint8(128), sdl.BlendMode(sdl.BlendModeNone), color.RGBA{R: 128, B: 127, A: 255}),
		Entry("opaque", uint8(255), sdl.BlendMode(sdl.BlendModeNone), color.RGBA{R: 255, A: 255}),
		Entry("translucent with a caller blend mode", uint8(128), sdl.BlendMode(sdl.BlendModeAdd), color.RGBA{R: 128, B: 127, A: 255}),
	)

	It("presents without reading pixels unless capture was requested", func() {
		// An empty viewport leaves nothing for SDL to read, but can still present.
		Expect(sdl.SetRenderViewport(platform.renderer, &sdl.Rect{})).To(BeTrue())
		result, err := platform.DrawFrame(clear, nil, true)
		Expect(err).To(MatchError(ContainSubstring("sdl3: read pixels")))
		Expect(result).To(Equal(FrameResult{}))

		result, err = platform.DrawFrame(clear, nil, false)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).To(Equal(FrameResult{Presented: true}))
	})

	It("returns a paint error instead of capturing or presenting an incomplete frame", func() {
		result, err := platform.DrawFrame(clear, []ui.PaintCommand{{Type: 255}}, true)
		Expect(err).To(MatchError(ContainSubstring("sdl3: unknown paint command")))
		Expect(result).To(Equal(FrameResult{}))
	})

	It("returns a presentation error instead of handing out a screenshot", func() {
		// SDL can draw and read back a texture, but cannot present it to the window.
		target := sdl.CreateTexture(platform.renderer, sdl.PixelFormatRGBA32, sdl.TextureAccessTarget, 32, 24)
		Expect(target).NotTo(BeNil(), sdl.GetError())
		DeferCleanup(sdl.DestroyTexture, target)
		Expect(sdl.SetRenderTarget(platform.renderer, target)).To(BeTrue())
		DeferCleanup(func() {
			Expect(sdl.SetRenderTarget(platform.renderer, nil)).To(BeTrue())
		})

		result, err := platform.DrawFrame(clear, nil, true)
		Expect(err).To(MatchError(ContainSubstring("sdl3: present renderer")))
		Expect(result).To(Equal(FrameResult{}))
	})
})
