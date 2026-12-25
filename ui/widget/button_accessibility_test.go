package widget_test

import (
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Button accessibility metadata", func() {
	ginkgo.It("uses the caption unless explicitly named, even when the name is empty", func() {
		button := widget.NewButton("save-id", "Save", widget.DefaultStyle(), nil)
		var provider ui.AccessibilityProvider = button
		Expect(provider.Accessibility()).To(Equal(ui.Accessibility{
			Role: ui.RoleButton, Name: "Save", Focusable: true,
		}))

		button.SetAccessibleName("Save document")
		Expect(provider.Accessibility().Name).To(Equal("Save document"))
		button.SetAccessibleName("")
		Expect(provider.Accessibility().Name).To(BeEmpty())
	})

	ginkgo.It("offers activation only for a callback on an enabled button", func() {
		clicks := 0
		button := widget.NewButton("submit-id", "Submit", widget.DefaultStyle(), func() { clicks++ })
		wrapped := ui.NewSpaced(button, ui.Edges{}, ui.Edges{})
		var router ui.Router
		Expect(router.Register(wrapped)).To(Succeed())
		enabled := ui.Accessibility{
			Role: ui.RoleButton, Name: "Submit", Focusable: true, Activatable: true,
		}
		Expect(wrapped.Accessibility()).To(Equal(enabled))

		Expect(router.SetDisabled(button.ID(), true)).To(Succeed())
		Expect(wrapped.Accessibility()).To(Equal(ui.Accessibility{Role: ui.RoleButton, Name: "Submit"}))

		Expect(router.SetDisabled(button.ID(), false)).To(Succeed())
		Expect(wrapped.Accessibility()).To(Equal(enabled))
		Expect(clicks).To(BeZero(), "reading metadata does not dispatch activation")
	})
})
