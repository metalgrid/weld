package widget

import (
	"errors"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File themes on RadioGroup", func() {
	ginkgo.It("paints shared option colors from the exact group state without restyling the radio marks", func() {
		state := NewRadioGroupState()
		state.Select("one")
		group := NewRadioGroup("choices", []RadioOption{{ID: "one", Label: "One"}, {ID: "two", Label: "Two"}},
			state, DefaultStyle(), nil)
		paths := newFileThemePaths(`
			radio-group { color: #123; background-color: #234; selection-color: #345; }
			radio-group#choices:hover:focus:active:disabled::part(option) {
				color: #456; background-color: var(--fill); font-size: 80px;
			}
			radio-group:checked::part(option), radio::part(option) { color: #fff; }
		`, `:root { --fill: #567; }`, `:root { --fill: transparent; }`)
		theme, err := paths.load(group)
		Expect(err).NotTo(HaveOccurred())
		constraints := ui.Constraints{Max: ui.Size{Width: 180, Height: 100}}
		group.SetStateMetadata(ui.StateMetadata{Hover: true, Focus: true, Active: true})
		size, err := group.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		textWithRed := func(label string, red uint8) OmegaMatcher {
			return And(HaveField("Text", label), HaveField("Color.R", red))
		}
		Expect(hostPaintCommands(group)).To(ContainElements(textWithRed("One", 0x11), textWithRed("Two", 0x11)))
		group.SetStateMetadata(ui.StateMetadata{Hover: true, Focus: true, Active: true, Disabled: true})
		Expect(group.Layout(nil, constraints)).To(Equal(size))
		commands := hostPaintCommands(group)
		Expect(commands).To(ContainElements(textWithRed("One", 0x44), textWithRed("Two", 0x44),
			textWithRed("●", 0x33), textWithRed("○", 0x11)))
		fill := ui.Color{R: 0x55, G: 0x66, B: 0x77, A: 255}
		for _, row := range group.rowRects {
			Expect(commands).To(ContainElement(And(HaveField("Rect", row), HaveField("Color", fill))))
		}
		row := group.rowRects[1]
		clip := ui.Rect{X: row.X, Y: row.Y, Width: row.Width, Height: 2}
		paint := ui.NewPaintContext(ui.Point{})
		paint.SetClip(clip)
		group.Paint(paint)
		Expect(paint.Commands()).To(ContainElement(And(HaveField("Color", fill), HaveField("Clip", new(clip)))))
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(hostPaintCommands(group)).To(Equal(commands))
		broken := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
			return ui.Size{}, errors.New("radio measurement failed")
		}}
		Expect(group.Layout(broken, constraints)).Error().To(MatchError(ContainSubstring("radio measurement failed")))
		Expect(group.optionColors.fill).To(Equal(fill))
		Expect(group.Layout(nil, constraints)).To(Equal(size))
		Expect(hostPaintCommands(group)).To(HaveLen(len(commands) - len(group.radios)))
		Expect(hostPaintCommands(group)).To(ContainElements(textWithRed("Two", 0x44), textWithRed("●", 0x33)))
		explicit := DefaultStyle()
		explicit.TextColor = ui.Color{R: 99, A: 255}
		Expect(group.LayoutResolved(nil, constraints, explicit)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(group)).To(ContainElements(textWithRed("One", 99), textWithRed("Two", 99)))
		Expect(group.optionColors).To(BeZero())
	})

	ginkgo.It("styles and clips owned options with the host layout while preserving selection", func() {
		state := NewRadioGroupState()
		state.Select("one")
		var selections []ui.ID
		group := NewRadioGroup("choices", []RadioOption{{ID: "one", Label: "One"}, {ID: "two", Label: "Two"}},
			state, DefaultStyle(), func(id ui.ID) { selections = append(selections, id) })
		group.SetStyleClasses("compact")
		group.radios[1].SetInlineStyle("color: bogus")
		layout := &ui.LayoutContext{Measure: func(_, _ string, px float32) (ui.Size, error) {
			return ui.Size{Width: 12, Height: px}, nil
		}}
		constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 100}}
		Expect(group.Layout(layout, constraints)).Error().To(MatchError(ContainSubstring(`invalid inline style for "two"`)))
		group.SetInlineStyle("padding: bogus")
		sheet, err := ui.ParseStyleSheet(`radio-group, radio { font-size: bogus; }`)
		Expect(err).NotTo(HaveOccurred())
		layout.StyleSheet = sheet

		paths := newFileThemePaths(`
			radio-group#choices.compact { margin: 4px 1px 2px 2px; padding: 3px; indicator-size: 20px; gap: 5px;
				font-size: 14px; color: #123; background-color: #234; selection-color: #345; }
			radio-group#choices.compact:focus { color: #456; }
			radio-group#choices.compact:disabled { color: #567; }
			radio#two, radio:active, radio:checked { font-size: 80px; color: #fff; selection-color: #fff; }
		`, "", `radio-group#choices.compact { selection-color: #678; }`)
		theme, err := paths.load(group)
		Expect(err).NotTo(HaveOccurred())
		textStyle := func(label string, red uint8, px float32) OmegaMatcher {
			return And(HaveField("Text", label), HaveField("Color.R", red), HaveField("FontSize", px))
		}
		Expect(group.Layout(layout, constraints)).To(Equal(ui.Size{Width: 52, Height: 64}))
		Expect(hostPaintCommands(group)).To(ConsistOf(
			And(HaveField("Color.R", uint8(0x22)), HaveField("Rect", ui.Rect{X: 2, Y: 4, Width: 49, Height: 58})),
			textStyle("●", 0x33, 14), textStyle("One", 0x11, 14),
			And(textStyle("○", 0x11, 14), HaveField("Rect", ui.Rect{X: 8, Y: 36, Width: 20, Height: 20})), textStyle("Two", 0x11, 14),
		))

		tight := ui.Constraints{Max: ui.Size{Width: 100, Height: 43}}
		Expect(group.Layout(layout, tight)).To(Equal(ui.Size{Width: 52, Height: 43}))
		paint := ui.NewPaintContext(ui.Point{})
		paint.SetClip(ui.Rect{X: 35, Y: 34, Width: 10, Height: 20})
		group.Paint(paint)
		Expect(paint.Commands()).To(ContainElement(And(textStyle("Two", 0x11, 14),
			HaveField("Clip", Equal(new(ui.Rect{X: 35, Y: 34, Width: 10, Height: 7}))))))

		Expect(group.Layout(layout, constraints)).To(Equal(ui.Size{Width: 52, Height: 64}))
		var router ui.Router
		Expect(router.Register(group)).To(Succeed())
		down := ui.Event{Type: ui.EventPointerDown, Target: group.ID(), Pointer: ui.Point{X: 20, Y: 40}}
		up := ui.Event{Type: ui.EventPointerUp, Target: group.ID(), Pointer: down.Pointer}
		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Focused()).To(Equal(group.ID()))
		Expect(group.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(group)).To(ContainElements(textStyle("One", 0x44, 14), textStyle("Two", 0x44, 14)))
		Expect(router.Route(up)).To(BeTrue())
		Expect(state.Selected()).To(Equal(ui.ID("two")))
		Expect(paintedText(hostPaintCommands(group))).To(Equal([]string{"○", "One", "●", "Two"}))

		Expect(router.SetDisabled(group.ID(), true)).To(Succeed())
		Expect(group.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(group)).To(ContainElement(textStyle("Two", 0x55, 14)))
		key := ui.Event{Type: ui.EventKeyDown, Key: "ArrowUp", Target: group.ID()}
		Expect(router.Route(key)).To(BeFalse())
		Expect(router.SetDisabled(group.ID(), false)).To(Succeed())

		Expect(theme.SetDark(true)).To(Succeed())
		Expect(group.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(hostPaintCommands(group)).To(ContainElement(textStyle("●", 0x66, 14)))
		writeThemeCSS(paths.dark, `radio-group#choices.compact { font-size: 22px; selection-color: #789; }`)
		Expect(theme.Reload()).To(Succeed())
		Expect(group.Layout(layout, constraints)).To(Equal(ui.Size{Width: 54, Height: 68}))
		Expect(hostPaintCommands(group)).To(ContainElement(textStyle("●", 0x77, 22)))
		Expect(state.Selected()).To(Equal(ui.ID("two")))
		Expect(router.Route(key)).To(BeTrue())
		Expect(state.Selected()).To(Equal(ui.ID("one")))
		Expect(selections).To(Equal([]ui.ID{"two", "one"}))
		Expect(paintedText(hostPaintCommands(group))).To(Equal([]string{"●", "One", "○", "Two"}))
	})
})
