package widget

import (
	"errors"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type partLayoutElement interface {
	ui.Element
	LayoutResolved(*ui.LayoutContext, ui.Constraints, Style) (ui.Size, error)
}

func expectPartColorLayoutCommit(element partLayoutElement, colors func() []partColors) {
	ginkgo.GinkgoHelper()
	paths := newFileThemePaths(`
		list, tree, data-table { font-size: var(--size); }
		list::part(row), tree::part(row), data-table::part(header), data-table::part(cell) {
			color: var(--ink); background-color: var(--ink);
		}
	`, `:root { --ink: #123; --size: 16px; }`, `:root { --ink: #456; --size: 20px; }`)
	theme, err := paths.load(element)
	Expect(err).NotTo(HaveOccurred())
	constraints := ui.Constraints{Max: ui.Size{Width: 250, Height: 150}}
	measureErr := errors.New("test measurement failure")
	brokenLayout := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
		return ui.Size{}, measureErr
	}}
	checkColors := func(want partColors) {
		ginkgo.GinkgoHelper()
		Expect(colors()).To(HaveEach(want))
	}
	light := ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}
	dark := ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}
	Expect(element.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
	committed := partColors{text: light, fill: light, hasText: true, hasFill: true}
	checkColors(committed)
	Expect(theme.SetDark(true)).To(Succeed())
	Expect(element.Layout(brokenLayout, constraints)).Error().To(MatchError(measureErr))
	checkColors(committed)

	explicit := DefaultStyle()
	explicit.FontSize = 24
	Expect(element.LayoutResolved(brokenLayout, constraints, explicit)).Error().To(MatchError(measureErr))
	checkColors(committed)
	Expect(element.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
	checkColors(partColors{text: dark, fill: dark, hasText: true, hasFill: true})
	Expect(element.LayoutResolved(nil, constraints, explicit)).Error().NotTo(HaveOccurred())
	checkColors(partColors{})
}

var _ = ginkgo.Describe("File themes on List rows", func() {
	ginkgo.It("keeps the last committed row colors when either layout mode fails", func() {
		list := NewList("items", []string{"First"}, NewListState(), DefaultStyle(), nil)
		expectPartColorLayoutCommit(list, func() []partColors { return []partColors{list.rowColors} })
	})

	ginkgo.It("lays out the host and shared row colors from one palette and keeps both after a rejected reload", func() {
		state := NewListState()
		state.Select(0)
		list := NewList("items", []string{"First", "Other"}, state, DefaultStyle(), nil)
		list.SetStyleClasses("dense")
		paths := newFileThemePaths(`
			list { color: #123; selection-color: #345; }
			list#items.dense:hover:focus:active:disabled::part(row) { color: var(--ink); }
		`, `:root { --ink: #456; }`, `:root { --ink: #567; }`)
		theme, err := paths.load(list)
		Expect(err).NotTo(HaveOccurred())
		constraints := ui.Constraints{Max: ui.Size{Width: 250, Height: 150}}
		layout := func() {
			ginkgo.GinkgoHelper()
			Expect(list.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		}
		textWithRed := func(label string, red uint8) OmegaMatcher {
			return And(HaveField("Type", ui.PaintText), HaveField("Text", label), HaveField("Color.R", red))
		}
		checkText := func(red uint8) {
			ginkgo.GinkgoHelper()
			Expect(hostPaintCommands(list)).To(ContainElements(textWithRed("First", red), textWithRed("Other", red)))
		}
		list.SetStateMetadata(ui.StateMetadata{Hover: true, Focus: true, Active: true})
		layout()
		checkText(0x11) // A partial host state must not match the part rule.
		list.SetStateMetadata(ui.StateMetadata{Hover: true, Focus: true, Active: true, Disabled: true})
		layout()
		checkText(0x44)
		Expect(hostPaintCommands(list)).To(ContainElement(And(HaveField("Type", ui.PaintRect), HaveField("Color.R", uint8(0x33)))))

		Expect(theme.SetDark(true)).To(Succeed())
		checkText(0x44) // Painting does not resolve a new theme frame.
		layout()
		checkText(0x55)

		writeThemeCSS(paths.light, `:root { --ink: invalid; }`)
		writeThemeCSS(paths.dark, `:root { --ink: #678; } list { padding: 8px; }`)
		before := hostPaintCommands(list)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("light")))
		layout()
		Expect(hostPaintCommands(list)).To(Equal(before))
		Expect(theme.SetDark(false)).To(Succeed())
		layout()
		checkText(0x44)

		writeThemeCSS(paths.light, `:root { --ink: #456; }`)
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(theme.Reload()).To(Succeed())
		layout()
		checkText(0x66)
		Expect(list.style.Padding).To(Equal(float32(8)))
		Expect(state.Selected()).To(Equal(0))
	})
})
