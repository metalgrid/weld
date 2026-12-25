package widget_test

import (
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Checkbox accessibility metadata", func() {
	ginkgo.It("tracks shared state and disablement without requiring layout or a callback", func() {
		state := widget.NewCheckboxState()
		control := widget.NewCheckbox("checkbox-id", "Remember me", state, widget.DefaultStyle(), nil)
		var provider ui.AccessibilityProvider = control
		want := ui.Accessibility{
			Role: ui.RoleCheckbox, Name: "Remember me", Focusable: true, Activatable: true,
		}
		Expect(provider.Accessibility()).To(Equal(want))

		state.SetChecked(true)
		want.Checked = true
		Expect(provider.Accessibility()).To(Equal(want))

		var router ui.Router
		Expect(router.Register(control)).To(Succeed())
		Expect(router.Focus(control.ID())).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Space"})).To(BeTrue())
		want.Checked = false
		Expect(provider.Accessibility()).To(Equal(want))

		Expect(router.SetDisabled(control.ID(), true)).To(Succeed())
		state.SetChecked(true)
		control.SetAccessibleName("Custom name")
		Expect(provider.Accessibility()).To(Equal(ui.Accessibility{
			Role: ui.RoleCheckbox, Name: "Custom name", Checked: true,
		}))

		Expect(router.SetDisabled(control.ID(), false)).To(Succeed())
		control.SetAccessibleName("")
		Expect(provider.Accessibility()).To(Equal(ui.Accessibility{
			Role: ui.RoleCheckbox, Checked: true, Focusable: true, Activatable: true,
		}))
	})
})
