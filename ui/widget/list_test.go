package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("List", func() {
	ginkgo.It("selects items and paints rows", func() {
		state := NewListState()
		selected := -1
		list := NewList(ui.ID("list"), []string{"One", "Two"}, state, DefaultStyle(), func(index int) {
			selected = index
		})
		router := ui.Router{}
		Expect(router.Register(list)).To(Succeed())
		_, err := list.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		list.Paint(context)
		Expect(context.Commands()).NotTo(BeEmpty())

		handled, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: list.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		handled, err = router.Route(ui.Event{
			Type:    ui.EventPointerUp,
			Target:  list.ID(),
			Pointer: ui.Point{X: 10, Y: 10},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(selected).To(Equal(0))

		handled, err = router.Route(ui.Event{Type: ui.EventKeyDown, Target: list.ID(), Key: ui.Key("ArrowDown")})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(selected).To(Equal(1))
	})

	ginkgo.It("uses resolved geometry for paint and live row selection without replacing legacy defaults", func() {
		defaults := DefaultStyle()
		defaults.FontSize, defaults.Padding = 10, 1
		state := NewListState()
		var selections []int
		list := NewList("list", []string{"One", "Two", "Three", "Four"}, state, defaults, func(index int) {
			selections = append(selections, index)
		})
		var router ui.Router
		Expect(router.Register(list)).To(Succeed())
		constraints := ui.Constraints{Max: ui.Size{Width: 120, Height: 45}}
		calls := 0
		context := &ui.LayoutContext{Measure: func(_, _ string, fontSize float32) (ui.Size, error) {
			calls++
			return ui.Size{Width: 2 * fontSize, Height: fontSize}, nil
		}}
		Expect(list.Layout(context, constraints)).To(Equal(ui.Size{Width: 22, Height: 45}))
		list.SetInlineStyle("padding: invalid")
		Expect(list.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("invalid inline style")))

		style := defaults
		style.FontPath, style.FontSize, style.Padding = "typed", 12, 2
		style.Margin = ui.Edges{Left: 7, Right: 1, Top: 3, Bottom: 2}
		style.SelectionColor = ui.Color{G: 200, A: 255}
		Expect(list.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 36, Height: 45}))
		Expect(calls).To(Equal(8))

		down := ui.Event{Type: ui.EventPointerDown, Target: list.ID()}
		up := ui.Event{Type: ui.EventPointerUp, Target: list.ID(), Pointer: ui.Point{X: 10, Y: 22}}
		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Route(up)).To(BeTrue())
		Expect(router.Focused()).To(Equal(list.ID()))
		Expect(state.Selected()).To(Equal(1))

		paint := ui.NewPaintContext(ui.Point{})
		list.Paint(paint)
		clip := ui.Rect{X: 7, Y: 3, Width: 28, Height: 40}
		Expect(paint.Commands()).To(Equal([]ui.PaintCommand{
			{Type: ui.PaintRect, Rect: clip, Color: style.BackgroundColor, Clip: &clip},
			{Type: ui.PaintText, Rect: ui.Rect{X: 9, Y: 7, Width: 24, Height: 12}, Text: "One", FontPath: "typed", FontSize: 12, Color: style.TextColor, Clip: &clip},
			{Type: ui.PaintRect, Rect: ui.Rect{X: 9, Y: 21, Width: 24, Height: 16}, Color: style.SelectionColor, Clip: &clip},
			{Type: ui.PaintText, Rect: ui.Rect{X: 9, Y: 23, Width: 24, Height: 12}, Text: "Two", FontPath: "typed", FontSize: 12, Color: style.TextColor, Clip: &clip},
			{Type: ui.PaintText, Rect: ui.Rect{X: 9, Y: 39, Width: 24, Height: 12}, Text: "Three", FontPath: "typed", FontSize: 12, Color: style.TextColor, Clip: &clip},
		}))

		Expect(router.Route(ui.Event{Type: ui.EventMouseWheel, Target: list.ID(), Wheel: ui.Point{Y: -0.5}})).To(BeTrue())
		Expect(state.Offset()).To(Equal(float32(12)))
		Expect(list.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 36, Height: 45}))
		Expect(calls).To(Equal(8))

		style.FontSize, style.Padding = 16, 3
		style.Margin.Left, style.Margin.Top = 12, 6
		Expect(list.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 51, Height: 45}))
		Expect(calls).To(Equal(12))
		Expect(state.Selected()).To(Equal(1))
		Expect(state.Offset()).To(Equal(float32(12)))
		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Route(up)).To(BeFalse())
		up.Pointer = ui.Point{X: 16, Y: 42}
		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Route(up)).To(BeTrue())
		Expect(state.Selected()).To(Equal(2))
		Expect(selections).To(Equal([]int{1, 2}))

		Expect(list.InlineStyle()).To(Equal("padding: invalid"))
		list.SetInlineStyle("")
		Expect(list.Layout(context, constraints)).To(Equal(ui.Size{Width: 22, Height: 45}))
		Expect(calls).To(Equal(16))
		Expect(state.Selected()).To(Equal(2))
	})

	ginkgo.It("rejects invalid resolved styles and missing state", func() {
		style := DefaultStyle()
		list := NewList("list", nil, NewListState(), style, nil)
		style.Padding = -1
		Expect(list.LayoutResolved(nil, ui.Constraints{}, style)).Error().To(MatchError(ContainSubstring("padding must not be negative")))
		missing := NewList("missing", nil, nil, DefaultStyle(), nil)
		Expect(missing.LayoutResolved(nil, ui.Constraints{}, DefaultStyle())).Error().To(MatchError(ContainSubstring("list state is required")))
	})

	ginkgo.It("caches measurements and virtualizes visible rows", func() {
		items := make([]string, 20)
		for i := range items {
			items[i] = "Item"
		}
		state := NewListState()
		style := DefaultStyle()
		style.Padding = 0
		calls := 0
		context := &ui.LayoutContext{Measure: func(text, fontPath string, fontSize float32) (ui.Size, error) {
			calls++
			return ui.Size{Width: 20, Height: 10}, nil
		}}
		list := NewList(ui.ID("list"), items, state, style, nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 25}}
		_, err := list.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(calls).To(Equal(len(items)))
		Expect(len(list.visible)).To(BeNumerically("<", len(items)))

		list.state.ScrollBy(10)
		_, err = list.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(calls).To(Equal(len(items)))
		Expect(list.state.Offset()).To(Equal(float32(10)))
		Expect(len(list.visible)).To(BeNumerically(">", 0))
	})
})
