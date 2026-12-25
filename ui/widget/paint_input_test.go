package widget

import (
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func paintCommandsForWidget(element ui.Element) []ui.PaintCommand {
	_, err := element.Layout(nil, ui.Constraints{Max: ui.Size{Width: 1000, Height: 1000}})
	Expect(err).NotTo(HaveOccurred())
	context := ui.NewPaintContext(ui.Point{})
	element.Paint(context)
	return context.Commands()
}

func paintedText(commands []ui.PaintCommand) []string {
	var text []string
	for _, command := range commands {
		if command.Type == ui.PaintText {
			text = append(text, command.Text)
		}
	}
	return text
}

func countPaintCommands(commands []ui.PaintCommand, commandType ui.PaintCommandType) int {
	count := 0
	for _, command := range commands {
		if command.Type == commandType {
			count++
		}
	}
	return count
}

var _ = ginkgo.Describe("Visual widget paint paths", func() {
	ginkgo.It("uses rounded commands for input and checkbox rectangles", func() {
		style := DefaultStyle()
		style.BorderRadius = 8

		input := NewInputBox(ui.ID("input"), NewTextState(), style, nil)
		Expect(countPaintCommands(paintCommandsForWidget(input), ui.PaintRoundedRect)).To(Equal(2))

		checkbox := NewCheckbox(ui.ID("check"), "Enabled", NewCheckboxState(), style, nil)
		Expect(countPaintCommands(paintCommandsForWidget(checkbox), ui.PaintRoundedRect)).To(Equal(1))
	})

	ginkgo.DescribeTable("paints the preedit underline and only a known, non-empty selection", func(start, length int32, selection ui.Rect) {
		state := NewTextState()
		state.SetText("ab")
		input := NewInputBox("field", state, DefaultStyle(), nil)
		sheet, err := ui.ParseStyleSheet(`input { text-color: #123456; selection-color: #654321; padding: 3; }`)
		Expect(err).NotTo(HaveOccurred())
		textColor := ui.Color{R: 0x12, G: 0x34, B: 0x56, A: 255}
		selectionColor := ui.Color{R: 0x65, G: 0x43, B: 0x21, A: 255}
		var router ui.Router
		Expect(router.Register(input)).To(Succeed())
		Expect(router.Focus(input.ID())).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "日e\u0301🙂", EditStart: start, EditLength: length})).To(BeTrue())
		Expect(input.preedit).To(Equal(preedit{text: "日e\u0301🙂", start: start, length: length}))

		layout := &ui.LayoutContext{StyleSheet: sheet, Measure: func(text, _ string, _ float32) (ui.Size, error) {
			Expect(utf8.ValidString(text)).To(BeTrue())
			return ui.Size{Width: float32(utf8.RuneCountInString(text)) * 10, Height: 20}, nil
		}}
		_, err = input.Layout(layout, ui.Constraints{Max: ui.Size{Width: 58, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		input.Paint(paint)
		commands := paint.Commands()[2:] // Skip the field border and background.
		if selection.Width > 0 {
			Expect(commands[0].Type).To(Equal(ui.PaintRect))
			Expect(commands[0].Rect).To(Equal(selection))
			Expect(commands[0].Color).To(Equal(selectionColor))
			commands = commands[1:]
		}
		Expect(commands).To(HaveLen(2))
		Expect(commands[0].Type).To(Equal(ui.PaintText))
		Expect(commands[0].Text).To(Equal("ab日e\u0301🙂"))
		Expect(commands[0].Clip).NotTo(BeNil())
		Expect(commands[0].Clip.Width).To(BeNumerically("<=", 58))
		Expect(commands[1].Type).To(Equal(ui.PaintRect))
		Expect(commands[1].Rect).To(Equal(ui.Rect{X: 23, Y: 22, Width: 40, Height: 1}))
		Expect(commands[1].Color).To(Equal(textColor))
	},
		ginkgo.Entry("character offsets, not UTF-8 bytes or grapheme clusters", int32(2), int32(1), ui.Rect{X: 43, Y: 3, Width: 10, Height: 20}),
		ginkgo.Entry("unknown start", int32(-1), int32(1), ui.Rect{}),
		ginkgo.Entry("unknown length", int32(1), int32(-1), ui.Rect{}),
		ginkgo.Entry("zero length", int32(1), int32(0), ui.Rect{}),
		ginkgo.Entry("oversized length", int32(1), int32(2147483647), ui.Rect{X: 33, Y: 3, Width: 30, Height: 20}),
		ginkgo.Entry("start past end", int32(8), int32(1), ui.Rect{}),
	)

	ginkgo.It("paints only the committed password mask after preedit", func() {
		state := NewTextState()
		state.SetText("secret")
		calls := 0
		password := NewPasswordBox(ui.ID("password"), state, DefaultStyle(), func(string) { calls++ })
		router := ui.Router{}
		Expect(router.Register(password)).To(Succeed())
		Expect(router.Focus(password.ID())).To(Succeed())

		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "変換", EditStart: 1})).To(BeFalse())
		Expect(state.Text()).To(Equal("secret"))
		Expect(calls).To(BeZero())

		Expect(password.preedit).To(BeZero())
		Expect(paintedText(paintCommandsForWidget(password))).To(Equal([]string{"••••••"}))
		Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: "変換"})).To(BeTrue())
		Expect(state.Text()).To(Equal("secret変換"))
		Expect(calls).To(Equal(1))
		Expect(paintedText(paintCommandsForWidget(password))).To(Equal([]string{"••••••••"}))
	})

	ginkgo.It("gives nine-slice backgrounds precedence over gradients", func() {
		style := DefaultStyle()
		style.Background = &ui.NineTile{Path: "panel.png"}
		style.Gradient = &ui.Gradient{
			From: ui.Color{R: 1, A: 255}, To: ui.Color{B: 255, A: 255}, Direction: ui.GradientToRight,
		}
		context := ui.NewPaintContext(ui.Point{})
		style.paintBackground(context, ui.Rect{Width: 20, Height: 10})
		commands := context.Commands()
		Expect(commands).To(HaveLen(1))
		Expect(commands[0].Type).To(Equal(ui.PaintNineTile))
		Expect(commands[0].NineTile).To(BeIdenticalTo(style.Background))
	})

	ginkgo.It("emits shadow and gradient payloads with the border radius", func() {
		style := DefaultStyle()
		style.BorderRadius = 12
		style.Gradient = &ui.Gradient{
			From: ui.Color{R: 1, A: 255}, To: ui.Color{B: 255, A: 255}, Direction: ui.GradientToRight,
		}
		style.Shadow = &ui.Shadow{Offset: ui.Point{X: 1, Y: 2}, Blur: 3, Spread: 1}
		style.ShadowColor = ui.Color{R: 9, A: 255}
		context := ui.NewPaintContext(ui.Point{})
		style.paintRect(context, ui.Rect{Width: 20, Height: 10}, ui.Color{G: 255, A: 255})
		commands := context.Commands()
		Expect(commands).To(HaveLen(3))
		Expect(commands[0].Type).To(Equal(ui.PaintShadow))
		Expect(commands[0].Shadow.Radius).To(Equal(float32(12)))
		Expect(commands[1].Type).To(Equal(ui.PaintRoundedRect))
		Expect(commands[1].RoundedRect.Radius).To(Equal(float32(12)))
		Expect(commands[2].Type).To(Equal(ui.PaintGradient))
		Expect(commands[2].RoundedRect.Radius).To(Equal(float32(12)))
	})
})
