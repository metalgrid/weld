package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Widget regressions", func() {
	ginkgo.It("routes tab content and shows placeholders", func() {
		state := NewTextState()
		input := NewInputBox(ui.ID("input"), state, DefaultStyle(), nil)
		input.SetPlaceholder("Type here")
		tabs := NewTabs(ui.ID("tabs"), []TabItem{{ID: ui.ID("one"), Label: "One", Content: input}}, NewTabState(), DefaultStyle(), nil)
		router := ui.Router{}
		Expect(router.Register(tabs)).To(Succeed())
		Expect(router.Register(input)).To(Succeed())
		_, err := tabs.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		Expect(input.display).To(Equal("Type here"))

		rect := tabs.contentRect
		pointer := ui.Point{X: rect.X + 5, Y: rect.Y + 5}
		handled, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: tabs.ID(), Pointer: pointer})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(router.Focused()).To(Equal(input.ID()))

		handled, err = router.Route(ui.Event{Type: ui.EventTextInput, Text: "abc"})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(state.Text()).To(Equal("abc"))
	})

	ginkgo.It("paints an ASCII checkbox mark", func() {
		state := NewCheckboxState()
		state.SetChecked(true)
		checkbox := NewCheckbox(ui.ID("check"), "Enabled", state, DefaultStyle(), nil)
		_, err := checkbox.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		checkbox.Paint(context)
		found := false
		for _, command := range context.Commands() {
			Expect(command.Text).NotTo(Equal("✓"))
			if command.Text == "x" {
				found = true
			}
		}
		Expect(found).To(BeTrue())
	})

	ginkgo.It("supports labeled typography options", func() {
		router := ui.Router{}
		fontState := NewSelectionState()
		var path string
		picker := NewFontPickerWithOptions(ui.ID("font"), []FontOption{
			{Label: "Go Regular", Path: "regular.ttf"},
			{Label: "Go Mono", Path: "mono.ttf"},
		}, fontState, DefaultStyle(), func(value string) { path = value })
		Expect(router.Register(picker)).To(Succeed())
		_, err := picker.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		handled, err := router.Route(ui.Event{Type: ui.EventPointerUp, Target: picker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(path).To(Equal("regular.ttf"))
		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: picker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(path).To(Equal("mono.ttf"))

		sizeState := NewSelectionState()
		var size float32
		sizePicker := NewFontSizePickerWithOptions(ui.ID("size"), []FontSizeOption{
			{Label: "12.5 pt", Value: 12.5},
			{Label: "16 pt", Value: 16},
		}, sizeState, DefaultStyle(), func(value float32) { size = value })
		Expect(router.Register(sizePicker)).To(Succeed())
		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: sizePicker.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(size).To(Equal(float32(12.5)))

		arrowState := NewSelectionState()
		arrowPicker := NewFontPickerWithOptions(ui.ID("arrow"), []FontOption{
			{Label: "One", Path: "one.ttf"},
			{Label: "Two", Path: "two.ttf"},
		}, arrowState, DefaultStyle(), nil)
		Expect(router.Register(arrowPicker)).To(Succeed())
		handled, err = router.Route(ui.Event{Type: ui.EventKeyDown, Target: arrowPicker.ID(), Key: ui.Key("ArrowUp")})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(arrowState.Selected()).To(Equal(1))
	})
})
