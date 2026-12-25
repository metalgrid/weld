package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File themes on Dropdown", func() {
	const id ui.ID = "chooser"
	constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 300}}
	layout := &ui.LayoutContext{Measure: func(text, _ string, size float32) (ui.Size, error) {
		return ui.Size{Width: float32(len([]rune(text))) * size / 2, Height: size}, nil
	}}
	route := func(router *ui.Router, event ui.Event) bool {
		handled, err := router.Route(event)
		Expect(err).NotTo(HaveOccurred())
		return handled
	}
	textStyle := func(text string, red uint8, size float32) OmegaMatcher {
		return And(HaveField("Type", ui.PaintText), HaveField("Text", text), HaveField("Color.R", red), HaveField("FontSize", size))
	}

	ginkgo.It("lays out and paints its owned search with the dropdown style instead of legacy declarations", func() {
		state := NewDropdownState()
		state.SetOpen(true)
		state.Select(0)
		state.SetSearchText("Al")
		dropdown := NewDropdown(id, []string{"Alpha", "Alpine", "Beta"}, state, DefaultStyle(), nil, true)
		dropdown.SetStyleClasses("compact")
		dropdown.SetInlineStyle("padding: bogus")
		dropdown.input.SetInlineStyle("font-size: bogus")
		sheet, err := ui.ParseStyleSheet(`dropdown, input { padding: bogus; }`)
		Expect(err).NotTo(HaveOccurred())
		context := *layout
		context.StyleSheet = sheet
		Expect(dropdown.Layout(&context, constraints)).Error().To(MatchError(ContainSubstring("invalid stylesheet")))

		paths := newFileThemePaths(`
			dropdown#chooser.compact { margin: 7px; padding: 4px; gap: 5px; font-size: 18px;
				color: #123; background-color: #234; selection-color: #345; border-radius: 2px; }
			input#chooser-search { font-size: 80px; color: #fed; }
		`, "", "")
		Expect(paths.load(dropdown)).Error().NotTo(HaveOccurred())
		Expect(dropdown.Layout(&context, constraints)).To(Equal(ui.Size{Width: 142, Height: 136}))
		Expect(hostPaintCommands(dropdown)).To(ContainElements(
			textStyle("^", 0x11, 18), textStyle("Alpha", 0x11, 18), textStyle("Alpine", 0x11, 18), textStyle("Al", 0x11, 18),
			And(HaveField("Color.R", uint8(0x22)), HaveField("Rect", ui.Rect{X: 7, Y: 7, Width: 128, Height: 122})),
			And(HaveField("Color.R", uint8(0x33)), HaveField("Rect", ui.Rect{X: 11, Y: 73, Width: 120, Height: 26})),
		))
		Expect(dropdown.input.style.Margin).To(BeZero())

		explicit := DefaultStyle()
		explicit.FontSize = 11
		explicit.TextColor = ui.Color{R: 99, A: 255}
		Expect(dropdown.LayoutResolved(&context, constraints, explicit)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(dropdown)).To(ContainElement(textStyle("Al", 99, 11)))
		Expect(dropdown.Layout(&context, constraints)).To(Equal(ui.Size{Width: 142, Height: 136}))
		Expect(hostPaintCommands(dropdown)).To(ContainElement(textStyle("Al", 0x11, 18)))
	})

	ginkgo.It("uses its own palette when laid out and clipped by a themed Tabs panel", func() {
		state := NewDropdownState()
		state.SetOpen(true)
		state.SetSearchText("Al")
		dropdown := NewDropdown(id, []string{"Alpha"}, state, DefaultStyle(), nil, true)
		tabs := NewTabs("tabs", []TabItem{{ID: "items", Label: "Items", Content: dropdown}}, NewTabState(), DefaultStyle(), nil)
		tabPaths := newFileThemePaths(`tabs { margin: 2px; padding: 3px; font-size: 16px; color: #123; }
			dropdown { color: #fff; }`, "", "")
		dropdownPaths := newFileThemePaths(`dropdown { margin: 7px; padding: 4px; gap: 5px; font-size: 18px; color: #234; }`, "", "")
		Expect(dropdownPaths.load(dropdown)).Error().NotTo(HaveOccurred())
		Expect(tabPaths.load(tabs)).Error().NotTo(HaveOccurred())
		sheet, err := ui.ParseStyleSheet(`tabs, dropdown, input { padding: bogus; }`)
		Expect(err).NotTo(HaveOccurred())
		context := *layout
		context.StyleSheet = sheet
		bounds := ui.Size{Width: 100, Height: 88}
		Expect(tabs.Layout(&context, ui.Constraints{Min: bounds, Max: bounds})).To(Equal(bounds))
		Expect(hostPaintCommands(tabs)).To(ContainElements(textStyle("Items", 0x11, 16), textStyle("^", 0x22, 18)))
		Expect(hostPaintCommands(tabs)).NotTo(ContainElement(HaveField("Text", "Alpha")))
	})

	ginkgo.It("preserves routed search, selection, and clipped composition across palette switches and reloads", func() {
		state := NewDropdownState()
		state.Select(2)
		var selections []int
		dropdown := NewDropdown(id, []string{"Alpha", "Alpine", "Beta"}, state, DefaultStyle(), func(index int) {
			selections = append(selections, index)
		}, true)
		paths := newFileThemePaths(`
			dropdown { margin: 7px; padding: 4px; gap: 5px; font-size: 18px; color: #123; }
			dropdown:focus { color: #345; }
		`, "", `dropdown { color: #456; }`)
		theme, err := paths.load(dropdown)
		Expect(err).NotTo(HaveOccurred())
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Register(dropdown.SearchInput())).To(Succeed())
		Expect(dropdown.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		for _, kind := range []ui.EventType{ui.EventPointerDown, ui.EventPointerUp} {
			Expect(route(&router, ui.Event{Type: kind, Target: id, Pointer: ui.Point{X: 12, Y: 12}})).To(BeTrue())
		}
		Expect(state.Open()).To(BeTrue())
		Expect(dropdown.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(dropdown)).To(ContainElement(textStyle("Beta", 0x33, 18)))
		for _, kind := range []ui.EventType{ui.EventPointerDown, ui.EventPointerUp} {
			Expect(route(&router, ui.Event{Type: kind, Target: id, Pointer: ui.Point{X: 12, Y: 45}})).To(BeTrue())
		}
		Expect(router.Focused()).To(Equal(dropdown.SearchInput().ID()))
		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "Al"})).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "ArrowDown"})).To(BeTrue())
		Expect(route(&router, ui.Event{Type: ui.EventTextEditing, Text: "日", EditLength: 1})).To(BeTrue())

		Expect(theme.SetDark(true)).To(Succeed())
		Expect(dropdown.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		paint.SetClip(ui.Rect{Y: 45, Width: 60, Height: 15})
		dropdown.Paint(paint)
		Expect(paint.Commands()).To(ContainElement(And(textStyle("Al日", 0x44, 18),
			HaveField("Clip", Equal(new(ui.Rect{X: 15, Y: 46, Width: 45, Height: 14}))))))
		area, ok := paint.TextInputArea(id)
		Expect(ok).To(BeTrue())
		Expect(area.Bounds).To(Equal(ui.Rect{X: 11, Y: 45, Width: 49, Height: 15}))
		_, ok = paint.TextInputArea(dropdown.SearchInput().ID())
		Expect(ok).To(BeFalse())

		writeThemeCSS(paths.dark, `dropdown { padding: 8px; font-size: 22px; color: #567; }`)
		Expect(theme.Reload()).To(Succeed())
		Expect(dropdown.Layout(layout, constraints)).To(Equal(ui.Size{Width: 150, Height: 192}))
		Expect(hostPaintCommands(dropdown)).To(ContainElement(textStyle("Al日", 0x55, 22)))
		writeThemeCSS(paths.light, `dropdown { font-size: -1px; }`)
		writeThemeCSS(paths.dark, `dropdown { color: #678; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("light")))
		Expect(dropdown.Layout(layout, constraints)).To(Equal(ui.Size{Width: 150, Height: 192}))
		Expect(hostPaintCommands(dropdown)).To(ContainElement(textStyle("Al日", 0x55, 22)))
		Expect(theme.SetDark(false)).To(Succeed())
		Expect(dropdown.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(dropdown)).To(ContainElement(textStyle("Al日", 0x11, 18)))
		Expect(state.Selected()).To(Equal(2))
		Expect(state.SearchText()).To(Equal("Al"))
		Expect(state.activeIndex()).To(Equal(1))
		Expect(router.Focused()).To(Equal(dropdown.SearchInput().ID()))

		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(state.Open()).To(BeTrue())
		Expect(selections).To(BeEmpty())
		Expect(route(&router, ui.Event{Type: ui.EventTextInput, Text: "pine"})).To(BeTrue())
		Expect(state.SearchText()).To(Equal("Alpine"))
		Expect(dropdown.input.currentPreedit()).To(BeZero())
		Expect(route(&router, ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(selections).To(Equal([]int{1}))
		Expect(state.Selected()).To(Equal(1))
		Expect(state.Open()).To(BeFalse())
		Expect(router.Focused()).To(Equal(id))
	})
})
