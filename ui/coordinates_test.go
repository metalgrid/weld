package ui

import (
	"image"
	"math"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Coordinates", func() {
	DescribeTable("rejects unusable viewports",
		func(logical Size, physical image.Point, reason string) {
			_, err := NewCoordinates(logical, physical)
			Expect(err).To(MatchError(ContainSubstring(reason)))
		},
		Entry("zero logical width", Size{Height: 8}, image.Pt(10, 10), "logical viewport"),
		Entry("negative logical height", Size{Width: 8, Height: -1}, image.Pt(10, 10), "logical viewport"),
		Entry("NaN logical width", Size{Width: float32(math.NaN()), Height: 8}, image.Pt(10, 10), "logical viewport"),
		Entry("infinite logical height", Size{Width: 8, Height: float32(math.Inf(1))}, image.Pt(10, 10), "logical viewport"),
		Entry("zero physical height", Size{Width: 8, Height: 8}, image.Pt(10, 0), "physical viewport"),
		Entry("negative physical width", Size{Width: 8, Height: 8}, image.Pt(-1, 10), "physical viewport"),
	)

	DescribeTable("maps points and rounds clip coverage per axis",
		func(physical image.Point, pixelPoint Point, clip image.Rectangle) {
			c, err := NewCoordinates(Size{Width: 100, Height: 100}, physical)
			Expect(err).NotTo(HaveOccurred())

			logicalPoint := Point{X: -3.5, Y: 101.25}
			mappedPixel, ok := c.ToPhysical(logicalPoint)
			Expect(ok).To(BeTrue())
			Expect(mappedPixel).To(Equal(pixelPoint))
			logical, ok := c.ToLogical(pixelPoint)
			Expect(ok).To(BeTrue())
			Expect(logical).To(Equal(logicalPoint))
			Expect(c.PixelClip(Rect{X: 1.25, Y: 2.5, Width: 2.5, Height: 2})).To(Equal(clip))
		},
		Entry("1×", image.Pt(100, 100), Point{X: -3.5, Y: 101.25}, image.Rect(1, 2, 4, 5)),
		Entry("1.25×", image.Pt(125, 125), Point{X: -4.375, Y: 126.5625}, image.Rect(1, 3, 5, 6)),
		Entry("1.5×", image.Pt(150, 150), Point{X: -5.25, Y: 151.875}, image.Rect(1, 3, 6, 7)),
		Entry("2×", image.Pt(200, 200), Point{X: -7, Y: 202.5}, image.Rect(2, 5, 8, 9)),
		Entry("1.25× by 2×", image.Pt(125, 200), Point{X: -4.375, Y: 202.5}, image.Rect(1, 5, 5, 9)),
	)

	It("round-trips non-binary scales to Point precision", func() {
		c, err := NewCoordinates(Size{Width: 97, Height: 91}, image.Pt(141, 107))
		Expect(err).NotTo(HaveOccurred())
		logical := Point{X: 41.234, Y: 71.789}
		pixel := Point{X: 33.415, Y: 66.187}
		mappedPixel, ok := c.ToPhysical(logical)
		Expect(ok).To(BeTrue())
		backToLogical, ok := c.ToLogical(mappedPixel)
		Expect(ok).To(BeTrue())
		mappedLogical, ok := c.ToLogical(pixel)
		Expect(ok).To(BeTrue())
		backToPhysical, ok := c.ToPhysical(mappedLogical)
		Expect(ok).To(BeTrue())
		Expect(backToLogical.X).To(BeNumerically("~", logical.X, 0.00001))
		Expect(backToLogical.Y).To(BeNumerically("~", logical.Y, 0.00001))
		Expect(backToPhysical.X).To(BeNumerically("~", pixel.X, 0.00001))
		Expect(backToPhysical.Y).To(BeNumerically("~", pixel.Y, 0.00001))
	})

	It("distinguishes a valid origin from a zero transform", func() {
		c, err := NewCoordinates(Size{Width: 10, Height: 10}, image.Pt(20, 5))
		Expect(err).NotTo(HaveOccurred())
		physical, ok := c.ToPhysical(Point{})
		Expect(ok).To(BeTrue())
		Expect(physical).To(BeZero())
		logical, ok := c.ToLogical(Point{})
		Expect(ok).To(BeTrue())
		Expect(logical).To(BeZero())

		var zero Coordinates
		physical, ok = zero.ToPhysical(Point{})
		Expect(ok).To(BeFalse())
		Expect(physical).To(BeZero())
		logical, ok = zero.ToLogical(Point{})
		Expect(ok).To(BeFalse())
		Expect(logical).To(BeZero())
	})

	DescribeTable("returns a zero point and false for unusable coordinates",
		func(input Point) {
			c, err := NewCoordinates(Size{Width: 10, Height: 10}, image.Pt(20, 5))
			Expect(err).NotTo(HaveOccurred())
			physical, ok := c.ToPhysical(input)
			Expect(ok).To(BeFalse())
			Expect(physical).To(BeZero())
			logical, ok := c.ToLogical(input)
			Expect(ok).To(BeFalse())
			Expect(logical).To(BeZero())
		},
		Entry("NaN on X", Point{X: float32(math.NaN()), Y: 1}),
		Entry("infinity on Y", Point{X: 1, Y: float32(math.Inf(-1))}),
		Entry("finite input that overflows at 2×", Point{X: math.MaxFloat32, Y: -math.MaxFloat32}),
	)

	DescribeTable("clips against the logical viewport before rounding",
		func(rect Rect, want image.Rectangle) {
			c, err := NewCoordinates(Size{Width: 8, Height: 8}, image.Pt(10, 12))
			Expect(err).NotTo(HaveOccurred())
			Expect(c.PixelClip(rect)).To(Equal(want))
		},
		Entry("crosses top and left", Rect{X: -2, Y: -1, Width: 3, Height: 3}, image.Rect(0, 0, 2, 3)),
		Entry("crosses right and bottom", Rect{X: 7.5, Y: 7.5, Width: 3, Height: 3}, image.Rect(9, 11, 10, 12)),
		Entry("encloses the viewport", Rect{X: -1, Y: -1, Width: 20, Height: 20}, image.Rect(0, 0, 10, 12)),
		Entry("entirely left", Rect{X: -2, Width: 1, Height: 1}, image.Rectangle{}),
		Entry("entirely below", Rect{Y: 9, Width: 1, Height: 1}, image.Rectangle{}),
		Entry("touches the right edge", Rect{X: 8, Width: 1, Height: 1}, image.Rectangle{}),
		Entry("zero width at a fractional edge", Rect{X: 1, Height: 2}, image.Rectangle{}),
		Entry("zero height at a fractional edge", Rect{Y: 1, Width: 2}, image.Rectangle{}),
		Entry("negative width", Rect{X: 1, Width: -0.125, Height: 2}, image.Rectangle{}),
		Entry("negative height", Rect{Y: 1, Width: 2, Height: -0.125}, image.Rectangle{}),
		Entry("NaN origin", Rect{X: float32(math.NaN()), Width: 2, Height: 2}, image.Rectangle{}),
		Entry("infinite width", Rect{Width: float32(math.Inf(1)), Height: 2}, image.Rectangle{}),
	)

	It("keeps the same rounded logical edges as Rect.Contains", func() {
		c, err := NewCoordinates(Size{Width: 8, Height: 8}, image.Pt(8, 8))
		Expect(err).NotTo(HaveOccurred())
		r := Rect{X: 0.4, Width: 0.6, Height: 1}
		Expect(r.Contains(Point{X: 1})).To(BeFalse())
		Expect(c.PixelClip(r)).To(Equal(image.Rect(0, 0, 1, 1)))
	})

	DescribeTable("clamps oversized finite rectangles to exact integer viewport bounds",
		func(height int) {
			c, err := NewCoordinates(Size{Width: math.MaxFloat32, Height: 0.7}, image.Pt(8, height))
			Expect(err).NotTo(HaveOccurred())
			// The unclipped logical right edge overflows.
			r := Rect{X: math.MaxFloat32 / 2, Width: math.MaxFloat32, Height: 8}
			Expect(c.PixelClip(r)).To(Equal(image.Rect(4, 0, 8, height)))
		},
		Entry("maximum int", math.MaxInt),
		Entry("a near-maximum int that may round as float64", math.MaxInt-131064),
	)

	It("rounds only the final logical intersection of nested clips", func() {
		c, err := NewCoordinates(Size{Width: 8, Height: 8}, image.Pt(12, 12))
		Expect(err).NotTo(HaveOccurred())
		parent := NewPaintContext(Point{})
		parent.SetClip(Rect{X: 0.25, Y: 0.25, Width: 3, Height: 3})

		overlap := parent.Child(Point{X: 2, Y: 1})
		overlap.SetClip(Rect{Width: 2, Height: 1})
		overlap.Add(PaintCommand{Type: PaintRect, Rect: Rect{Width: 2, Height: 1}})
		Expect(c.PixelClip(*overlap.Commands()[0].Clip)).To(Equal(image.Rect(3, 1, 5, 3)))

		disjoint := parent.Child(Point{X: 3.3125, Y: 1})
		disjoint.SetClip(Rect{Width: 2, Height: 1})
		disjoint.Add(PaintCommand{Type: PaintRect, Rect: Rect{Width: 2, Height: 1}})
		Expect(c.PixelClip(*disjoint.Commands()[0].Clip)).To(BeZero())
	})

	It("allows adjacent fractional clips to share a pixel but not a logical hit", func() {
		c, err := NewCoordinates(Size{Width: 8, Height: 8}, image.Pt(10, 12))
		Expect(err).NotTo(HaveOccurred())
		left := Rect{X: 3, Y: 1, Width: 2, Height: 2}
		right := Rect{X: 5, Y: 1, Width: 3, Height: 2}
		Expect(c.PixelClip(left).Intersect(c.PixelClip(right))).To(Equal(image.Rect(6, 1, 7, 5)))

		sharedPixel, ok := c.ToLogical(Point{X: 6, Y: 2})
		Expect(ok).To(BeTrue())
		Expect(left.Contains(sharedPixel)).To(BeTrue())
		Expect(right.Contains(sharedPixel)).To(BeFalse())
		sharedEdge, ok := c.ToLogical(Point{X: 6.25, Y: 2})
		Expect(ok).To(BeTrue())
		Expect(left.Contains(sharedEdge)).To(BeFalse())
		Expect(right.Contains(sharedEdge)).To(BeTrue())
		outerEdge, ok := c.ToLogical(Point{X: 10, Y: 2})
		Expect(ok).To(BeTrue())
		Expect(right.Contains(outerEdge)).To(BeFalse())
	})
})
