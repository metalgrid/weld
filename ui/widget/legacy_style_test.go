package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Detached button styles", func() {
	constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}

	ginkgo.It("uses the current sheet, classes, state and inline declarations at each layout", func() {
		first, err := ui.ParseStyleSheet(`.primary { padding: 2; color: red; }`)
		Expect(err).NotTo(HaveOccurred())
		second, err := ui.ParseStyleSheet(`
			button { padding: 1; color: black; }
			.primary { padding: 4; color: blue; }
			.primary:hover { padding: 6; color: green; }
		`)
		Expect(err).NotTo(HaveOccurred())
		button := NewButton("save", "Save", DefaultStyle(), nil)
		measures := 0
		context := &ui.LayoutContext{StyleSheet: first, Measure: func(_, _ string, _ float32) (ui.Size, error) {
			measures++
			return ui.Size{Width: 10, Height: 12}, nil
		}}
		expectLayout := func(padding float32, color ui.Color) {
			ginkgo.GinkgoHelper()
			Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: 10 + 2*padding, Height: 12 + 2*padding}))
			Expect(hostPaintCommands(button)).To(ContainElement(And(
				HaveField("Type", ui.PaintText),
				HaveField("Color", color),
				HaveField("Rect", ui.Rect{X: padding, Y: padding, Width: 10, Height: 12}),
			)))
		}

		button.SetStyleClasses("primary")
		expectLayout(2, ui.Color{R: 255, A: 255})
		context.StyleSheet = second
		expectLayout(4, ui.Color{B: 255, A: 255})
		button.SetStateMetadata(ui.StateMetadata{Hover: true})
		expectLayout(6, ui.Color{G: 128, A: 255})
		button.SetStyleClasses("other")
		expectLayout(1, ui.Color{A: 255})
		button.SetInlineStyle("padding: 7; color: white")
		expectLayout(7, ui.Color{R: 255, G: 255, B: 255, A: 255})
		lastPaint, lastMeasures := hostPaintCommands(button), measures

		ginkgo.By("rejecting even shadowed and unused stylesheet values before inline validation or measurement")
		invalid, err := ui.ParseStyleSheet(`
			button { padding: shadowed; }
			#save { padding: 3; }
			.unused { font-size: unused; }
		`)
		Expect(err).NotTo(HaveOccurred())
		context.StyleSheet = invalid
		button.SetInlineStyle("padding: invalid-inline")
		Expect(button.Layout(context, constraints)).Error().To(MatchError(And(
			HavePrefix(`widget: invalid stylesheet for "save":`),
			ContainSubstring(`style: padding: invalid number "shadowed"`),
			ContainSubstring(`style: font-size: invalid number "unused"`),
			Not(ContainSubstring("invalid-inline")),
		)))
		context.StyleSheet = second
		Expect(button.Layout(context, constraints)).Error().To(MatchError(
			`widget: invalid inline style for "save": style: padding: invalid number "invalid-inline"`))
		Expect(measures).To(Equal(lastMeasures))
		Expect(hostPaintCommands(button)).To(Equal(lastPaint))

		ginkgo.By("recovering with corrected inputs and dropping overrides when removed")
		button.SetInlineStyle("padding: 3")
		expectLayout(3, ui.Color{A: 255})
		button.SetInlineStyle("")
		context.StyleSheet = nil
		expectLayout(DefaultStyle().Padding, DefaultStyle().TextColor)
	})

	ginkgo.It("applies background effects by origin without changing the constructor or earlier paint", func() {
		defaults := DefaultStyle()
		tile := ui.NineTile{Path: "panel.png", Slice: ui.Edges{Left: 1}}
		defaults.Background = new(tile)
		button := NewButton("save", "Save", defaults, nil)
		sliceSheet, err := ui.ParseStyleSheet(`button { background-slice-left: 3; }`)
		Expect(err).NotTo(HaveOccurred())
		clearSheet, err := ui.ParseStyleSheet(`button { background: none; margin-left: 3; }`)
		Expect(err).NotTo(HaveOccurred())
		context := &ui.LayoutContext{StyleSheet: sliceSheet, Measure: func(_, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 10, Height: 12}, nil
		}}

		Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: 26, Height: 28}))
		firstPaint := hostPaintCommands(button)
		Expect(firstPaint[0].Type).To(Equal(ui.PaintNineTile))
		Expect(firstPaint[0].NineTile).To(Equal(&ui.NineTile{Path: "panel.png", Slice: ui.Edges{Left: 3}}))
		Expect(defaults.Background).To(Equal(&tile))

		context.StyleSheet = clearSheet
		button.SetInlineStyle("gradient: linear-gradient(to right, #123, #456)")
		Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: 29, Height: 28}))
		gradientPaint := hostPaintCommands(button)
		Expect(gradientPaint[0].Type).To(Equal(ui.PaintGradient))
		Expect(gradientPaint[0].Rect).To(Equal(ui.Rect{X: 3, Width: 26, Height: 28}))
		Expect(gradientPaint[0].Gradient).To(Equal(ui.Gradient{
			From:      ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255},
			To:        ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255},
			Direction: ui.GradientToRight,
		}))

		button.SetInlineStyle("")
		context.StyleSheet = nil
		Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: 26, Height: 28}))
		Expect(hostPaintCommands(button)[0].NineTile).To(Equal(&tile))
		Expect(firstPaint[0].NineTile.Slice.Left).To(Equal(float32(3)))
	})
})
