package widget_test

import (
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type namedEditor interface {
	ui.Element
	ui.AccessibilityProvider
	SetAccessibleName(string)
	SetPlaceholder(string)
}

var _ = ginkgo.Describe("Editor accessibility metadata", func() {
	ginkgo.DescribeTable("uses only an explicit name through layout and editing",
		func(newEditor func(*widget.TextState) namedEditor, role ui.AccessibilityRole) {
			state := widget.NewTextState()
			editor := newEditor(state)
			editor.SetPlaceholder("private placeholder")
			want := ui.Accessibility{Role: role, Focusable: true}
			layout := func() {
				_, err := editor.Layout(nil, ui.Constraints{Max: ui.Size{Width: 200, Height: 80}})
				Expect(err).NotTo(HaveOccurred())
			}
			layout()
			Expect(editor.Accessibility()).To(Equal(want))

			var router ui.Router
			Expect(router.Register(editor)).To(Succeed())
			Expect(router.Focus(editor.ID())).To(Succeed())
			Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: "private committed value"})).To(BeTrue())
			layout()
			Expect(editor.Accessibility()).To(Equal(want))

			handled, err := router.Route(ui.Event{Type: ui.EventTextEditing, Text: "private preedit"})
			Expect(err).NotTo(HaveOccurred())
			Expect(handled).To(Equal(role == ui.RoleTextField))
			layout()
			Expect(editor.Accessibility()).To(Equal(want))

			editor.SetAccessibleName("Account field")
			want.Name = "Account field"
			Expect(editor.Accessibility()).To(Equal(want))

			Expect(router.SetDisabled(editor.ID(), true)).To(Succeed())
			want.Focusable = false
			Expect(editor.Accessibility()).To(Equal(want))

			Expect(router.SetDisabled(editor.ID(), false)).To(Succeed())
			editor.SetAccessibleName("")
			want.Focusable = true
			want.Name = ""
			Expect(editor.Accessibility()).To(Equal(want))
		},
		ginkgo.Entry("text field", func(state *widget.TextState) namedEditor {
			return widget.NewInputBox("private-text-id", state, widget.DefaultStyle(), nil)
		}, ui.RoleTextField),
		ginkgo.Entry("password field", func(state *widget.TextState) namedEditor {
			return widget.NewPasswordBox("private-password-id", state, widget.DefaultStyle(), nil)
		}, ui.RolePasswordField),
	)
})
