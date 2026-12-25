package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Shadow layout bounds", func() {
	ginkgo.It("reserves outward shadow bounds and emits the expanded clip", func() {
		style := DefaultStyle()
		style.Padding = 0
		style.Shadow = &ui.Shadow{
			Offset: ui.Point{X: 3, Y: -2},
			Blur:   4,
			Spread: 1,
		}
		context := &ui.LayoutContext{Measure: func(string, string, float32) (ui.Size, error) {
			return ui.Size{Width: 20, Height: 10}, nil
		}}
		button := NewButton(ui.ID("save"), "Save", style, nil)

		size, err := button.Layout(context, ui.Constraints{Max: ui.Size{Width: 500, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(ui.Size{Width: 30, Height: 20}))

		paint := ui.NewPaintContext(ui.Point{})
		button.Paint(paint)
		commands := paint.Commands()
		Expect(commands).To(HaveLen(3))
		Expect(commands[0].Type).To(Equal(ui.PaintShadow))
		Expect(commands[0].Rect).To(Equal(ui.Rect{X: 2, Y: 7, Width: 20, Height: 10}))
		Expect(commands[0].Bounds()).To(Equal(ui.Rect{Width: 30, Height: 20}))
		Expect(commands[0].Clip).NotTo(BeNil())
		Expect(*commands[0].Clip).To(Equal(ui.Rect{Width: 30, Height: 20}))
	})

	ginkgo.It("retains margin-only layout behavior without a shadow", func() {
		style := DefaultStyle()
		style.Padding = 0
		style.Margin = ui.Edges{Left: 2, Top: 3, Right: 4, Bottom: 5}
		context := &ui.LayoutContext{Measure: func(string, string, float32) (ui.Size, error) {
			return ui.Size{Width: 20, Height: 10}, nil
		}}
		button := NewButton(ui.ID("save"), "Save", style, nil)

		size, err := button.Layout(context, ui.Constraints{Max: ui.Size{Width: 500, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(ui.Size{Width: 26, Height: 18}))

		paint := ui.NewPaintContext(ui.Point{})
		button.Paint(paint)
		commands := paint.Commands()
		Expect(commands).To(HaveLen(2))
		Expect(commands[0].Type).To(Equal(ui.PaintRect))
		Expect(commands[0].Rect).To(Equal(ui.Rect{X: 2, Y: 3, Width: 20, Height: 10}))
		Expect(commands[0].Clip).NotTo(BeNil())
		Expect(*commands[0].Clip).To(Equal(ui.Rect{X: 2, Y: 3, Width: 20, Height: 10}))
	})
})
