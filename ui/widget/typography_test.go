package widget

import (
	"errors"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Typography controls", func() {
	type makePicker func(*SelectionState, Style, func()) resolvedTextWidget

	ginkgo.DescribeTable("restyles the live picker without losing selection or legacy styling",
		func(makeControl makePicker) {
			defaults := DefaultStyle()
			state := NewSelectionState()
			changes := 0
			picker := makeControl(state, defaults, func() { changes++ })
			const invalidInline = "font-size: bogus;"
			picker.SetInlineStyle(invalidInline)
			sheet, err := ui.ParseStyleSheet(`font-picker, font-size-picker { font-size: bogus; }`)
			Expect(err).NotTo(HaveOccurred())
			var measured []string
			measure := func(label, _ string, size float32) (ui.Size, error) {
				measured = append(measured, label)
				return ui.Size{Width: float32(len(label)) * size, Height: size}, nil
			}
			layout := &ui.LayoutContext{StyleSheet: sheet, Measure: measure}
			constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
			style := defaults
			style.FontPath = "resolved-font"
			style.FontSize = 20
			style.TextColor = ui.Color{R: 220, A: 255}
			style.Padding = 3
			style.Margin = ui.Edges{Left: 5, Top: 2}
			Expect(picker.LayoutResolved(layout, constraints, style)).To(Equal(ui.Size{Width: 107, Height: 28}))
			Expect(measured).To(Equal([]string{"A", "Long"}))

			router := ui.Router{}
			Expect(router.Register(picker)).To(Succeed())
			state.Select(0)
			handled, err := router.Route(ui.Event{Type: ui.EventKeyDown, Target: picker.ID(), Key: "ArrowDown"})
			Expect(err).NotTo(HaveOccurred())
			Expect(handled).To(BeTrue())
			Expect(state.Selected()).To(Equal(1))
			Expect(changes).To(Equal(1))
			paint := ui.NewPaintContext(ui.Point{})
			picker.Paint(paint)
			Expect(paint.Commands()).To(ContainElement(And(
				HaveField("Text", "Long"), HaveField("FontPath", style.FontPath),
				HaveField("FontSize", style.FontSize), HaveField("Color", style.TextColor),
				HaveField("Rect", ui.Rect{X: 8, Y: 5, Width: 80, Height: 20}),
			)))

			style.FontSize = 12
			Expect(picker.LayoutResolved(layout, constraints, style)).To(Equal(ui.Size{Width: 75, Height: 20}))
			paint = ui.NewPaintContext(ui.Point{})
			picker.Paint(paint)
			Expect(paint.Commands()).To(ContainElement(And(
				HaveField("Text", "Long"), HaveField("FontSize", style.FontSize),
				HaveField("Rect", ui.Rect{X: 8, Y: 5, Width: 48, Height: 12}),
			)))
			Expect(state.Selected()).To(Equal(1))
			Expect(changes).To(Equal(1))

			Expect(picker.InlineStyle()).To(Equal(invalidInline))
			Expect(picker.Layout(layout, constraints)).Error().To(MatchError(ContainSubstring("invalid stylesheet")))
			legacy := &ui.LayoutContext{Measure: measure}
			Expect(picker.Layout(legacy, constraints)).Error().To(MatchError(ContainSubstring("invalid inline style")))
			picker.SetInlineStyle("")
			Expect(picker.Layout(legacy, constraints)).To(Equal(ui.Size{Width: 96, Height: 32}))
			paint = ui.NewPaintContext(ui.Point{})
			picker.Paint(paint)
			Expect(paint.Commands()).To(ContainElement(And(
				HaveField("Text", "Long"), HaveField("FontSize", defaults.FontSize),
				HaveField("FontPath", defaults.FontPath), HaveField("Color", defaults.TextColor),
			)))

			failure := errors.New("test picker measurement failure")
			layout.Measure = func(string, string, float32) (ui.Size, error) { return ui.Size{}, failure }
			Expect(picker.LayoutResolved(layout, constraints, style)).Error().To(MatchError(failure))
			Expect(picker.LayoutResolved(layout, constraints, Style{})).Error().To(MatchError(ContainSubstring("font size must be positive")))
			missingState := makeControl(nil, defaults, func() {})
			Expect(missingState.LayoutResolved(layout, constraints, style)).Error().To(MatchError(ContainSubstring("selection state is required")))
		},
		ginkgo.Entry("font picker", makePicker(func(state *SelectionState, style Style, onChange func()) resolvedTextWidget {
			return NewFontPickerWithOptions("font", []FontOption{{Label: "A", Path: "a.ttf"}, {Label: "Long", Path: "b.ttf"}}, state, style, func(path string) {
				Expect(path).To(Equal("b.ttf"))
				onChange()
			})
		})),
		ginkgo.Entry("font size picker", makePicker(func(state *SelectionState, style Style, onChange func()) resolvedTextWidget {
			return NewFontSizePickerWithOptions("font-size", []FontSizeOption{{Label: "A", Value: 12}, {Label: "Long", Value: 16}}, state, style, func(size float32) {
				Expect(size).To(Equal(float32(16)))
				onChange()
			})
		})),
	)

	ginkgo.It("changes font and size selections", func() {
		state := NewSelectionState()
		var font string
		picker := NewFontPicker(ui.ID("font"), []string{"a.ttf", "b.ttf"}, state, DefaultStyle(), func(value string) { font = value })
		router := ui.Router{}
		Expect(router.Register(picker)).To(Succeed())
		_, err := picker.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 100}})
		Expect(err).NotTo(HaveOccurred())

		handled, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: picker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: picker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(font).To(Equal("a.ttf"))

		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: picker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(font).To(Equal("b.ttf"))

		sizeState := NewSelectionState()
		var size float32
		sizePicker := NewFontSizePicker(ui.ID("size"), []float32{12, 16}, sizeState, DefaultStyle(), func(value float32) { size = value })
		Expect(router.Register(sizePicker)).To(Succeed())
		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: sizePicker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(size).To(Equal(float32(12)))
	})
})
