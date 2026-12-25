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

	ginkgo.It("activates on Enter routed to the focused button", func() {
		clicks := 0
		button := NewButton("button", "Save", DefaultStyle(), func() { clicks++ })
		var router ui.Router
		Expect(router.Register(button)).To(Succeed())
		Expect(router.Focus(button.ID())).To(Succeed())

		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(clicks).To(Equal(1))
		Expect(router.Focused()).To(Equal(button.ID()))
		Expect(button.StateMetadata()).To(Equal(ui.StateMetadata{Focus: true}))
	})

	ginkgo.DescribeTable("refuses keyboard input that does not activate the button",
		func(event ui.Event, disabled bool) {
			clicks := 0
			button := NewButton("button", "Save", DefaultStyle(), func() { clicks++ })
			other := NewLabel("other", "Other", DefaultStyle())
			var router ui.Router
			Expect(router.Register(button)).To(Succeed())
			Expect(router.Register(other)).To(Succeed())
			Expect(router.Focus(button.ID())).To(Succeed())
			Expect(router.SetDisabled(button.ID(), disabled)).To(Succeed())

			Expect(router.Route(event)).To(BeFalse())
			Expect(clicks).To(BeZero())
		},
		ginkgo.Entry("wrong key", ui.Event{Type: ui.EventKeyDown, Key: "Escape"}, false),
		ginkgo.Entry("key release", ui.Event{Type: ui.EventKeyUp, Key: "Enter"}, false),
		ginkgo.Entry("another target", ui.Event{Type: ui.EventKeyDown, Key: "Enter", Target: "other"}, false),
		ginkgo.Entry("disabled target", ui.Event{Type: ui.EventKeyDown, Key: "Enter", Target: "button"}, true),
	)

	ginkgo.It("consumes Enter without a callback", func() {
		button := NewButton("button", "Save", DefaultStyle(), nil)
		var router ui.Router
		Expect(router.Register(button)).To(Succeed())
		Expect(router.Focus(button.ID())).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
	})

	ginkgo.DescribeTable("drops a late release but accepts a fresh nested gesture",
		func(newControl func(func()) ui.Element) {
			activations := 0
			control := newControl(func() { activations++ })
			panel := ui.NewColumn("panel", ui.NewSpaced(control, ui.Edges{}, ui.Edges{}))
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

	ginkgo.It("does not activate another control after a nested or rejected press", func() {
		clicks := 0
		button := NewButton("button", "Save", DefaultStyle(), func() { clicks++ })
		toggle := NewSwitchState()
		switchControl := NewSwitch("switch", "Enabled", toggle, DefaultStyle(), nil)
		selection := NewListState()
		list := NewList("list", []string{"One"}, selection, DefaultStyle(), nil)
		label := NewLabel("label", "Read only", DefaultStyle())
		grid := ui.NewGrid("grid", 1, 5,
			ui.GridCell{Element: button},
			ui.GridCell{Element: switchControl, Column: 1},
			ui.GridCell{Element: list, Column: 2},
			ui.GridCell{Element: label, Column: 4},
		)
		_, err := grid.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		var router ui.Router
		for _, element := range []ui.Element{grid, button, switchControl, list, label} {
			Expect(router.Register(element)).To(Succeed())
		}
		at := func(typ ui.EventType, target ui.ID, x float32) ui.Event {
			return ui.Event{Type: typ, Target: target, Pointer: ui.Point{X: x, Y: 10}}
		}
		Expect(router.Route(at(ui.EventPointerDown, grid.ID(), 10))).To(BeTrue())
		Expect(router.Route(at(ui.EventPointerUp, grid.ID(), 110))).To(BeFalse())
		Expect(toggle.Checked()).To(BeFalse())
		Expect(button.StateMetadata().Active).To(BeFalse())

		Expect(router.Route(at(ui.EventPointerDown, grid.ID(), 110))).To(BeTrue())
		Expect(router.Route(at(ui.EventPointerUp, button.ID(), 10))).To(BeFalse())
		Expect(clicks).To(BeZero())

		Expect(router.Route(at(ui.EventPointerDown, button.ID(), 10))).To(BeTrue())
		Expect(router.Route(at(ui.EventPointerUp, list.ID(), 10))).To(BeFalse())
		Expect(selection.Selected()).To(Equal(-1))

		Expect(router.SetDisabled(button.ID(), true)).To(Succeed())
		for _, x := range []float32{10, 310, 410} { // Disabled child, empty cell, and non-interactive child.
			Expect(router.Route(at(ui.EventPointerDown, grid.ID(), x))).To(BeFalse())
			Expect(router.Route(at(ui.EventPointerUp, grid.ID(), 110))).To(BeFalse())
			Expect(toggle.Checked()).To(BeFalse())
		}

		Expect(router.Route(at(ui.EventPointerUp, grid.ID(), 210))).To(BeTrue(), "standalone release still forwards")
		Expect(selection.Selected()).To(Equal(0))
		Expect(router.Route(at(ui.EventPointerDown, grid.ID(), 110))).To(BeTrue())
		Expect(router.Route(at(ui.EventPointerUp, grid.ID(), 110))).To(BeTrue())
		Expect(toggle.Checked()).To(BeTrue())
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
