package widget

import (
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("ScrollView drag autoscroll", func() {
	ginkgo.It("lets the outer viewport step only after the inner viewport reaches its limit", func() {
		style := DefaultStyle()
		style.Padding = 0
		doc := &scrollDocument{size: ui.Size{Width: 200, Height: 300}}
		inner := NewScrollView("inner", doc, style)
		outer := NewScrollView("outer", inner, style)
		Expect(newFileThemePaths(`scroll-view {height: 150px;}`, "", "").load(inner)).Error().NotTo(HaveOccurred())
		Expect(outer.Layout(nil, ui.Constraints{Max: ui.Size{Width: 120, Height: 80}})).Error().NotTo(HaveOccurred())
		innerEnd := inner.content.Height - inner.viewport.Height
		outerEnd := outer.content.Height - outer.viewport.Height
		inner.SetOffset(ui.Point{Y: innerEnd - 1})
		outer.SetOffset(ui.Point{Y: outerEnd - 1})
		at := ui.Point{X: 40, Y: 79}
		offer := func() bool {
			child, local := viewport.Hit[ui.Rect, ui.Element](outer, at)
			Expect(child).To(BeIdenticalTo(inner))
			return viewport.AutoScroll[ui.Rect](child, local) || viewport.AutoScroll[ui.Rect](outer, at)
		}

		Expect(offer()).To(BeTrue())
		Expect(inner.Offset().Y).To(Equal(innerEnd))
		Expect(outer.Offset().Y).To(Equal(outerEnd - 1))
		Expect(offer()).To(BeTrue())
		Expect(inner.Offset().Y).To(Equal(innerEnd))
		Expect(outer.Offset().Y).To(Equal(outerEnd))
		Expect(offer()).To(BeFalse())
		Expect(doc.hit).To(BeZero())
	})

	ginkgo.It("uses the current padded port, scrolling toward either corner but not in gutters", func() {
		style := DefaultStyle()
		style.Margin = ui.Edges{Left: 3, Top: 4}
		style.Padding = 5
		style.IndicatorSize = 8
		view := NewScrollView("view", &scrollDocument{size: ui.Size{Width: 220, Height: 240}}, style)
		view.SetAxes(ScrollBoth)
		layout := func(width, height float32) {
			Expect(view.Layout(nil, ui.Constraints{Max: ui.Size{Width: width, Height: height}})).Error().NotTo(HaveOccurred())
		}
		layout(100, 80)
		origin := view.frame.origin()
		right, bottom := origin.X+view.viewport.Width, origin.Y+view.viewport.Height
		start := ui.Point{X: 40, Y: 40}
		view.SetOffset(start)

		for _, at := range [...]ui.Point{
			{X: right, Y: bottom - 1}, // Vertical gutter.
			{X: right - 1, Y: bottom}, // Horizontal gutter.
			{X: origin.X - 1, Y: origin.Y + 1},
			{X: origin.X + 1, Y: origin.Y - 1},
		} {
			Expect(viewport.AutoScroll[ui.Rect](view, at)).To(BeFalse(), "point %v is outside the port", at)
			Expect(view.Offset()).To(Equal(start))
		}
		at := ui.Point{X: right - 1, Y: bottom - 1}
		Expect(viewport.AutoScroll[ui.Rect](view, at)).To(BeTrue())
		Expect(view.Offset()).To(Equal(ui.Point{X: 48, Y: 48}))
		Expect(viewport.AutoScroll[ui.Rect](view, ui.Point{X: origin.X + 1, Y: origin.Y + 1})).To(BeTrue())
		Expect(view.Offset()).To(Equal(start))

		layout(140, 120)
		Expect(viewport.AutoScroll[ui.Rect](view, at)).To(BeFalse(), "the former corner is now in the middle")
		Expect(view.Offset()).To(Equal(start))
	})

	ginkgo.It("keeps opposite edges apart in a small port and ignores disabled axes or empty ports", func() {
		style := DefaultStyle()
		style.Padding = 0
		style.IndicatorSize = 0
		view := NewScrollView("view", &scrollDocument{size: ui.Size{Width: 200, Height: 240}}, style)
		bounds := ui.Constraints{Max: ui.Size{Width: 80, Height: 12}}
		Expect(view.Layout(nil, bounds)).Error().NotTo(HaveOccurred())
		view.SetOffset(ui.Point{Y: 40})
		Expect(viewport.AutoScroll[ui.Rect](view, ui.Point{X: 79, Y: 6})).To(BeFalse())
		Expect(view.Offset()).To(Equal(ui.Point{Y: 40}))
		Expect(viewport.AutoScroll[ui.Rect](view, ui.Point{X: 79, Y: 11})).To(BeTrue())
		Expect(view.Offset()).To(Equal(ui.Point{Y: 43}))
		view.SetAxes(0)
		Expect(viewport.AutoScroll[ui.Rect](view, ui.Point{X: 79, Y: 11})).To(BeFalse())
		Expect(view.Offset()).To(BeZero())

		view.SetAxes(ScrollVertical)
		bounds.Max.Width = 0
		Expect(view.Layout(nil, bounds)).Error().NotTo(HaveOccurred())
		Expect(viewport.AutoScroll[ui.Rect](view, ui.Point{Y: 11})).To(BeFalse())
		Expect(view.Offset()).To(BeZero())
	})

	ginkgo.It("treats a missing or incompatible viewport hook as a no-op", func() {
		var slot viewport.Slot[ui.Rect]
		Expect(viewport.AutoScroll[ui.Rect](struct{}{}, ui.Point{})).To(BeFalse())
		Expect(viewport.AutoScroll[ui.Rect](&slot, ui.Point{})).To(BeFalse())
		viewport.BindAutoScroll(&slot, func(p ui.Point) bool { return p.X == 1 })
		Expect(viewport.AutoScroll[ui.Rect](&slot, ui.Size{})).To(BeFalse())
		Expect(viewport.AutoScroll[ui.Rect](&slot, ui.Point{X: 1})).To(BeTrue())
		viewport.BindAutoScroll[ui.Rect, ui.Point](&slot, nil)
		Expect(viewport.AutoScroll[ui.Rect](&slot, ui.Point{X: 1})).To(BeFalse())
	})
})
