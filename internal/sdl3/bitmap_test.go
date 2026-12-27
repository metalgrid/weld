package sdl3

import (
	"image"
	"math"
	"runtime"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SDL image drawing", func() {
	fixture := func() (*Platform, ui.Image, func()) {
		runtime.LockOSThread()
		p, err := NewPlatformWithOptions(PlatformOptions{Title: "bitmap test", Width: 32, Height: 16, Backend: BackendRenderer, ImageCacheBytes: 16})
		Expect(err).NotTo(HaveOccurred())
		pixels := image.NewRGBA(image.Rect(0, 0, 4, 1))
		copy(pixels.Pix, []byte{0, 255, 0, 255, 128, 0, 0, 128, 0, 0, 255, 255, 0, 255, 0, 255})
		img, err := ui.NewImage(pixels)
		Expect(err).NotTo(HaveOccurred())
		return p, img, func() { defer runtime.UnlockOSThread(); Expect(p.Close()).To(Succeed()) }
	}
	for _, filter := range []ui.ImageFilter{ui.FilterLinear, ui.FilterNearest} {
		It("samples only the selected region over an opaque background", func() {
			p, img, closeFixture := fixture()
			defer closeFixture()
			region, err := img.Region(image.Rect(1, 0, 3, 1))
			Expect(err).NotTo(HaveOccurred())
			for _, w := range []int{8, 13} {
				ctx := ui.NewPaintContext(ui.Point{})
				ctx.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{Width: 32, Height: 16}, Color: ui.Color{G: 64, A: 255}})
				child := ctx.Child(ui.Point{X: 1, Y: 1})
				child.SetClip(ui.Rect{Width: float32(w), Height: 3})
				Expect(child.DrawImage(region, ui.Rect{Width: float32(w), Height: 5}, filter)).To(Succeed())
				ctx.Append(child.Commands())
				ctx.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: ui.Rect{X: 1, Y: 3, Width: 1, Height: 1}, Color: ui.Color{R: 12, A: 255}})
				result, err := p.DrawFrame(ui.Color{A: 255}, ctx.Commands(), true)
				Expect(err).NotTo(HaveOccurred())
				pixel := func(x, y int) [3]byte { c := result.Screenshot.RGBAAt(x, y); return [3]byte{c.R, c.G, c.B} }
				Expect(pixel(1, 3)).To(Equal([3]byte{12, 0, 0}))
				Expect(pixel(1, 4)).To(Equal([3]byte{0, 64, 0}))
				for x := range w {
					t := min(1.0, max(0.0, 2*(float64(x)+0.5)/float64(w)-0.5))
					if filter == ui.FilterNearest {
						if t == 0.5 {
							continue
						}
						t = math.Round(t)
					}
					got := pixel(x+1, 2)
					for i, v := range [3]float64{128 * (1 - t), 64 * (1 - 128.0/255) * (1 - t), 255 * t} {
						Expect(float64(got[i])).To(BeNumerically("~", v, 3), "filter %d width %d column %d channel %d: %v", filter, w, x, i, got)
					}
				}
				Expect(p.bitmaps.bytes).To(Equal(int64(16)))
				Expect(p.bitmaps.uploads).To(Equal(uint64(1)))
			}
		})
	}
	It("keeps nearest sampling identical when a clip cuts off the last column", func() {
		p, img, closeFixture := fixture()
		defer closeFixture()
		region, err := img.Region(image.Rect(1, 0, 3, 1))
		Expect(err).NotTo(HaveOccurred())
		c := ui.PaintCommand{Type: ui.PaintImage, Image: &ui.ImageDraw{Image: region, Filter: ui.FilterNearest}, Rect: ui.Rect{Width: 3, Height: 1}}
		full, err := p.DrawFrame(ui.Color{A: 255}, []ui.PaintCommand{c}, true)
		Expect(err).NotTo(HaveOccurred())
		c.Clip = new(ui.Rect{Width: 2, Height: 1})
		clipped, err := p.DrawFrame(ui.Color{A: 255}, []ui.PaintCommand{c}, true)
		Expect(err).NotTo(HaveOccurred())
		Expect(clipped.Screenshot.RGBAAt(1, 0)).To(Equal(full.Screenshot.RGBAAt(1, 0)))
	})
	It("samples visible pixel centers for fractional destinations and very large scales", func() {
		p, img, closeFixture := fixture()
		defer closeFixture()
		region, err := img.Region(image.Rect(2, 0, 3, 1))
		Expect(err).NotTo(HaveOccurred())
		for _, w := range []float32{0.5, 65536} {
			c := ui.PaintCommand{Type: ui.PaintImage, Image: &ui.ImageDraw{Image: region}, Rect: ui.Rect{X: 0.25, Y: 0.25, Width: w, Height: 0.5}, Clip: new(ui.Rect{X: 0.25, Width: 0.5, Height: 1})}
			frame, err := p.DrawFrame(ui.Color{A: 255}, []ui.PaintCommand{c}, true)
			Expect(err).NotTo(HaveOccurred())
			Expect(frame.Screenshot.RGBAAt(0, 0).B).To(Equal(uint8(255)))
			Expect(frame.Screenshot.RGBAAt(1, 0).B).To(BeZero())
		}
	})
	It("preserves sampling across clipped tiles at a fractional offset", func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		p, err := NewPlatformWithOptions(PlatformOptions{Title: "image tiles", Width: 540, Height: 300, Backend: BackendRenderer})
		Expect(err).NotTo(HaveOccurred())
		defer p.Close()
		pixels := image.NewRGBA(image.Rect(0, 0, 2, 2))
		copy(pixels.Pix, []byte{0, 0, 0, 255, 255, 0, 0, 255, 0, 255, 0, 255, 255, 255, 0, 255})
		img, err := ui.NewImage(pixels)
		Expect(err).NotTo(HaveOccurred())
		c := ui.PaintCommand{Type: ui.PaintImage, Image: &ui.ImageDraw{Image: img}, Rect: ui.Rect{X: -0.75, Y: 0.25, Width: 540, Height: 300}}
		frame, err := p.DrawFrame(ui.Color{A: 255}, []ui.PaintCommand{c}, true)
		Expect(err).NotTo(HaveOccurred())
		for _, y := range []int{0, 128, 255, 256, 299} {
			for _, x := range []int{0, 255, 256, 257, 511, 512, 538} {
				got := frame.Screenshot.RGBAAt(x, y)
				fraction := func(p float64) float64 { return min(1.0, max(0.0, 2*p-0.5)) * 255 }
				Expect(float64(got.R)).To(BeNumerically("~", fraction((float64(x)+1.25)/540), 1))
				Expect(float64(got.G)).To(BeNumerically("~", fraction((float64(y)+0.25)/300), 1))
			}
		}
	})
	It("ignores fully clipped and offscreen images in the texture budget", func() {
		p, _, closeFixture := fixture()
		defer closeFixture()
		huge, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, 8, 8)))
		Expect(err).NotTo(HaveOccurred())
		cmd := ui.PaintCommand{Type: ui.PaintImage, Image: &ui.ImageDraw{Image: huge}, Rect: ui.Rect{Width: 10, Height: 10}}
		hidden := cmd
		hidden.Clip = new(ui.Rect{X: 15, Width: 5, Height: 10})
		cmd.Rect.X = 10000
		Expect(p.Render([]ui.PaintCommand{cmd, hidden})).To(Succeed())
		Expect(p.bitmaps.uploads).To(BeZero())
	})
	It("rejects malformed or over-budget frames before uploading", func() {
		p, img, closeFixture := fixture()
		defer closeFixture()
		cmd := ui.PaintCommand{Type: ui.PaintImage, Rect: ui.Rect{Width: 32, Height: 16}, Image: &ui.ImageDraw{Image: img}}
		invalid := cmd
		invalid.Image = nil
		Expect(p.Render([]ui.PaintCommand{cmd, invalid})).To(HaveOccurred())
		other, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
		Expect(err).NotTo(HaveOccurred())
		invalid.Image = &ui.ImageDraw{Image: other}
		Expect(p.Render([]ui.PaintCommand{cmd, invalid})).To(MatchError(ContainSubstring("budget")))
		Expect(p.bitmaps.bytes).To(BeZero())
		Expect(p.Render([]ui.PaintCommand{cmd, cmd})).To(Succeed())
		Expect(p.bitmaps.bytes).To(Equal(int64(16)))
		Expect(p.Render([]ui.PaintCommand{invalid})).To(Succeed())
		Expect(p.bitmaps.bytes).To(Equal(int64(4)))
	})
})
