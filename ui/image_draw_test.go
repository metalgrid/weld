package ui

import (
	"image"
	"math"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("DrawImage", func() {
	var img Image
	var ctx *PaintContext
	BeforeEach(func() {
		var err error
		img, err = NewImage(image.NewRGBA(image.Rect(0, 0, 8, 6)))
		Expect(err).NotTo(HaveOccurred())
		ctx = NewPaintContext(Point{X: 1, Y: 2})
	})
	It("preserves source regions, painter order and the full destination under a clip", func() {
		region, err := img.Region(image.Rect(2, 1, 7, 5))
		Expect(err).NotTo(HaveOccurred())
		ctx.SetClip(Rect{Width: 5, Height: 6})
		dst := Rect{X: -1.5, Y: 3, Width: 12, Height: 4}
		Expect(ctx.DrawImage(img, dst)).To(Succeed())
		ctx.Add(PaintCommand{Type: PaintRect, Rect: dst})
		Expect(ctx.DrawImage(region, dst, FilterNearest)).To(Succeed())
		commands := ctx.Commands()
		Expect(commands).To(HaveLen(3))
		Expect(commands[0].Image).To(Equal(&ImageDraw{Image: img, Filter: FilterLinear}))
		Expect(commands[1].Type).To(Equal(PaintRect))
		Expect(commands[2].Type).To(Equal(PaintImage))
		Expect(commands[2].Image).To(Equal(&ImageDraw{Image: region, Filter: FilterNearest}))
		Expect(commands[2].Rect).To(Equal(Rect{X: -0.5, Y: 5, Width: 12, Height: 4}))
		Expect(commands[2].Clip).To(Equal(&Rect{X: 1, Y: 2, Width: 5, Height: 6}))
	})
	It("rejects invalid images, filters and geometry without recording partial work", func() {
		dst := Rect{Width: 2, Height: 2}
		Expect(ctx.DrawImage(Image{}, dst)).To(HaveOccurred())
		Expect(ctx.DrawImage(img, dst, ImageFilter(255))).To(HaveOccurred())
		Expect(ctx.DrawImage(img, dst, FilterNearest, FilterNearest)).To(HaveOccurred())
		for _, w := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1))} {
			Expect(ctx.DrawImage(img, Rect{Width: w, Height: 1})).To(HaveOccurred())
		}
		far := NewPaintContext(Point{X: math.MaxFloat32})
		Expect(far.DrawImage(img, dst)).To(HaveOccurred())
		Expect(far.Commands()).To(BeEmpty())
		Expect(ctx.Commands()).To(BeEmpty())
	})
})
