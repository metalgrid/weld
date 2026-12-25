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

	ginkgo.DescribeTable("drops a late release but accepts a fresh nested gesture",
		func(newControl func(func()) ui.Element) {
			activations := 0
			control := newControl(func() { activations++ })
			panel := ui.NewColumn("panel", control)
			_, err := panel.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 100}})
			Expect(err).NotTo(HaveOccurred())
			var router ui.Router
			Expect(router.Register(panel)).To(Succeed())
			Expect(router.Register(control)).To(Succeed())
			move := ui.Event{Type: ui.EventPointerMove, Target: panel.ID(), Pointer: ui.Point{X: 1, Y: 1}}
			down := move
			down.Type = ui.EventPointerDown
			up := move
			up.Type = ui.EventPointerUp

			Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: control.ID()})).To(BeTrue())
			Expect(activations).To(Equal(1), "standalone targeted release outside cancellation")
			Expect(router.Route(move)).To(BeFalse())
			Expect(router.Route(down)).To(BeTrue())
			router.CancelPointer()
			Expect(router.Focused()).To(Equal(control.ID()))
			Expect(control.(ui.StateMetadataProvider).StateMetadata()).To(Equal(ui.StateMetadata{Focus: true}))
			Expect(activations).To(Equal(1))
			Expect(router.Route(up)).To(BeFalse())
			Expect(activations).To(Equal(1))
			Expect(router.Route(down)).To(BeTrue())
			Expect(router.Route(up)).To(BeTrue())
			Expect(activations).To(Equal(2))
		},
		ginkgo.Entry("button", func(activate func()) ui.Element {
			return NewButton("button", "Save", DefaultStyle(), activate)
		}),
		ginkgo.Entry("switch", func(activate func()) ui.Element {
			return NewSwitch("switch", "Enabled", NewSwitchState(), DefaultStyle(), func(bool) { activate() })
		}),
	)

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
