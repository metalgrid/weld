package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Button style lifecycle", func() {
	constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}

	ginkgo.It("keeps the last good layout across a failed reload and restores defaults when rules are removed", func() {
		button := NewButton("save", "Save", DefaultStyle(), nil)
		button.SetStyleClasses("primary")
		paths := newFileThemePaths(`.primary { padding: 2px; color: #f00; }`, "", "")
		theme, err := paths.load(button)
		Expect(err).NotTo(HaveOccurred())
		measures := 0
		context := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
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

		expectLayout(2, ui.Color{R: 255, A: 255})
		writeThemeCSS(paths.base, `
			button { padding: 1px; color: #000; }
			.primary { padding: 4px; color: #00f; }
			.primary:hover { padding: 6px; color: #008000; }
		`)
		Expect(theme.Reload()).To(Succeed())
		expectLayout(4, ui.Color{B: 255, A: 255})
		button.SetStateMetadata(ui.StateMetadata{Hover: true})
		expectLayout(6, ui.Color{G: 128, A: 255})
		lastPaint, lastMeasures := hostPaintCommands(button), measures

		ginkgo.By("rejecting shadowed and unused invalid declarations before they can affect layout")
		for _, invalid := range []struct{ css, property string }{
			{`button { padding: invalid; } #save { padding: 3px; }`, "padding"},
			{`.unused { font-size: invalid; }`, "font-size"},
		} {
			writeThemeCSS(paths.base, invalid.css)
			Expect(theme.Reload()).To(MatchError(ContainSubstring(`invalid value for property "` + invalid.property + `"`)))
			Expect(measures).To(Equal(lastMeasures))
			Expect(hostPaintCommands(button)).To(Equal(lastPaint))
		}
		expectLayout(6, ui.Color{G: 128, A: 255})

		writeThemeCSS(paths.base, `#save { padding: 3px; color: #000; }`)
		Expect(theme.Reload()).To(Succeed())
		expectLayout(3, ui.Color{A: 255})
		writeThemeCSS(paths.base, "")
		Expect(theme.Reload()).To(Succeed())
		expectLayout(DefaultStyle().Padding, DefaultStyle().TextColor)
	})

	ginkgo.It("keeps typed nine-tiles ahead of CSS gradients and owns resolved and recorded backgrounds", func() {
		defaults := DefaultStyle()
		tile := ui.NineTile{Path: "panel.png", Slice: ui.Edges{Left: 3}}
		defaults.Background = new(tile)
		button := NewButton("save", "Save", defaults, nil)
		paths := newFileThemePaths(`button { margin-left: 3px; gradient: linear-gradient(to right, #123, #456); }`, "", "")
		theme, err := paths.load(button)
		Expect(err).NotTo(HaveOccurred())
		context := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 10, Height: 12}, nil
		}}

		Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: 29, Height: 28}))
		firstPaint := hostPaintCommands(button)
		Expect(firstPaint[0].Type).To(Equal(ui.PaintNineTile))
		Expect(firstPaint[0].NineTile).To(Equal(&tile))
		Expect(defaults.Background).To(Equal(&tile))

		preview, err := theme.HostStyle(button)
		Expect(err).NotTo(HaveOccurred())
		preview.Background = nil
		Expect(button.LayoutResolved(context, constraints, preview)).To(Equal(ui.Size{Width: 29, Height: 28}))
		gradientPaint := hostPaintCommands(button)
		Expect(gradientPaint[0].Type).To(Equal(ui.PaintGradient))
		Expect(gradientPaint[0].Rect).To(Equal(ui.Rect{X: 3, Width: 26, Height: 28}))
		Expect(gradientPaint[0].Gradient).To(Equal(ui.Gradient{
			From:      ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255},
			To:        ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255},
			Direction: ui.GradientToRight,
		}))

		writeThemeCSS(paths.base, "")
		Expect(theme.Reload()).To(Succeed())
		Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: 26, Height: 28}))
		Expect(firstPaint[0].NineTile).To(Equal(&tile))
		firstPaint[0].NineTile.Slice.Left = 99
		Expect(hostPaintCommands(button)[0].NineTile).To(Equal(&tile))
		Expect(defaults.Background).To(Equal(&tile))
	})
})
