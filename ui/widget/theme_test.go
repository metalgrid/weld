package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Widget theme palettes", func() {
	ginkgo.It("resolves the Prism fixture palettes for every covered widget type", func() {
		defaults := DefaultStyle()
		button := NewButton("save", "Save", defaults, nil)
		controls := []ui.Element{
			button,
			NewCheckbox("checkbox", "Enabled", NewCheckboxState(), defaults, nil),
			NewDropdown("dropdown", nil, NewDropdownState(), defaults, nil),
			NewFontPicker("font", nil, NewSelectionState(), defaults, nil),
			NewFontSizePicker("font-size", nil, NewSelectionState(), defaults, nil),
			NewInputBox("input", NewTextState(), defaults, nil),
			NewLabel("label", "Title", defaults),
			NewList("list", nil, NewListState(), defaults, nil),
			NewPasswordBox("password", NewTextState(), defaults, nil),
			NewRadio("radio", NewRadioGroupState(), "Choice", defaults, nil),
			NewRadioGroup("group", nil, NewRadioGroupState(), defaults, nil),
			NewTabs("tabs", nil, NewTabState(), defaults, nil),
			NewTree("tree", nil, NewTreeState(), defaults, nil),
			NewSlider("slider", NewSliderState(), 0, 100, 1, defaults, nil),
			NewSwitch("switch", "On", NewSwitchState(), defaults, nil),
			NewProgressBar("progress", 0.5, defaults),
			NewDataTable("table", nil, nil, defaults),
		}
		theme, err := newFileThemePaths("", testPrismLightCSS, testPrismDarkCSS).load(controls...)
		Expect(err).NotTo(HaveOccurred())

		light := prismBaselineStyle()
		dark := defaults
		dark.TextColor = ui.Color{R: 0xee, G: 0xf2, B: 0xff, A: 255}
		dark.BackgroundColor = ui.Color{R: 0x17, G: 0x20, B: 0x2e, A: 255}
		dark.SelectionColor = ui.Color{R: 0x29, G: 0x4b, B: 0x7a, A: 255}
		dark.BorderRadius = 12
		dark.Gradient = &ui.Gradient{
			From: ui.Color{R: 0x2b, G: 0x39, B: 0x52, A: 255}, To: dark.BackgroundColor, Direction: ui.GradientToRight,
		}
		dark.Shadow = &ui.Shadow{Offset: ui.Point{Y: 4}, Blur: 6, Spread: 1}
		dark.ShadowColor = ui.Color{A: 0x48}

		constraints := ui.Constraints{Max: ui.Size{Width: 500, Height: 200}}
		for _, variant := range []struct {
			dark bool
			want Style
		}{{false, light}, {true, dark}, {false, light}} {
			Expect(theme.SetDark(variant.dark)).To(Succeed())
			for _, control := range controls {
				style, err := theme.HostStyle(control)
				Expect(err).NotTo(HaveOccurred())
				Expect(style).To(Equal(variant.want), "host style for %s (dark=%t)", control.ID(), variant.dark)
			}
			Expect(button.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
			Expect(hostPaintCommands(button)).To(ContainElements(
				And(HaveField("Type", ui.PaintText), HaveField("Color", variant.want.TextColor)),
				And(HaveField("Type", ui.PaintGradient), HaveField("Gradient", *variant.want.Gradient)),
			))
		}
	})

	ginkgo.It("preserves constructor fields and the active palette through an invalid replacement", func() {
		defaults := DefaultStyle()
		defaults.TextColor = ui.Color{R: 1, G: 2, B: 3, A: 255}
		defaults.Padding = 7
		defaults.BorderRadius = 2
		paths := newFileThemePaths("",
			`button { color: #102030; border-radius: 4px; }`,
			`button { color: #a0b0c0; border-radius: 6px; }`,
		)
		button := NewButton("save", "Save", defaults, nil)
		theme, err := paths.load(button)
		Expect(err).NotTo(HaveOccurred())
		constraints := ui.Constraints{Max: ui.Size{Width: 500, Height: 200}}
		check := func(want Style) {
			ginkgo.GinkgoHelper()
			Expect(button.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
			Expect(button.style).To(Equal(want))
		}

		light, dark := defaults, defaults
		light.TextColor = ui.Color{R: 0x10, G: 0x20, B: 0x30, A: 255}
		light.BorderRadius = 4
		dark.TextColor = ui.Color{R: 0xa0, G: 0xb0, B: 0xc0, A: 255}
		dark.BorderRadius = 6
		check(light)
		Expect(theme.SetDark(true)).To(Succeed())
		check(dark)

		writeThemeCSS(paths.light, `button { border-radius: 65px; }`)
		writeThemeCSS(paths.dark, "")
		Expect(theme.Reload()).To(MatchError(And(ContainSubstring("validate light palette"), ContainSubstring("invalid border radius"))))
		check(dark)
		Expect(theme.SetDark(false)).To(Succeed())
		check(light)

		writeThemeCSS(paths.light, "")
		Expect(theme.Reload()).To(Succeed())
		check(defaults)
		Expect(theme.SetDark(true)).To(Succeed())
		check(defaults)
	})
})
