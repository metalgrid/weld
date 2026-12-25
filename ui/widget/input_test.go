package widget

import (
	"strings"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Input boxes", func() {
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
