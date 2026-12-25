package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Button", func() {
	ginkgo.It("focuses and activates through the router", func() {
		clicks := 0
		button := NewButton(ui.ID("button"), "Save", DefaultStyle(), func() { clicks++ })
		router := ui.Router{}
		Expect(router.Register(button)).To(Succeed())

		handled, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: button.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(router.Focused()).To(Equal(button.ID()))

		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: button.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(clicks).To(Equal(1))
	})

	ginkgo.It("paints a background and text", func() {
		button := NewButton(ui.ID("button"), "Save", DefaultStyle(), nil)
		_, err := button.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		button.Paint(context)
		Expect(context.Commands()).To(HaveLen(2))
	})

	ginkgo.It("applies margin around the button", func() {
		style := DefaultStyle()
		style.Margin = ui.Edges{Left: 5, Top: 7}
		button := NewButton(ui.ID("button"), "Save", style, nil)
		_, err := button.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		button.Paint(context)
		commands := context.Commands()
		Expect(commands[0].Rect.X).To(Equal(float32(5)))
		Expect(commands[0].Rect.Y).To(Equal(float32(7)))
	})
})
