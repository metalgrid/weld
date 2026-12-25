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
