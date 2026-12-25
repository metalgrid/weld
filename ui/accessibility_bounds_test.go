package ui

import (
	"math"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Frame accessibility bounds", func() {
	It("allocates nothing to report bounds when collection is off", func() {
		frame := NewPaintContext(Point{})
		child := frame.Child(Point{X: 1})
		box := Rect{Width: 10, Height: 20}
		Expect(testing.AllocsPerRun(100, func() {
			child.ReportAccessibilityBounds("custom", box)
		})).To(BeZero())
		Expect(frame.accessibilityBounds).To(BeNil())
		Expect(child.accessibilityBounds).To(BeNil())
		_, ok := frame.AccessibilityBounds("custom")
		Expect(ok).To(BeFalse())
	})

	It("shares geometry without commands through nested fractional origins and clips", func() {
		frame := NewPaintContext(Point{X: 10, Y: 20})
		frame.SetClip(Rect{X: 20, Y: 10, Width: 30, Height: 25})
		frame.EnableAccessibilityBounds()
		viewport := frame.Child(Point{X: 15, Y: 5})
		viewport.SetClip(Rect{X: 10.25, Y: 1, Width: 14.5, Height: 24})
		content := viewport.Child(Point{X: 4, Y: 3})
		content.ReportAccessibilityBounds("custom", Rect{X: 1, Y: 1, Width: 50, Height: 40})
		want := Rect{X: 35.25, Y: 30, Width: 14.5, Height: 20}
		for _, ctx := range []*PaintContext{frame, viewport, frame.Child(Point{}), content} {
			box, ok := ctx.AccessibilityBounds("custom")
			Expect(ok).To(BeTrue())
			Expect(box).To(Equal(want))
			Expect(ctx.Commands()).To(BeEmpty())
		}

		next := NewPaintContext(Point{})
		next.EnableAccessibilityBounds()
		_, ok := next.AccessibilityBounds("custom")
		Expect(ok).To(BeFalse())
	})

	DescribeTable("removes a previous report for unusable bounds", func(origin Point, box Rect) {
		frame := NewPaintContext(Point{})
		frame.EnableAccessibilityBounds()
		frame.ReportAccessibilityBounds("custom", Rect{Width: 2, Height: 2})
		frame.Child(origin).ReportAccessibilityBounds("custom", box)
		_, ok := frame.AccessibilityBounds("custom")
		Expect(ok).To(BeFalse())
	},
		Entry("negative width", Point{}, Rect{Width: -1, Height: 2}),
		Entry("zero height", Point{}, Rect{Width: 2}),
		Entry("NaN coordinate", Point{}, Rect{X: float32(math.NaN()), Width: 2, Height: 2}),
		Entry("infinite extent", Point{}, Rect{Width: 2, Height: float32(math.Inf(1))}),
		Entry("overflowed edge", Point{}, Rect{X: math.MaxFloat32, Width: math.MaxFloat32, Height: 2}),
		Entry("overflowed translation", Point{X: math.MaxFloat32}, Rect{X: math.MaxFloat32, Width: 2, Height: 2}),
	)

	DescribeTable("rejects invisible reports without affecting other owners", func(clip Rect) {
		frame := NewPaintContext(Point{})
		frame.EnableAccessibilityBounds()
		frame.SetClip(Rect{Width: 20, Height: 20})
		box := Rect{Width: 5, Height: 5}
		frame.ReportAccessibilityBounds("other", box)
		frame.ReportAccessibilityBounds("custom", box)
		clipped := frame.Child(Point{})
		clipped.SetClip(clip)
		clipped.Child(Point{}).ReportAccessibilityBounds("custom", box)
		frame.ReportAccessibilityBounds("", box)
		_, ok := frame.AccessibilityBounds("custom")
		Expect(ok).To(BeFalse())
		_, ok = frame.AccessibilityBounds("")
		Expect(ok).To(BeFalse())
		got, ok := frame.AccessibilityBounds("other")
		Expect(ok).To(BeTrue())
		Expect(got).To(Equal(box))
	},
		Entry("edge-touching clip", Rect{X: 5, Width: 10, Height: 10}),
		Entry("empty clip", Rect{Width: 10}),
		Entry("NaN clip", Rect{Width: float32(math.NaN()), Height: 10}),
		Entry("infinite clip masked by intersection", Rect{Width: float32(math.Inf(1)), Height: 10}),
	)
})
