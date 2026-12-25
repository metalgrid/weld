package widget

import (
	"fmt"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File theme effects", func() {
	constraints := ui.Constraints{Max: ui.Size{Width: 480, Height: 240}}

	ginkgo.It("matches legacy Demo Gallery layout and paint for both generated Prism palettes", func() {
		makeGallery := func(toggle *SwitchState) []ui.Element {
			style := DefaultStyle()
			slider := NewSliderState()
			slider.SetValue(25)
			return []ui.Element{
				NewLabel("gallery-label", "Reference controls", style),
				NewSlider("gallery-slider", slider, 0, 100, 1, style, nil),
				NewSwitch("gallery-switch", "Enabled", toggle, style, nil),
				NewProgressBar("gallery-progress", 0.65, style),
				NewDataTable("gallery-table", []string{"Name", "Status"}, [][]string{{"Alpha", "Active"}, {"Beta", "Idle"}}, style),
			}
		}
		fileCSS := func(theme *Theme) string {
			// Use the original generated host CSS verbatim. Switch part colors
			// are authored separately in file themes, as in the Gallery.
			return theme.source + fmt.Sprintf(`
				#gallery-switch::part(track) { background-color: %s; }
				#gallery-switch:checked::part(track) { background-color: %s; }
				#gallery-switch::part(thumb) { background-color: %s; }
			`, formatStyleColor(theme.Palette.BackgroundColor), formatStyleColor(theme.Palette.SelectionColor), formatStyleColor(theme.Palette.TextColor))
		}
		legacyToggle, fileToggle := NewSwitchState(), NewSwitchState()
		legacy, attached := makeGallery(legacyToggle), makeGallery(fileToggle)
		paths := newFileThemePaths("", fileCSS(PrismLight), fileCSS(PrismDark))
		fileTheme, err := paths.load(attached...)
		Expect(err).NotTo(HaveOccurred())

		for _, theme := range []*Theme{PrismLight, PrismDark} {
			Expect(fileTheme.SetDark(theme == PrismDark)).To(Succeed())
			for _, checked := range []bool{false, true} {
				legacyToggle.SetChecked(checked)
				fileToggle.SetChecked(checked)
				for i, old := range legacy {
					want, err := old.Layout(&ui.LayoutContext{StyleSheet: theme.Stylesheet}, constraints)
					Expect(err).NotTo(HaveOccurred())
					got, err := attached[i].Layout(nil, constraints)
					Expect(err).NotTo(HaveOccurred())
					Expect(got).To(Equal(want), "%s layout for %s", theme.Name, old.ID())
					commands := hostPaintCommands(old)
					if old.ID() == "gallery-progress" {
						Expect(commands).To(ContainElements(HaveField("Type", ui.PaintShadow), HaveField("Type", ui.PaintGradient)))
					}
					Expect(hostPaintCommands(attached[i])).To(Equal(commands), "%s paint for %s", theme.Name, old.ID())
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
		Expect(hostPaintCommands(button)).NotTo(ContainElement(HaveField("Type", Or(Equal(ui.PaintGradient), Equal(ui.PaintShadow)))))

		writeThemeCSS(paths.dark, "")
		Expect(theme.Reload()).To(Succeed())
		Expect(button.Layout(nil, constraints)).To(Equal(withEffects))
		Expect(button.style.Gradient).To(Equal(style.Gradient))
		Expect(button.style.Shadow).To(Equal(style.Shadow))
		Expect(button.style.ShadowColor).To(Equal(style.ShadowColor))
	})

	ginkgo.DescribeTable("refuses an invalid effect in either inactive palette without replacing either palette",
		func(activeDark bool, badCSS, badProperty, badPalette string) {
			button := NewButton("save", "Save", DefaultStyle(), nil)
			paths := newFileThemePaths("", PrismLight.source, PrismDark.source)
			theme, err := paths.load(button)
			Expect(err).NotTo(HaveOccurred())
			var before [2][]ui.PaintCommand
			for i := range before {
				Expect(theme.SetDark(i == 1)).To(Succeed())
				Expect(button.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
				before[i] = hostPaintCommands(button)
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
			Expect(hostPaintCommands(button)).To(Equal(before[active]))
			Expect(theme.SetDark(!activeDark)).To(Succeed())
			Expect(button.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
			Expect(hostPaintCommands(button)).To(Equal(before[inactive]))
		},
		ginkgo.Entry("bad dark shadow", false, `button { shadow: 0 4 65 1 #123; }`, `property "shadow"`, "dark"),
		ginkgo.Entry("bad light gradient", true, `button { gradient: linear-gradient(to left, #123, #456); }`, `property "gradient"`, "light"),
	)
})
