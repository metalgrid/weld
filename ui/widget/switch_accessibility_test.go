package widget_test

import (
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Switch accessibility metadata", func() {
	ginkgo.It("tracks shared state and disablement without requiring layout or a callback", func() {
		state := widget.NewSwitchState()
		control := widget.NewSwitch("switch-id", "Notifications", state, widget.DefaultStyle(), nil)
		var provider ui.AccessibilityProvider = control
		want := ui.Accessibility{
			Role: ui.RoleSwitch, Name: "Notifications", Focusable: true, Activatable: true,
		}
		Expect(provider.Accessibility()).To(Equal(want))

		state.SetChecked(true)
		want.Checked = true
		Expect(provider.Accessibility()).To(Equal(want))

		var router ui.Router
		Expect(router.Register(control)).To(Succeed())
		Expect(router.Focus(control.ID())).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		want.Checked = false
		Expect(provider.Accessibility()).To(Equal(want))

		Expect(router.SetDisabled(control.ID(), true)).To(Succeed())
		state.SetChecked(true)
		control.SetAccessibleName("Custom name")
		Expect(provider.Accessibility()).To(Equal(ui.Accessibility{
			Role: ui.RoleSwitch, Name: "Custom name", Checked: true,
		}))

		Expect(router.SetDisabled(control.ID(), false)).To(Succeed())
		control.SetAccessibleName("")
		Expect(provider.Accessibility()).To(Equal(ui.Accessibility{
			Role: ui.RoleSwitch, Checked: true, Focusable: true, Activatable: true,
		}))
	})
})
