package widget

import (
	"strings"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Input boxes", func() {
	ginkgo.It("requests the appropriate native mode only with backing state", func() {
		var router ui.Router
		text := NewInputBox("field", NewTextState(), DefaultStyle(), nil)
		password := NewPasswordBox("private", NewTextState(), DefaultStyle(), nil)
		missing := NewInputBox("missing", nil, DefaultStyle(), nil)
		for _, element := range []ui.Element{text, password, missing} {
			Expect(router.Register(element)).To(Succeed())
		}
		Expect(router.Focus(text.ID())).To(Succeed())
		Expect(router.TextInput().Mode).To(Equal(ui.TextInputText))
		Expect(router.Focus(password.ID())).To(Succeed())
		Expect(router.TextInput().Mode).To(Equal(ui.TextInputPassword))
		Expect(router.Focus(missing.ID())).To(Succeed())
		Expect(router.TextInput()).To(BeZero())
	})

	ginkgo.It("ignores preedit without editing committed text or notifying listeners", func() {
		state := NewTextState()
		state.SetText("abc")
		var changes []string
		input := NewInputBox(ui.ID("input"), state, DefaultStyle(), func(text string) {
			changes = append(changes, text)
		})
		router := ui.Router{}
		Expect(router.Register(input)).To(Succeed())
		Expect(router.Focus(input.ID())).To(Succeed())

		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "変", EditStart: 1})).To(BeFalse())
		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, EditStart: -1, EditLength: -1})).To(BeFalse())
		Expect(state.Text()).To(Equal("abc"))
		Expect(changes).To(BeEmpty())

		Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: "変"})).To(BeTrue())
		Expect(state.Text()).To(Equal("abc変"))
		Expect(changes).To(Equal([]string{"abc変"}))
	})

	ginkgo.It("accepts text, backspace, and password masking", func() {
		state := NewTextState()
		var changed string
		input := NewInputBox(ui.ID("input"), state, DefaultStyle(), func(text string) { changed = text })
		router := ui.Router{}
		Expect(router.Register(input)).To(Succeed())

		handled, err := router.Route(ui.Event{Type: ui.EventTextInput, Target: input.ID(), Text: "abc"})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(state.Text()).To(Equal("abc"))

		handled, err = router.Route(ui.Event{Type: ui.EventKeyDown, Target: input.ID(), Key: ui.Key("Backspace")})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(state.Text()).To(Equal("ab"))
		Expect(changed).To(Equal("ab"))

		passwordState := NewTextState()
		passwordState.SetText("secret")
		password := NewPasswordBox(ui.ID("password"), passwordState, DefaultStyle(), nil)
		Expect(password.displayText()).To(Equal(strings.Repeat("•", 6)))
	})
})
