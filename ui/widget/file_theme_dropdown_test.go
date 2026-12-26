package widget

import (
	"errors"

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

	ginkgo.It("styles only the live highlighted option even without a search field", func() {
		state := NewDropdownState()
		state.Select(1)
		state.SetOpen(true)
		style := DefaultStyle()
		dropdown := NewDropdown(id, []string{"Alpha", "Beta"}, state, style, nil)
		paths := newFileThemePaths(`dropdown { color: #123; }
			dropdown::part(option) { color: #456; }
			dropdown::part(selection) { color: #789; background-color: #abc; }`, "", "")
		Expect(paths.load(dropdown)).Error().NotTo(HaveOccurred())
		Expect(dropdown.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		highlight := func(row int) OmegaMatcher {
			return And(HaveField("Type", ui.PaintRect), HaveField("Rect", dropdown.rowRects[row]), HaveField("Color.R", uint8(0xaa)))
		}
		Expect(hostPaintCommands(dropdown)).To(ContainElements(textStyle("Alpha", 0x77, 16),
			textStyle("Beta", 0x11, 16), textStyle("Beta", 0x44, 16), highlight(0)))
		state.setActive(1)
		Expect(hostPaintCommands(dropdown)).To(ContainElements(textStyle("Alpha", 0x44, 16),
			textStyle("Beta", 0x11, 16), textStyle("Beta", 0x77, 16), highlight(1)))
		Expect(hostPaintCommands(dropdown)).NotTo(ContainElement(highlight(0)))
		Expect(dropdown.LayoutResolved(layout, constraints, style)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(dropdown)).NotTo(ContainElement(highlight(1)))
	})

	ginkgo.It("lays out and paints its owned search with the dropdown host style", func() {
		state := NewDropdownState()
		state.SetOpen(true)
		state.Select(0)
		state.SetSearchText("Al")
		dropdown := NewDropdown(id, []string{"Alpha", "Alpine", "Beta"}, state, DefaultStyle(), nil, true)
		dropdown.SetStyleClasses("compact")
		paths := newFileThemePaths(`
			dropdown#chooser.compact { margin: 7px; padding: 4px; gap: 5px; font-size: 18px;
				color: #123; background-color: #234; selection-color: #345; border-radius: 2px; }
			input#chooser-search { font-size: 80px; color: #fed; }
		`, "", "")
		Expect(paths.load(dropdown)).Error().NotTo(HaveOccurred())
		Expect(dropdown.Layout(layout, constraints)).To(Equal(ui.Size{Width: 142, Height: 136}))
		Expect(hostPaintCommands(dropdown)).To(ContainElements(
			textStyle("^", 0x11, 18), textStyle("Alpha", 0x11, 18), textStyle("Alpine", 0x11, 18), textStyle("Al", 0x11, 18),
			And(HaveField("Color.R", uint8(0x22)), HaveField("Rect", ui.Rect{X: 7, Y: 7, Width: 128, Height: 122})),
			And(HaveField("Color.R", uint8(0x33)), HaveField("Rect", ui.Rect{X: 11, Y: 73, Width: 120, Height: 26})),
		))
		Expect(dropdown.input.style.Margin).To(BeZero())

		explicit := DefaultStyle()
		explicit.FontSize = 11
		explicit.TextColor = ui.Color{R: 99, A: 255}
		Expect(dropdown.LayoutResolved(layout, constraints, explicit)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(dropdown)).To(ContainElement(textStyle("Al", 99, 11)))
		Expect(dropdown.Layout(layout, constraints)).To(Equal(ui.Size{Width: 142, Height: 136}))
		Expect(hostPaintCommands(dropdown)).To(ContainElement(textStyle("Al", 0x11, 18)))
	})

	ginkgo.It("commits option and search fills only after layout and preserves existing shadows", func() {
		style := DefaultStyle()
		style.Gradient = &ui.Gradient{From: style.BackgroundColor, To: style.SelectionColor}
		style.Shadow = &ui.Shadow{Blur: 2}
		state := NewDropdownState()
		state.SetOpen(true)
		state.Select(0)
		dropdown := NewDropdown(id, []string{"Alpha", "Beta"}, state, style, nil, true)
		paths := newFileThemePaths("", `
			dropdown::part(option) { background-color: transparent; padding: 80px; }
			dropdown::part(search) { background-color: transparent; }
		`, `dropdown::part(option) { background-color: #abc; }`)
		theme, err := paths.load(dropdown)
		Expect(err).NotTo(HaveOccurred())
		size, err := dropdown.LayoutResolved(layout, constraints, style)
		Expect(err).NotTo(HaveOccurred())
		rows, search := dropdown.rowRects, dropdown.inputRect
		origin := dropdown.style.contentOrigin()
		absolute := func(rect ui.Rect) ui.Rect {
			rect.X += origin.X
			rect.Y += origin.Y
			return rect
		}
		active := absolute(rows[0])
		inactive := absolute(rows[1])
		childOrigin := dropdown.input.style.contentOrigin()
		inner := absolute(ui.Rect{X: search.X + childOrigin.X + 1, Y: search.Y + childOrigin.Y + 1,
			Width: dropdown.input.width - 2, Height: dropdown.input.height - 2})
		command := func(rect ui.Rect, kind ui.PaintCommandType) OmegaMatcher {
			return And(HaveField("Rect", rect), HaveField("Type", kind))
		}
		defaults := hostPaintCommands(dropdown)
		Expect(defaults).To(ContainElements(command(active, ui.PaintGradient), command(inner, ui.PaintGradient)))
		Expect(dropdown.Layout(layout, constraints)).To(Equal(size))
		commands := hostPaintCommands(dropdown)
		Expect(commands).To(ContainElements(command(active, ui.PaintShadow), command(inner, ui.PaintShadow)))
		Expect(commands).NotTo(ContainElement(And(HaveField("Rect", Or(Equal(active), Equal(inactive), Equal(inner))),
			HaveField("Type", Or(Equal(ui.PaintGradient), Equal(ui.PaintRect), Equal(ui.PaintRoundedRect))))))

		Expect(theme.SetDark(true)).To(Succeed())
		before := [2]partColors{dropdown.optionColors, dropdown.searchColors}
		measureErr := errors.New("search child layout failed")
		broken := *layout
		calls := 0
		broken.Measure = func(text, path string, px float32) (ui.Size, error) {
			calls++
			if calls == 4 { // Two options and the initial search size have been measured.
				return ui.Size{}, measureErr
			}
			return layout.Measure(text, path, px)
		}
		Expect(dropdown.Layout(&broken, constraints)).Error().To(MatchError(measureErr))
		Expect([2]partColors{dropdown.optionColors, dropdown.searchColors}).To(Equal(before))
		calls = 0
		Expect(dropdown.LayoutResolved(&broken, constraints, style)).Error().To(MatchError(measureErr))
		Expect([2]partColors{dropdown.optionColors, dropdown.searchColors}).To(Equal(before))
		Expect(dropdown.Layout(layout, constraints)).To(Equal(size))
		commands = hostPaintCommands(dropdown)
		fill := ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 255}
		for _, rect := range []ui.Rect{active, inactive} {
			Expect(commands).To(ContainElement(And(HaveField("Rect", rect), HaveField("Color", fill))))
		}
		Expect(commands).NotTo(ContainElement(command(inactive, ui.PaintShadow)))
		Expect(dropdown.LayoutResolved(layout, constraints, style)).To(Equal(size))
		Expect(hostPaintCommands(dropdown)).To(Equal(defaults))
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
		bounds := ui.Size{Width: 100, Height: 88}
		Expect(tabs.Layout(layout, ui.Constraints{Min: bounds, Max: bounds})).To(Equal(bounds))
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
			dropdown::part(option) { color: #a12; }
			dropdown::part(search) { color: var(--search-ink); background-color: #256; }
			dropdown:focus::part(search) { color: #def; }
		`, `:root { --search-ink: #753; }`, `:root { --search-ink: #864; } dropdown { color: #456; }`)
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
		Expect(hostPaintCommands(dropdown)).To(ContainElements(textStyle("Beta", 0x33, 18), textStyle("Beta", 0xaa, 18), textStyle(" ", 0xdd, 18)))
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
		Expect(paint.Commands()).To(ContainElements(
			And(textStyle("Al日", 0x88, 18), HaveField("Clip", Equal(new(ui.Rect{X: 15, Y: 46, Width: 45, Height: 14})))),
			And(HaveField("Type", ui.PaintRect), HaveField("Color", ui.Color{R: 0x22, G: 0x55, B: 0x66, A: 255})),
		))
		origin := dropdown.style.contentOrigin()
		origin.X += dropdown.inputRect.X + dropdown.style.Padding
		origin.Y += dropdown.inputRect.Y + dropdown.style.Padding
		composition := dropdown.input.composition
		translated := func(rect ui.Rect) ui.Rect {
			rect.X += origin.X
			rect.Y += origin.Y
			return rect
		}
		caret := composition.caret
		caret.Width = 1
		Expect(hostPaintCommands(dropdown)).To(ContainElements(
			And(HaveField("Rect", translated(composition.selection)), HaveField("Color", dropdown.style.SelectionColor)),
			And(HaveField("Rect", translated(composition.underline)), HaveField("Color", dropdown.style.TextColor)),
			And(HaveField("Rect", translated(caret)), HaveField("Color", dropdown.style.TextColor)),
		))
		area, ok := paint.TextInputArea(id)
		Expect(ok).To(BeTrue())
		Expect(area.Bounds).To(Equal(ui.Rect{X: 11, Y: 45, Width: 49, Height: 15}))
		_, ok = paint.TextInputArea(dropdown.SearchInput().ID())
		Expect(ok).To(BeFalse())

		writeThemeCSS(paths.dark, `:root { --search-ink: #975; } dropdown { padding: 8px; font-size: 22px; color: #567; }`)
		Expect(theme.Reload()).To(Succeed())
		Expect(dropdown.Layout(layout, constraints)).To(Equal(ui.Size{Width: 150, Height: 192}))
		Expect(hostPaintCommands(dropdown)).To(ContainElement(textStyle("Al日", 0x99, 22)))
		writeThemeCSS(paths.light, `:root { --search-ink: invalid; }`)
		writeThemeCSS(paths.dark, `:root { --search-ink: #a86; } dropdown { color: #678; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("light")))
		Expect(dropdown.Layout(layout, constraints)).To(Equal(ui.Size{Width: 150, Height: 192}))
		Expect(hostPaintCommands(dropdown)).To(ContainElement(textStyle("Al日", 0x99, 22)))
		Expect(theme.SetDark(false)).To(Succeed())
		Expect(dropdown.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(dropdown)).To(ContainElement(textStyle("Al日", 0x77, 18)))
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
