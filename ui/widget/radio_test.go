package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("RadioGroup", func() {
	ginkgo.It("selects an option and paints the group", func() {
		state := NewRadioGroupState()
		var selected ui.ID
		group := NewRadioGroup(ui.ID("group"), []RadioOption{
			{ID: ui.ID("one"), Label: "One"},
			{ID: ui.ID("two"), Label: "Two"},
		}, state, DefaultStyle(), func(id ui.ID) { selected = id })
		router := ui.Router{}
		Expect(router.Register(group)).To(Succeed())
		_, err := group.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		group.Paint(context)
		Expect(context.Commands()).NotTo(BeEmpty())

		origin := group.style.contentOrigin()
		point := func(index int) ui.Point {
			row := group.rowRects[index]
			return ui.Point{X: origin.X + row.X + row.Width/2, Y: origin.Y + row.Y + row.Height/2}
		}
		down := ui.Event{Type: ui.EventPointerDown, Target: group.ID(), Pointer: point(0)}
		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: group.ID(), Pointer: point(1)})).To(BeFalse())
		Expect(selected).To(BeEmpty())
		Expect(state.Selected()).To(BeEmpty())

		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: group.ID(), Pointer: point(0)})).To(BeTrue())
		Expect(selected).To(Equal(ui.ID("one")))
		Expect(state.Selected()).To(Equal(ui.ID("one")))
	})
})
