package widget

import (
	"errors"
	"os"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Fitted Tabs captions", func() {
	ginkgo.It("bounds an oversized selected underline to the second wrapped row", func() {
		style := DefaultStyle()
		style.Padding = 4
		state := NewTabState()
		state.Select("second")
		tabs := NewTabs("tabs", []TabItem{
			{ID: "first", Label: "First"}, {ID: "second", Label: "Second"},
		}, state, style, nil)
		paths := newFileThemePaths(`
			tabs::part(tab) { justify-content: center; }
			tabs::part(fill) { height: 100px; border-radius: 200px; margin: 0 3px 0 5px; background-color: #789; }
		`, "", "")
		Expect(paths.load(tabs)).Error().NotTo(HaveOccurred())
		layout := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 28, Height: 10}, nil
		}}
		Expect(tabs.Layout(layout, ui.Constraints{Max: ui.Size{Width: 55, Height: 150}})).Error().NotTo(HaveOccurred())
		Expect(tabs.tabRects).To(Equal([]ui.Rect{{Y: 4, Width: 36, Height: 18}, {Y: 22, Width: 36, Height: 18}}))
		var underlines []ui.PaintCommand
		for _, c := range hostPaintCommands(tabs) {
			if c.Color == (ui.Color{R: 0x77, G: 0x88, B: 0x99, A: 255}) {
				underlines = append(underlines, c)
			}
		}
		Expect(underlines).To(ConsistOf(And(
			HaveField("Type", ui.PaintRoundedRect),
			HaveField("Rect", ui.Rect{X: 5, Y: 22, Width: 28, Height: 18}),
			HaveField("RoundedRect.Radius", float32(9)),
		)))
	})

	ginkgo.It("opts in through the tab part without changing tab wrapping or selected panel routing", func() {
		style := DefaultStyle()
		style.Padding = 4
		var panelClicks int
		panel := NewButton("panel", "Panel", DefaultStyle(), func() { panelClicks++ })
		state := NewTabState()
		var selections []ui.ID
		tabs := NewTabs("tabs", []TabItem{
			{ID: "wide", Label: "ABCDEFGHIJ"}, {ID: "next", Label: "Next", Content: panel},
		}, state, style, func(id ui.ID) { selections = append(selections, id) })
		const decorations = `
			tabs::part(tab) { justify-content: end; padding: 1px 6px 3px 4px; color: #123; background-color: #456; }
			tabs::part(fill) { height: 3px; margin: 0 7px 0 5px; border-radius: 1.5px; background-color: #789; }
		`
		measured := make(map[string]int)
		var fitError error
		layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			measured[text]++
			if text == "ABCDE…" && fitError != nil {
				return ui.Size{}, fitError
			}
			return ui.Size{Width: float32(utf8.RuneCountInString(text)) * 7, Height: 10}, nil
		}}
		limits := ui.Constraints{Max: ui.Size{Width: 55, Height: 150}}
		legacy, err := tabs.Layout(layout, limits)
		Expect(err).NotTo(HaveOccurred())
		oldRects, oldPanel := tabs.tabRects, tabs.contentRect
		Expect(oldRects).To(Equal([]ui.Rect{{Y: 4, Width: 78, Height: 18}, {Y: 22, Width: 36, Height: 18}}))
		oldCommands := hostPaintCommands(tabs)
		Expect(oldCommands).To(ContainElement(HaveField("Text", "ABCDEFGHIJ")))

		paths := newFileThemePaths(decorations, "", "")
		theme, err := paths.load(tabs)
		Expect(err).NotTo(HaveOccurred())
		clear(measured)
		Expect(tabs.Layout(layout, limits)).To(Equal(legacy))
		Expect(tabs.tabRects).To(Equal(oldRects))
		Expect(tabs.contentRect).To(Equal(oldPanel))
		Expect(measured["ABCDEFGHIJ"]).To(Equal(1))
		Expect(measured["ABCDE…"]).To(Equal(1))
		Expect(measured["Panel"]).To(BeZero())
		root := ui.NewPaintContext(ui.Point{X: 2.75, Y: 3.125})
		tabs.Paint(root)
		underline := And(HaveField("Type", ui.PaintRoundedRect), HaveField("RoundedRect.Radius", float32(1.5)), HaveField("Color.R", uint8(0x77)))
		Expect(root.Commands()).To(ContainElements(
			And(HaveField("Text", "ABCDE…"), HaveField("Color.R", uint8(0x11)),
				HaveField("Rect", ui.Rect{X: 10, Y: 10, Width: 42, Height: 10}),
				HaveField("Clip", Equal(new(ui.Rect{X: 6.75, Y: 8.125, Width: 45, Height: 14})))),
			And(underline, HaveField("Rect", ui.Rect{X: 7.75, Y: 22.125, Width: 43, Height: 3})),
			And(HaveField("Type", ui.PaintRect), HaveField("Color.R", uint8(0x44)), HaveField("Rect.Y", float32(25.125))),
		))
		Expect(root.Commands()).NotTo(ContainElement(And(underline, HaveField("Rect.Y", float32(40.125)))))

		beforeFailure := hostPaintCommands(tabs)
		fitError = errors.New("failed ellipsis probe")
		Expect(tabs.Layout(layout, limits)).Error().To(And(MatchError(fitError), MatchError(ContainSubstring(`fit tab "wide"`))))
		Expect(hostPaintCommands(tabs)).To(Equal(beforeFailure))
		fitError = nil

		var router ui.Router
		Expect(router.Register(tabs)).To(Succeed())
		Expect(router.Register(panel)).To(Succeed())
		click := func(p ui.Point) {
			Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: tabs.ID(), Pointer: p})).To(BeTrue())
			Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: tabs.ID(), Pointer: p})).To(BeTrue())
		}
		click(ui.Point{X: 2, Y: 23})
		Expect(state.Selected()).To(Equal(ui.ID("next")))
		Expect(selections).To(Equal([]ui.ID{"next"}))
		Expect(tabs.Layout(layout, limits)).Error().NotTo(HaveOccurred())
		Expect(tabs.contentRect.Y).To(Equal(oldPanel.Y))
		Expect(hostPaintCommands(tabs)).To(ContainElements(
			HaveField("Text", "Panel"), And(underline, HaveField("Rect.Y", float32(37))),
		))
		Expect(hostPaintCommands(tabs)).NotTo(ContainElement(And(underline, HaveField("Rect.Y", float32(19)))))
		click(ui.Point{X: 2, Y: oldPanel.Y + 2})
		Expect(panelClicks).To(Equal(1))
		Expect(router.Focus(tabs.ID())).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "ArrowLeft"})).To(BeTrue())
		Expect(selections).To(Equal([]ui.ID{"next", "wide"}))
		Expect(tabs.LayoutResolved(layout, limits, style)).To(Equal(legacy))
		Expect(hostPaintCommands(tabs)).To(Equal(oldCommands))

		// Neither host alignment nor fill geometry enables a fitted tab.
		Expect(os.WriteFile(paths.base, []byte(`
			tabs { justify-content: center; }
			tabs::part(tab) { padding: 1px 6px 3px 4px; }
			tabs::part(fill) { height: 3px; background-color: #789; }
		`), 0o600)).To(Succeed())
		Expect(theme.Reload()).To(Succeed())
		clear(measured)
		Expect(tabs.Layout(layout, limits)).To(Equal(legacy))
		Expect(hostPaintCommands(tabs)).To(Equal(oldCommands))
		Expect(measured["ABCDE…"]).To(BeZero())

		// Alignment is sufficient; a fill is optional.
		Expect(os.WriteFile(paths.base, []byte(`tabs::part(tab) { justify-content: start; }`), 0o600)).To(Succeed())
		Expect(theme.Reload()).To(Succeed())
		Expect(tabs.Layout(layout, limits)).To(Equal(legacy))
		Expect(hostPaintCommands(tabs)).To(ContainElement(HaveField("Text", "ABCDE…")))
		Expect(hostPaintCommands(tabs)).NotTo(ContainElement(underline))
	})
})
