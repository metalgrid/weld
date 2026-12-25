package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Checkbox", func() {
	ginkgo.It("toggles and notifies through the router", func() {
		state := NewCheckboxState()
		var changes []bool
		checkbox := NewCheckbox(ui.ID("check"), "Enabled", state, DefaultStyle(), func(checked bool) {
			changes = append(changes, checked)
		})
		router := ui.Router{}
		Expect(router.Register(checkbox)).To(Succeed())

		handled, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: checkbox.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: checkbox.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(state.Checked()).To(BeTrue())
		Expect(changes).To(Equal([]bool{true}))
	})

	ginkgo.It("lays out and paints its indicator", func() {
		checkbox := NewCheckbox(ui.ID("check"), "Enabled", NewCheckboxState(), DefaultStyle(), nil)
		_, err := checkbox.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		checkbox.Paint(context)
		Expect(context.Commands()).NotTo(BeEmpty())
	})

	ginkgo.It("clips paint commands to constrained bounds", func() {
		checkbox := NewCheckbox(ui.ID("check"), "Enabled", NewCheckboxState(), DefaultStyle(), nil)
		size, err := checkbox.Layout(nil, ui.Constraints{Max: ui.Size{Width: 100, Height: 5}})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		checkbox.Paint(context)
		commands := context.Commands()
		Expect(commands).NotTo(BeEmpty())
		for _, command := range commands {
			Expect(command.Clip).NotTo(BeNil())
			Expect(command.Clip.Height).To(BeNumerically("<=", size.Height))
		}
	})
})
