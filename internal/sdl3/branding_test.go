package sdl3

import (
	"image"
	"image/color"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("native branding images", func() {
	It("copies only the cropped region into SDL-owned, straight RGBA pixels", withSDLSession(func(_ *Session) {
		rgba := image.NewRGBA(image.Rect(0, 0, 4, 4))
		rgba.SetRGBA(0, 1, color.RGBA{R: 255, A: 255})
		rgba.SetRGBA(1, 1, color.RGBA{R: 64, G: 32, B: 128, A: 128})
		rgba.SetRGBA(1, 2, color.RGBA{R: 17, G: 37, B: 53, A: 255})
		rgba.SetRGBA(2, 2, color.RGBA{B: 1, A: 2})
		img, err := ui.NewImage(rgba)
		Expect(err).NotTo(HaveOccurred())
		region, err := img.Region(image.Rect(1, 1, 3, 3))
		Expect(err).NotTo(HaveOccurred())

		surface := newBrandingSurface(region)
		Expect(surface).NotTo(BeNil())
		defer sdl.DestroySurface(surface)
		Expect(surface.Format).To(Equal(sdl.PixelFormatRGBA32))
		Expect(surface.Flags & sdl.SurfacePreallocated).To(BeZero())
		Expect(image.Pt(int(surface.W), int(surface.H))).To(Equal(image.Pt(2, 2)))
		Expect(brandingTestRow(surface, 0)).To(Equal([]byte{128, 64, 255, 128, 0, 0, 0, 0}))
		Expect(brandingTestRow(surface, 1)).To(Equal([]byte{17, 37, 53, 255, 0, 0, 128, 2}))
	}))

	DescribeTable("attaches a 2× cursor image that survives releasing the temporary SDL reference",
		func(provideDouble bool, want []byte) {
			withSDLSession(func(_ *Session) {
				rgba := image.NewRGBA(image.Rect(0, 0, 2, 1))
				rgba.SetRGBA(0, 0, color.RGBA{R: 64, A: 128})
				rgba.SetRGBA(1, 0, color.RGBA{B: 255, A: 255})
				base, err := ui.NewImage(rgba)
				Expect(err).NotTo(HaveOccurred())
				var double ui.Image
				if provideDouble {
					rgba := image.NewRGBA(image.Rect(0, 0, 5, 3))
					rgba.SetRGBA(1, 1, color.RGBA{G: 255, A: 255})
					double, err = ui.NewImage(rgba)
					Expect(err).NotTo(HaveOccurred())
					double, err = double.Region(image.Rect(1, 1, 5, 3))
					Expect(err).NotTo(HaveOccurred())
				}

				surface := newCursorSurface(base, double)
				Expect(surface).NotTo(BeNil())
				defer sdl.DestroySurface(surface)
				images := sdl.GetSurfaceImages(surface)
				Expect(images).To(HaveLen(2))
				Expect(images[0]).To(BeIdenticalTo(surface))
				alternate := images[1]
				Expect(alternate.Refcount).To(Equal(int32(1)))
				Expect(image.Pt(int(alternate.W), int(alternate.H))).To(Equal(image.Pt(4, 2)))
				Expect(brandingTestRow(alternate, 0)).To(Equal(want))
			})()
		},
		Entry("app-supplied crop", true, []byte{0, 255, 0, 255, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}),
		Entry("generated from the base", false, []byte{128, 0, 0, 128, 128, 0, 0, 128, 0, 0, 255, 255, 0, 0, 255, 255}),
	)

	It("creates a color cursor and falls back when dummy video refuses the icon", withSDLSession(func(_ *Session) {
		Expect(sdl.GetCurrentVideoDriver()).To(Equal("dummy"))
		window := sdl.CreateWindow("branding", 32, 32, sdl.WindowHidden)
		Expect(window).NotTo(BeNil(), "%s", sdl.GetError())
		defer sdl.DestroyWindow(window)
		img, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, 2, 2)))
		Expect(err).NotTo(HaveOccurred())

		sdl.ClearError()
		Expect(windowIcon(window, img)).To(BeFalse())
		Expect(sdl.GetError()).To(ContainSubstring("not supported"))
		cursor := colorCursor(img, ui.Image{}, image.Pt(1, 1))
		Expect(cursor).NotTo(BeNil(), "%s", sdl.GetError())
		defer sdl.DestroyCursor(cursor)

		oversized, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, 1025, 1)))
		Expect(err).NotTo(HaveOccurred())
		sdl.ClearError()
		Expect(windowIcon(window, oversized)).To(BeFalse())
		Expect(sdl.GetError()).To(BeEmpty())
		Expect(windowIcon(window, ui.Image{})).To(BeFalse())
		Expect(windowIcon(nil, img)).To(BeFalse())
		Expect(colorCursor(ui.Image{}, ui.Image{}, image.Point{})).To(BeNil())
		Expect(colorCursor(img, ui.Image{}, image.Pt(2, 1))).To(BeNil())
	}))
})

func brandingTestRow(surface *sdl.Surface, y int) []byte {
	return unsafe.Slice((*byte)(unsafe.Add(surface.Pixels, y*int(surface.Pitch))), 4*int(surface.W))
}
