package widget

import (
	_ "embed"
	"encoding/json/v2"
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

//go:embed testdata/prism-light.css
var testPrismLightCSS string

//go:embed testdata/prism-dark.css
var testPrismDarkCSS string

func effectPaintCommands(element ui.Element) []ui.PaintCommand {
	paint := ui.NewPaintContext(ui.Point{})
	element.Paint(paint)
	return paint.Commands()
}

var _ = ginkgo.Describe("File theme effects", func() {
	constraints := ui.Constraints{Max: ui.Size{Width: 480, Height: 240}}

	ginkgo.It("preserves Gallery control layout and paint across palettes and checked states", func() {
		style := DefaultStyle()
		slider := NewSliderState()
		slider.SetValue(25)
		toggle := NewSwitchState()
		controls := []ui.Element{
			NewLabel("gallery-label", "Reference controls", style),
			NewSlider("gallery-slider", slider, 0, 100, 1, style, nil),
			NewSwitch("gallery-switch", "Enabled", toggle, style, nil),
			NewProgressBar("gallery-progress", 0.65, style),
			NewDataTable("gallery-table", []string{"Name", "Status"}, [][]string{{"Alpha", "Active"}, {"Beta", "Idle"}}, style),
		}
		// File themes declare switch part colors separately from the host CSS.
		const lightParts = `
			#gallery-switch::part(track) { background-color: #e0ebfaff; }
			#gallery-switch:checked::part(track) { background-color: #2d5fd2ff; }
			#gallery-switch::part(thumb) { background-color: #182030ff; }
		`
		const darkParts = `
			#gallery-switch::part(track) { background-color: #17202eff; }
			#gallery-switch:checked::part(track) { background-color: #294b7aff; }
			#gallery-switch::part(thumb) { background-color: #eef2ffff; }
		`
		theme, err := newFileThemePaths("", testPrismLightCSS+lightParts, testPrismDarkCSS+darkParts).load(controls...)
		Expect(err).NotTo(HaveOccurred())

		for _, name := range []string{"light", "dark", "light"} {
			// Recorded from the old stylesheet-based controls at e967495.
			data, err := os.ReadFile(filepath.Join("testdata", "gallery-"+name+".json"))
			Expect(err).NotTo(HaveOccurred())
			var expected map[string]struct {
				Size     ui.Size
				Commands []ui.PaintCommand
			}
			Expect(json.Unmarshal(data, &expected, json.RejectUnknownMembers(true))).To(Succeed())

			Expect(theme.SetDark(name == "dark")).To(Succeed())

			for _, checked := range []bool{false, true} {
				toggle.SetChecked(checked)
				for _, control := range controls {
					key := string(control.ID())
					if checked && control.ID() == "gallery-switch" {
						key += "-checked"
					}
					Expect(expected).To(HaveKey(key))
					want := expected[key]
					size, err := control.Layout(nil, constraints)
					Expect(err).NotTo(HaveOccurred())
					Expect(size).To(Equal(want.Size), "%s layout for %s", name, key)
					Expect(effectPaintCommands(control)).To(Equal(want.Commands), "%s paint for %s", name, key)
				}
			}
		}
	})

	ginkgo.It("lets none clear constructor effects without losing their defaults on subsequent reloads", func() {
		style := DefaultStyle()
		style.Gradient = &ui.Gradient{From: style.BackgroundColor, To: style.SelectionColor}
		style.Shadow = &ui.Shadow{Offset: ui.Point{X: -2}, Blur: 3, Spread: 1}
		style.ShadowColor = ui.Color{A: 40}
		button := NewButton("save", "Save", style, nil)
		paths := newFileThemePaths("", `button { shadow-color: #01020304; }`, `button { gradient: none; shadow: none; }`)
		theme, err := paths.load(button)
		Expect(err).NotTo(HaveOccurred())

		withEffects, err := button.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(button.style.Gradient).To(Equal(style.Gradient))
		Expect(button.style.Shadow).To(Equal(style.Shadow))
		Expect(button.style.ShadowColor).To(Equal(ui.Color{R: 1, G: 2, B: 3, A: 4}))
		Expect(theme.SetDark(true)).To(Succeed())
		withoutEffects, err := button.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(withoutEffects.Width).To(BeNumerically("<", withEffects.Width))
		Expect(effectPaintCommands(button)).NotTo(ContainElement(HaveField("Type", Or(Equal(ui.PaintGradient), Equal(ui.PaintShadow)))))

		writeThemeCSS(paths.dark, "")
		Expect(theme.Reload()).To(Succeed())
		Expect(button.Layout(nil, constraints)).To(Equal(withEffects))
		Expect(button.style.Gradient).To(Equal(style.Gradient))
		Expect(button.style.Shadow).To(Equal(style.Shadow))
		Expect(button.style.ShadowColor).To(Equal(style.ShadowColor))
	})

	ginkgo.It("keeps typed shadow outsets and gradient under CSS border and glow", func() {
		style := DefaultStyle()
		style.Margin = ui.Edges{Top: 1, Left: 3}
		style.BorderRadius = 6
		style.Gradient = &ui.Gradient{From: style.BackgroundColor, To: style.SelectionColor, Direction: ui.GradientToRight}
		style.Shadow = &ui.Shadow{Offset: ui.Point{Y: 1}, Blur: 2}
		style.ShadowColor = ui.Color{A: 40}
		button := NewButton("save", "X", style, nil)
		_, err := newFileThemePaths(`
			button { width: 48px; height: 24px; border-width: 2px; border-color: #abc; }
			button::part(shadow) { background-color: #abc; height: 1px; }
			button::part(glow) { background-color: #def; }
		`, "", "").load(button)
		Expect(err).NotTo(HaveOccurred())
		Expect(button.Layout(nil, constraints)).To(Equal(ui.Size{Width: 55, Height: 29}))
		commands := effectPaintCommands(button)
		Expect(commands).To(HaveLen(7))
		Expect(commands[0]).To(And(
			HaveField("Type", ui.PaintShadow), HaveField("Color", style.ShadowColor),
			HaveField("Rect", ui.Rect{X: 5, Y: 2, Width: 48, Height: 24}),
			HaveField("Clip", new(ui.Rect{X: 3, Y: 1, Width: 52, Height: 28})),
		))
		Expect(commands[1]).To(And(HaveField("Type", ui.PaintShadow), HaveField("Shadow.Blur", float32(1))))
		Expect(commands[2]).To(And(HaveField("Type", ui.PaintShadow), HaveField("Shadow.Blur", float32(4))))
		Expect(commands[5]).To(And(
			HaveField("Type", ui.PaintGradient), HaveField("Gradient", *style.Gradient),
			HaveField("Rect", ui.Rect{X: 7, Y: 4, Width: 44, Height: 20}),
			HaveField("RoundedRect.Radius", float32(4)),
		))

		viewport := ui.Rect{X: 4, Y: 1, Width: 50, Height: 26}
		ctx := ui.NewPaintContext(ui.Point{})
		ctx.SetClip(viewport)
		button.Paint(ctx)
		clipped := ctx.Commands()
		Expect(clipped).To(HaveLen(6))
		// The typed host shadow retains its outset even though it crosses the viewport.
		Expect(clipped[0]).To(Equal(commands[0]))
		// The part shadow fits exactly; only the larger glow is omitted.
		part := commands[1]
		Expect(part.Bounds()).To(Equal(viewport))
		part.Clip = new(viewport)
		Expect(clipped[1]).To(Equal(part))
		Expect(clipped[1].RenderClip()).To(Equal(new(viewport)))
		Expect(clipped[2:]).To(HaveExactElements(
			HaveField("Type", ui.PaintRoundedRect), HaveField("Type", ui.PaintRoundedRect),
			HaveField("Type", ui.PaintGradient), HaveField("Type", ui.PaintText),
		))
	})

	ginkgo.DescribeTable("refuses an invalid effect in either inactive palette without replacing either palette",
		func(activeDark bool, badCSS, badProperty, badPalette string) {
			button := NewButton("save", "Save", DefaultStyle(), nil)
			paths := newFileThemePaths("", testPrismLightCSS, testPrismDarkCSS)
			theme, err := paths.load(button)
			Expect(err).NotTo(HaveOccurred())
			var before [2][]ui.PaintCommand
			for i := range before {
				Expect(theme.SetDark(i == 1)).To(Succeed())
				Expect(button.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
				before[i] = effectPaintCommands(button)
			}
			Expect(theme.SetDark(activeDark)).To(Succeed())
			light, dark := `button { gradient: none; shadow: none; }`, badCSS
			if activeDark {
				light, dark = dark, light
			}
			writeThemeCSS(paths.light, light)
			writeThemeCSS(paths.dark, dark)
			Expect(theme.Reload()).To(MatchError(And(ContainSubstring("reload "+badPalette), ContainSubstring(badProperty))))
			active, inactive := 0, 1
			if activeDark {
				active, inactive = 1, 0
			}
			Expect(button.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
			Expect(effectPaintCommands(button)).To(Equal(before[active]))
			Expect(theme.SetDark(!activeDark)).To(Succeed())
			Expect(button.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
			Expect(effectPaintCommands(button)).To(Equal(before[inactive]))
		},
		ginkgo.Entry("bad dark shadow", false, `button { shadow: 0 4 65 1 #123; }`, `property "shadow"`, "dark"),
		ginkgo.Entry("bad light gradient", true, `button { gradient: linear-gradient(to left, #123, #456); }`, `property "gradient"`, "light"),
	)
})
