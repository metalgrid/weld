package widget

import (
	"strings"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Input boxes", func() {
	ginkgo.DescribeTable("backspaces one extended grapheme without rewriting the remaining bytes", func(cluster string) {
		state := NewTextState()
		state.SetText("e\u0301" + cluster)
		state.Backspace()
		Expect(state.Text()).To(Equal("e\u0301"))
		state.Backspace()
		Expect(state.Text()).To(BeEmpty())
		state.Backspace()
		Expect(state.Text()).To(BeEmpty())
	},
		ginkgo.Entry("combining accent", "a\u0301"),
		ginkgo.Entry("Indic conjunct", "क्ष"),
		ginkgo.Entry("regional-indicator flag", "🇨🇦"),
		ginkgo.Entry("emoji ZWJ sequence", "👩🏽‍💻"),
		ginkgo.Entry("CRLF", "\r\n"),
	)

	ginkgo.It("resegments the full value when committed input completes a grapheme", func() {
		state := NewTextState()
		state.SetText("🇨🇦🇫")
		var changes []string
		input := NewInputBox("field", state, DefaultStyle(), func(text string) {
			changes = append(changes, text)
		})
		var router ui.Router
		Expect(router.Register(input)).To(Succeed())
		Expect(router.Focus(input.ID())).To(Succeed())

		Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: "🇷"})).To(BeTrue())
		Expect(state.Text()).To(Equal("🇨🇦🇫🇷"))
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Backspace"})).To(BeTrue())
		Expect(state.Text()).To(Equal("🇨🇦"))
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Backspace"})).To(BeTrue())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Backspace"})).To(BeTrue())
		Expect(changes).To(Equal([]string{"🇨🇦🇫🇷", "🇨🇦", ""}))
	})

	ginkgo.It("makes progress through malformed UTF-8 while preserving intact graphemes", func() {
		state := NewTextState()
		state.SetText("a\u0301\xff\xf0\x9fक्ष\ufffd\u0301")
		password := NewPasswordBox("private", state, DefaultStyle(), nil)
		Expect(password.displayText()).To(Equal("••••••"))
		for _, remaining := range []string{"a\u0301\xff\xf0\x9fक्ष", "a\u0301\xff\xf0\x9f", "a\u0301\xff\xf0", "a\u0301\xff", "a\u0301", ""} {
			state.Backspace()
			Expect(state.Text()).To(Equal(remaining))
		}
	})

	ginkgo.It("leaves a nil state untouched and rejects layout without backing state", func() {
		var state *TextState
		state.Backspace()
		Expect(state.Text()).To(BeEmpty())
		password := NewPasswordBox("private", state, DefaultStyle(), nil)
		password.SetPlaceholder("Hint")
		Expect(password.displayText()).To(BeEmpty())
		_, err := password.Layout(nil, ui.Constraints{})
		Expect(err).To(MatchError("widget: text state is required"))
	})

	ginkgo.It("measures and paints only the password mask, or the placeholder when empty", func() {
		state := NewTextState()
		secret := "a\u0301क्ष🇨🇦👩🏽‍💻"
		password := NewPasswordBox("private", state, DefaultStyle(), nil)
		password.SetPlaceholder("Hint")
		var measured []string
		context := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			measured = append(measured, text)
			return ui.Size{}, nil
		}}
		for _, trial := range []struct{ value, display string }{{secret, "••••"}, {"", "Hint"}} {
			state.SetText(trial.value)
			_, err := password.Layout(context, ui.Constraints{})
			Expect(err).NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			password.Paint(paint)
			var painted []string
			for _, command := range paint.Commands() {
				if command.Type == ui.PaintText {
					painted = append(painted, command.Text)
				}
			}
			Expect(painted).To(Equal([]string{trial.display}))
			Expect(state.Text()).To(Equal(trial.value))
		}
		Expect(measured).To(Equal([]string{"••••", "Hint"}))
	})

	ginkgo.It("backspaces a complete query grapheme when only the dropdown is registered", func() {
		state := NewDropdownState()
		dropdown := NewDropdown("search", []string{"Alpha", "Beta"}, state, DefaultStyle(), nil, true)
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Focus(dropdown.ID())).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: "Alp\u0301"})).To(BeTrue())
		Expect(state.SearchText()).To(Equal("Alp\u0301"))
		Expect(dropdown.filtered).To(BeEmpty())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Backspace"})).To(BeTrue())
		Expect(state.SearchText()).To(Equal("Al"))
		Expect(dropdown.filtered).To(Equal([]int{0}))
	})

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

	ginkgo.It("replaces, cancels and commits preedit without editing committed text twice", func() {
		state := NewTextState()
		state.SetText("abc")
		var changes []string
		input := NewInputBox(ui.ID("input"), state, DefaultStyle(), func(text string) {
			changes = append(changes, text)
		})
		router := ui.Router{}
		Expect(router.Register(input)).To(Succeed())
		Expect(router.Focus(input.ID())).To(Succeed())

		edit := func(text string) {
			Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: text, EditStart: -1, EditLength: -1})).To(BeTrue())
		}
		edit("変")
		Expect(paintedText(paintCommandsForWidget(input))).To(Equal([]string{"abc変"}))
		edit("へん")
		Expect(paintedText(paintCommandsForWidget(input))).To(Equal([]string{"abcへん"}))
		edit("")
		Expect(paintedText(paintCommandsForWidget(input))).To(Equal([]string{"abc"}))
		edit("変")
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Escape"})).To(BeTrue())
		Expect(paintedText(paintCommandsForWidget(input))).To(Equal([]string{"abc"}))
		edit("へん")
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Backspace"})).To(BeTrue())
		Expect(paintedText(paintCommandsForWidget(input))).To(Equal([]string{"abcへん"}))
		Expect(state.Text()).To(Equal("abc"))
		Expect(changes).To(BeEmpty())

		Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: "変"})).To(BeTrue())
		edit("") // Some IMEs also send a cancellation after committing.
		Expect(state.Text()).To(Equal("abc変"))
		Expect(changes).To(Equal([]string{"abc変"}))
		Expect(paintedText(paintCommandsForWidget(input))).To(Equal([]string{"abc変"}))
	})

	ginkgo.DescribeTable("drops cached preedit when focus or eligibility is lost", func(loseFocus func(*ui.Router, *InputBox, *InputBox)) {
		var router ui.Router
		input := NewInputBox("field", NewTextState(), DefaultStyle(), nil)
		other := NewInputBox("other", NewTextState(), DefaultStyle(), nil)
		input.SetPlaceholder("Hint")
		for _, field := range []*InputBox{input, other} {
			Expect(router.Register(field)).To(Succeed())
		}
		Expect(router.Focus(input.ID())).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "変換"})).To(BeTrue())
		Expect(router.Focus(input.ID())).To(Succeed()) // Clicking the same input is not a blur.
		Expect(paintedText(paintCommandsForWidget(input))).To(Equal([]string{"変換"}))

		loseFocus(&router, input, other)
		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Target: input.ID(), Text: "stale"})).To(BeFalse())
		paint := ui.NewPaintContext(ui.Point{})
		input.Paint(paint) // The previous layout must not leak the preedit.
		Expect(paintedText(paint.Commands())).To(Equal([]string{"Hint"}))
		Expect(router.SetDisabled(input.ID(), false)).To(Succeed())
		Expect(router.Focus(input.ID())).To(Succeed())
		Expect(paintedText(paintCommandsForWidget(input))).To(Equal([]string{"Hint"}))
	},
		ginkgo.Entry("blur", func(router *ui.Router, _, _ *InputBox) { router.Blur() }),
		ginkgo.Entry("focus transfer", func(router *ui.Router, _, other *InputBox) {
			Expect(router.Focus(other.ID())).To(Succeed())
		}),
		ginkgo.Entry("router disable", func(router *ui.Router, input, _ *InputBox) {
			Expect(router.SetDisabled(input.ID(), true)).To(Succeed())
		}),
		ginkgo.Entry("metadata disable", func(_ *ui.Router, input, _ *InputBox) {
			input.SetStateMetadata(ui.StateMetadata{Focus: true, Disabled: true})
		}),
	)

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
