package ui

import (
	"math"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Frame text input areas", func() {
	It("shares geometry across child contexts without merging paint commands", func() {
		frame := NewPaintContext(Point{X: 10, Y: 20})
		frame.SetClip(Rect{X: 20, Y: 10, Width: 30, Height: 25})
		viewport := frame.Child(Point{X: 15, Y: 5})
		viewport.SetClip(Rect{X: 10, Y: 1, Width: 14, Height: 24})
		content := viewport.Child(Point{X: 4, Y: 3})
		field := TextInputArea{Owner: "field", Bounds: Rect{X: 1, Y: 1, Width: 50, Height: 40}, Cursor: 10.5}
		content.ReportTextInputArea(field)
		want := TextInputArea{Owner: field.Owner, Bounds: Rect{X: 35, Y: 30, Width: 14, Height: 20}, Cursor: 39.5}
		for _, ctx := range []*PaintContext{frame, viewport, frame.Child(Point{}), content} {
			area, ok := ctx.TextInputArea(field.Owner)
			Expect(ok).To(BeTrue())
			Expect(area).To(Equal(want))
		}
		Expect(frame.Commands()).To(BeEmpty())
		Expect(content.Commands()).To(BeEmpty())

		field.Cursor = 0
		content.ReportTextInputArea(field)
		area, _ := frame.TextInputArea(field.Owner)
		Expect(area.Cursor).To(Equal(float32(35)))
		field.Cursor = 50
		content.ReportTextInputArea(field)
		area, _ = frame.TextInputArea(field.Owner)
		Expect(area.Cursor).To(Equal(float32(49)))
	})

	It("drops clipped and invalid reports and never carries an area into the next frame", func() {
		frame := NewPaintContext(Point{})
		field := TextInputArea{Owner: "field", Bounds: Rect{Width: 10, Height: 8}, Cursor: 6}
		other := field
		other.Owner = "other"
		frame.ReportTextInputArea(other)
		frame.ReportTextInputArea(field)
		_, ok := NewPaintContext(Point{}).TextInputArea(field.Owner)
		Expect(ok).To(BeFalse())

		invisible := frame.Child(Point{})
		invisible.SetClip(Rect{X: 10, Width: 10, Height: 10})
		invisible.ReportTextInputArea(field)
		_, ok = frame.TextInputArea(field.Owner)
		Expect(ok).To(BeFalse())
		area, ok := frame.TextInputArea(other.Owner)
		Expect(ok).To(BeTrue())
		Expect(area).To(Equal(other))

		frame.ReportTextInputArea(field)
		field.Cursor = float32(math.NaN())
		frame.ReportTextInputArea(field)
		_, ok = frame.TextInputArea(field.Owner)
		Expect(ok).To(BeFalse())
		other.Owner = ""
		frame.ReportTextInputArea(other)
		_, ok = frame.TextInputArea("")
		Expect(ok).To(BeFalse())
	})
})
