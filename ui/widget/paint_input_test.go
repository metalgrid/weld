package widget

import (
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

		var painted []string
		for _, command := range paintCommandsForWidget(password) {
			if command.Type == ui.PaintText {
				painted = append(painted, command.Text)
			}
		}
		Expect(painted).To(Equal([]string{"••••••"}))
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
