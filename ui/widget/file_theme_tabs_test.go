package widget

import (
	"errors"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File themes on Tabs", func() {
	ginkgo.It("styles the tab bar and preserves each panel's own layout and style", func() {
		state := NewTabState()
		first := NewLabel("first-panel", "First panel", DefaultStyle())
		second := NewLabel("second-panel", "Second panel", DefaultStyle())
		var selections []ui.ID
		tabs := NewTabs("tabs", []TabItem{
			{ID: "first", Label: "One", Content: first},
			{ID: "second", Label: "Two", Content: second},
		}, state, DefaultStyle(), func(id ui.ID) { selections = append(selections, id) })
		firstTheme := newFileThemePaths(`label { color: #789; }`, "", "")
		Expect(firstTheme.load(first)).Error().NotTo(HaveOccurred())
		measureErr := errors.New("second panel measurement failed")
		failSecondPanel := true
		secondPanelMeasurements := 0
		layout := &ui.LayoutContext{Measure: func(text, _ string, size float32) (ui.Size, error) {
			if text == "Second panel" {
				secondPanelMeasurements++
				if failSecondPanel {
					return ui.Size{}, measureErr
				}
			}
			return ui.Size{Width: size, Height: size}, nil
		}}
		constraints := ui.Constraints{Max: ui.Size{Width: 250, Height: 150}}
		paths := newFileThemePaths(`
			tabs#tabs { margin: 3px; padding: 4px; font-size: 20px; color: #123;
				background-color: #234; selection-color: #345; }
			tabs#tabs:focus { color: #456; }
			tabs#tabs:focus::part(tab) { color: #567; background-color: #abc; }
			label { color: #fff; }
		`, "", "")
		Expect(paths.load(tabs)).Error().NotTo(HaveOccurred())
		explicit := DefaultStyle()
		explicit.TextColor = ui.Color{R: 99, A: 255}
		Expect(tabs.LayoutResolved(layout, constraints, explicit)).Error().NotTo(HaveOccurred())
		Expect(tabs.Layout(layout, constraints)).To(Equal(ui.Size{Width: 62, Height: 70}))
		textColor := func(text string, red uint8) OmegaMatcher {
			return And(HaveField("Type", ui.PaintText), HaveField("Text", text), HaveField("Color.R", red))
		}
		Expect(hostPaintCommands(tabs)).To(ContainElements(
			textColor("One", 0x11),
			And(textColor("First panel", 0x77), HaveField("Clip", Equal(new(ui.Rect{X: 3, Y: 35, Width: 56, Height: 32})))),
			And(HaveField("Color.R", uint8(0x33)), HaveField("Rect", ui.Rect{X: 3, Y: 7, Width: 28, Height: 28})),
		))
		Expect(hostPaintCommands(tabs)).NotTo(ContainElement(HaveField("Text", "Second panel")))

		var router ui.Router
		Expect(router.Register(tabs)).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: tabs.ID(), Pointer: ui.Point{X: 5, Y: 9}})).To(BeTrue())
		Expect(tabs.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		partFill := And(HaveField("Type", ui.PaintRect), HaveField("Color.R", uint8(0xaa)))
		Expect(hostPaintCommands(tabs)).To(ContainElements(textColor("One", 0x55), textColor("Two", 0x55)))
		Expect(hostPaintCommands(tabs)).To(ContainElements(
			And(partFill, HaveField("Rect", ui.Rect{X: 3, Y: 7, Width: 28, Height: 28})),
			And(partFill, HaveField("Rect", ui.Rect{X: 31, Y: 7, Width: 28, Height: 28})),
		))
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: tabs.ID(), Pointer: ui.Point{X: 5, Y: 9}})).To(BeTrue())
		Expect(secondPanelMeasurements).To(BeZero(), "hidden panel must not be measured by either layout path")
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "ArrowRight"})).To(BeTrue())
		Expect(state.Selected()).To(Equal(ui.ID("second")))
		Expect(selections).To(Equal([]ui.ID{"first", "second"}))
		panelError := And(MatchError(ContainSubstring(`layout tab content "second"`)), MatchError(measureErr))
		Expect(tabs.Layout(layout, constraints)).Error().To(panelError)
		Expect(hostPaintCommands(tabs)).To(ContainElements(textColor("Two", 0x55), partFill))
		Expect(tabs.LayoutResolved(layout, constraints, explicit)).Error().To(panelError)
		Expect(hostPaintCommands(tabs)).To(ContainElements(textColor("Two", 0x55), partFill))
		Expect(secondPanelMeasurements).To(Equal(2))

		secondTheme := newFileThemePaths(`label { color: #abc; }`, "", "")
		Expect(secondTheme.load(second)).Error().NotTo(HaveOccurred())
		failSecondPanel = false
		Expect(tabs.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(tabs)).To(ContainElement(textColor("Second panel", 0xaa)))
		Expect(hostPaintCommands(tabs)).NotTo(ContainElement(HaveField("Text", "First panel")))

		Expect(tabs.LayoutResolved(layout, constraints, explicit)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(tabs)).To(ContainElements(textColor("Two", 99), textColor("Second panel", 0xaa)))
		Expect(hostPaintCommands(tabs)).NotTo(ContainElement(partFill))
		Expect(tabs.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(tabs)).To(ContainElements(textColor("Two", 0x55), partFill))
	})
})
