package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Switch", func() {
	var route func(*ui.Router, ui.Event) bool

	ginkgo.BeforeEach(func() {
		route = func(router *ui.Router, event ui.Event) bool {
			handled, err := router.Route(event)
			Expect(err).NotTo(HaveOccurred())
			return handled
		}
	})

	ginkgo.It("toggles and notifies through pointer input", func() {
		state := NewSwitchState()
		var changes []bool
		switchControl := NewSwitch(ui.ID("switch"), "Notifications", state, DefaultStyle(), func(checked bool) {
			changes = append(changes, checked)
		})
		router := ui.Router{}
		Expect(router.Register(switchControl)).To(Succeed())

		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: switchControl.ID()})).To(BeTrue())
		Expect(router.Focused()).To(Equal(switchControl.ID()))
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: switchControl.ID()})).To(BeTrue())
		Expect(state.Checked()).To(BeTrue())
		Expect(changes).To(Equal([]bool{true}))
	})

	ginkgo.It("toggles with Space and Enter", func() {
		state := NewSwitchState()
		var changes []bool
		switchControl := NewSwitch(ui.ID("switch"), "Notifications", state, DefaultStyle(), func(checked bool) {
			changes = append(changes, checked)
		})
		router := ui.Router{}
		Expect(router.Register(switchControl)).To(Succeed())

		for _, key := range []ui.Key{" ", "Space", "Enter"} {
			Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: switchControl.ID(), Key: key})).To(BeTrue())
		}
		Expect(state.Checked()).To(BeTrue())
		Expect(changes).To(Equal([]bool{true, false, true}))
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: switchControl.ID(), Key: "ArrowRight"})).To(BeFalse())
		Expect(state.Checked()).To(BeTrue())
	})

	ginkgo.It("suppresses pointer and keyboard input while disabled", func() {
		state := NewSwitchState()
		var changes []bool
		switchControl := NewSwitch(ui.ID("switch"), "Notifications", state, DefaultStyle(), func(checked bool) {
			changes = append(changes, checked)
		})
		router := ui.Router{}
		Expect(router.Register(switchControl)).To(Succeed())
		Expect(router.SetDisabled(switchControl.ID(), true)).To(Succeed())

		Expect(route(&router, ui.Event{Type: ui.EventPointerDown, Target: switchControl.ID()})).To(BeFalse())
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: switchControl.ID()})).To(BeFalse())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Target: switchControl.ID(), Key: "Enter"})).To(BeFalse())
		Expect(state.Checked()).To(BeFalse())
		Expect(changes).To(BeEmpty())
	})

	ginkgo.It("persists the external checked value when reconstructed", func() {
		state := NewSwitchState()
		original := NewSwitch(ui.ID("original"), "Notifications", state, DefaultStyle(), nil)
		router := ui.Router{}
		Expect(router.Register(original)).To(Succeed())
		Expect(route(&router, ui.Event{Type: ui.EventPointerUp, Target: original.ID()})).To(BeTrue())
		Expect(state.Checked()).To(BeTrue())

		reconstructed := NewSwitch(ui.ID("reconstructed"), "Notifications", state, DefaultStyle(), nil)
		rebuiltRouter := ui.Router{}
		Expect(rebuiltRouter.Register(reconstructed)).To(Succeed())
		Expect(route(&rebuiltRouter, ui.Event{Type: ui.EventKeyDown, Target: reconstructed.ID(), Key: "Enter"})).To(BeTrue())
		Expect(state.Checked()).To(BeFalse())
	})

	ginkgo.It("requires external state", func() {
		switchControl := NewSwitch(ui.ID("switch"), "Notifications", nil, DefaultStyle(), nil)
		_, err := switchControl.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 100}})
		Expect(err).To(MatchError(ContainSubstring("switch state is required")))
	})

	ginkgo.It("paints the checked state and label within the layout clip", func() {
		state := NewSwitchState()
		switchControl := NewSwitch(ui.ID("switch"), "Notifications", state, DefaultStyle(), nil)
		size, err := switchControl.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		uncheckedContext := ui.NewPaintContext(ui.Point{})
		switchControl.Paint(uncheckedContext)
		uncheckedCommands := uncheckedContext.Commands()
		Expect(uncheckedCommands).NotTo(BeEmpty())

		state.SetChecked(true)
		checkedContext := ui.NewPaintContext(ui.Point{})
		switchControl.Paint(checkedContext)
		checkedCommands := checkedContext.Commands()
		Expect(checkedCommands).NotTo(Equal(uncheckedCommands))
		Expect(checkedCommands[len(checkedCommands)-1].Text).To(Equal("Notifications"))
		for _, command := range checkedCommands {
			Expect(command.Clip).NotTo(BeNil())
			Expect(command.Clip.Height).To(BeNumerically("<=", size.Height))
		}
	})
})
