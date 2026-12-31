package ui

import (
	"image"
	"math"

	"github.com/metalgrid/weld/internal/imageasset"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Nine-slice images", func() {
	var sheet Image
	var ctx *PaintContext
	BeforeEach(func() {
		var err error
		sheet, err = NewImage(image.NewRGBA(image.Rect(0, 0, 211, 177)))
		Expect(err).NotTo(HaveOccurred())
		ctx = NewPaintContext(Point{X: 3, Y: 7})
	})
	It("keeps all nine cells on the original sheet at the asset density", func() {
		img, err := sheet.Region(image.Rect(0, 59, 211, 118))
		Expect(err).NotTo(HaveOccurred())
		skin, err := NewNineSlice(img, SliceInsets{Left: 44, Top: 29, Right: 44, Bottom: 29}, 2)
		Expect(err).NotTo(HaveOccurred())
		ctx.SetClip(Rect{X: 8, Width: 115, Height: 37})
		Expect(ctx.DrawNineSlice(skin, Rect{X: 1, Y: 1, Width: 140, Height: 42})).To(Succeed())
		commands := ctx.Commands()
		Expect(commands).To(HaveLen(9))
		root, _ := imageasset.Resolve(sheet)
		for _, cmd := range commands {
			Expect(cmd.Type).To(Equal(PaintImage))
			pixels, _ := imageasset.Resolve(cmd.Image.Image)
			Expect(pixels == root).To(BeTrue())
			Expect(cmd.Image.Filter).To(Equal(FilterLinear))
			Expect(cmd.Clip).To(Equal(&Rect{X: 11, Y: 7, Width: 115, Height: 37}))
		}
		_, src := imageasset.Resolve(commands[4].Image.Image)
		Expect(src).To(Equal(image.Rect(44, 88, 167, 89)))
		Expect(commands[4].Rect).To(Equal(Rect{X: 26, Y: 22.5, Width: 96, Height: 13}))
		Expect(commands[8].Rect).To(Equal(Rect{X: 122, Y: 35.5, Width: 22, Height: 14.5}))
	})
	It("clips unequal borders from the inside without changing either sampling rectangle", func() {
		skin, err := NewNineSlice(sheet, SliceInsets{Left: 60, Right: 20, Top: 12, Bottom: 4}, 2)
		Expect(err).NotTo(HaveOccurred())
		Expect(ctx.DrawNineSlice(skin, Rect{Width: 20, Height: 4}, FilterNearest)).To(Succeed())
		c := ctx.Commands()
		Expect(c).To(HaveLen(4))
		Expect(c[0].Rect).To(Equal(Rect{X: 3, Y: 7, Width: 30, Height: 6}))
		Expect(c[0].Bounds()).To(Equal(Rect{X: 3, Y: 7, Width: 15, Height: 3}))
		Expect(c[3].Rect).To(Equal(Rect{X: 13, Y: 9, Width: 10, Height: 2}))
		Expect(c[3].Bounds()).To(Equal(Rect{X: 18, Y: 10, Width: 5, Height: 1}))
		Expect(c[3].Image.Filter).To(Equal(FilterNearest))
	})
	It("moves coverage with replayed commands without mutating the original", func() {
		skin, err := NewNineSlice(sheet, SliceInsets{Left: 44, Right: 44}, 2)
		Expect(err).NotTo(HaveOccurred())
		Expect(ctx.DrawNineSlice(skin, Rect{Width: 20, Height: 16})).To(Succeed())
		original := ctx.Commands()[1]
		replay := NewPaintContext(Point{X: 5.75, Y: 2.25})
		replay.Add(original)
		replay.AddPixelAligned(original)
		Expect(replay.Commands()[0].Bounds()).To(Equal(Rect{X: 18.75, Y: 9.25, Width: 10, Height: 16}))
		Expect(replay.Commands()[1].Bounds()).To(Equal(Rect{X: 19, Y: 9, Width: 10, Height: 16}))
		Expect(original.Bounds()).To(Equal(Rect{X: 13, Y: 7, Width: 10, Height: 16}))
	})
	It("moves a shared rounded mask with a replayed cell without changing its siblings", func() {
		skin, err := NewNineSlice(sheet, SliceInsets{Left: 44, Right: 44}, 2)
		Expect(err).NotTo(HaveOccurred())
		Expect(ctx.DrawNineSlice(skin, Rect{Width: 20, Height: 16})).To(Succeed())
		original := ctx.Commands()
		mask := &imageasset.RoundedMask{Left: 5, Top: 9, Right: 21, Bottom: 21, Radius: 6}
		for i := range original {
			imageasset.TileOf(&original[i]).Mask = mask
		}
		replay := NewPaintContext(Point{X: 5.75, Y: 2.25})
		replay.Add(original[0])
		replay.AddPixelAligned(original[1])
		commands := replay.Commands()
		Expect(imageasset.TileOf(&commands[0]).Mask).To(Equal(&imageasset.RoundedMask{Left: 10.75, Top: 11.25, Right: 26.75, Bottom: 23.25, Radius: 6}))
		Expect(imageasset.TileOf(&commands[1]).Mask).To(Equal(&imageasset.RoundedMask{Left: 11, Top: 11, Right: 27, Bottom: 23, Radius: 6}))
		Expect(mask).To(Equal(&imageasset.RoundedMask{Left: 5, Top: 9, Right: 21, Bottom: 21, Radius: 6}))
	})
	It("supports zero insets and one-axis collapse", func() {
		for _, tc := range []struct {
			in    SliceInsets
			count int
		}{{SliceInsets{}, 1}, {SliceInsets{Left: 20}, 1}, {SliceInsets{Left: 4, Right: 6, Top: 5, Bottom: 2}, 6}} {
			skin, err := NewNineSlice(sheet, tc.in, 1)
			Expect(err).NotTo(HaveOccurred())
			c := NewPaintContext(Point{})
			Expect(c.DrawNineSlice(skin, Rect{Width: 10, Height: 50})).To(Succeed())
			Expect(c.Commands()).To(HaveLen(tc.count))
		}
	})
	It("rejects invalid sources, density, overflow and empty centers", func() {
		_, err := NewNineSlice(Image{}, SliceInsets{}, 1)
		Expect(err).To(HaveOccurred())
		for _, d := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1)), math.SmallestNonzeroFloat32} {
			_, err = NewNineSlice(sheet, SliceInsets{Top: 4}, d)
			Expect(err).To(HaveOccurred())
		}
		for _, in := range []SliceInsets{{Left: -1}, {Right: -1}, {Top: -1}, {Bottom: -1}, {Left: 200, Right: 11}, {Top: 177}, {Left: math.MaxInt, Right: 1}, {Bottom: math.MaxInt, Top: 2}} {
			_, err = NewNineSlice(sheet, in, 2)
			Expect(err).To(HaveOccurred())
		}
	})
	It("leaves prior commands intact on invalid draws", func() {
		skin, err := NewNineSlice(sheet, SliceInsets{Left: 3}, 1)
		Expect(err).NotTo(HaveOccurred())
		dst := Rect{Width: 30, Height: 29}
		ctx.Add(PaintCommand{Type: PaintRect, Rect: dst})
		before := ctx.Commands()
		Expect((*PaintContext)(nil).DrawNineSlice(skin, dst)).To(HaveOccurred())
		Expect(ctx.DrawNineSlice(NineSlice{}, dst)).To(HaveOccurred())
		Expect(ctx.DrawNineSlice(skin, Rect{})).To(HaveOccurred())
		Expect(ctx.DrawNineSlice(skin, Rect{Width: 1, Height: float32(math.Inf(1))})).To(HaveOccurred())
		Expect(ctx.DrawNineSlice(skin, dst, FilterNearest, FilterNearest)).To(HaveOccurred())
		Expect(ctx.DrawNineSlice(skin, dst, ImageFilter(3))).To(HaveOccurred())
		Expect(ctx.Commands()).To(Equal(before))
	})
})
