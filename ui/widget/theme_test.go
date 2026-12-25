package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Prism themes and external theme state", func() {
	ginkgo.DescribeTable("preserves legacy declarations and matching public palette metadata",
		func(shared *Theme, makeTheme func() *Theme, palette func() Palette, name string, want ui.StyleDeclarations) {
			fresh := makeTheme()
			Expect(fresh).NotTo(BeIdenticalTo(shared))
			Expect(fresh.Stylesheet).NotTo(BeIdenticalTo(shared.Stylesheet))
			another := makeTheme()
			Expect(another).NotTo(BeIdenticalTo(fresh))
			Expect(another.Stylesheet).NotTo(BeIdenticalTo(fresh.Stylesheet))

			for _, theme := range []*Theme{shared, fresh} {
				Expect(theme.Validate()).To(Succeed())
				Expect(theme.Name).To(Equal(name))
				Expect(theme.Palette).To(Equal(palette()))
				for _, typeName := range []string{
					"button", "checkbox", "dropdown", "font-picker", "font-size-picker", "input", "label", "list", "password",
					"radio", "radio-group", "tabs", "tree", "slider", "switch", "progress-bar", "data-table",
				} {
					element := &resolverTestElement{typeName: typeName}
					got, err := theme.Stylesheet.Resolve(element, nil, "")
					Expect(err).NotTo(HaveOccurred())
					Expect(got).To(Equal(want), "declarations for %s", typeName)

					style := DefaultStyle()
					Expect(style.applyDeclarations(got)).To(Succeed())
					Expect(style.Gradient).NotTo(BeNil())
					Expect(theme.Palette).To(Equal(Palette{
						TextColor:       style.TextColor,
						BackgroundColor: style.BackgroundColor,
						SelectionColor:  style.SelectionColor,
						ShadowColor:     style.ShadowColor,
						GradientFrom:    style.Gradient.From,
						GradientTo:      style.Gradient.To,
					}), "palette for %s", typeName)
				}

				other := &resolverTestElement{typeName: "panel"}
				got, err := theme.Stylesheet.Resolve(other, nil, "")
				Expect(err).NotTo(HaveOccurred())
				Expect(got).To(BeEmpty())
			}
		},
		ginkgo.Entry("light", PrismLight, PrismLightTheme, PrismLightPalette, "prism-light", ui.StyleDeclarations{
			"text-color":       "#182030ff",
			"background-color": "#e0ebfaff",
			"selection-color":  "#2d5fd2ff",
			"border-radius":    "12",
			"gradient":         "linear-gradient(to bottom, #ffffffff, #bed7faff)",
			"shadow":           "0 4 6 1 #1c2b4a20",
			"shadow-color":     "#1c2b4a20",
		}),
		ginkgo.Entry("dark", PrismDark, PrismDarkTheme, PrismDarkPalette, "prism-dark", ui.StyleDeclarations{
			"text-color":       "#eef2ffff",
			"background-color": "#17202eff",
			"selection-color":  "#294b7aff",
			"border-radius":    "12",
			"gradient":         "linear-gradient(to right, #2b3952ff, #17202eff)",
			"shadow":           "0 4 6 1 #00000048",
			"shadow-color":     "#00000048",
		}),
	)

	ginkgo.It("uses a contrasting blue accent in the light theme", func() {
		palette := PrismLightPalette()
		Expect(palette.SelectionColor.B).To(BeNumerically(">", palette.SelectionColor.R))
		Expect(palette.SelectionColor.B).To(BeNumerically(">", palette.SelectionColor.G))
		Expect(palette.SelectionColor.B).To(BeNumerically(">", 150))
	})

	ginkgo.It("switches the built-in light and dark themes on the same element", func() {
		button := NewButton(ui.ID("save"), "Save", DefaultStyle(), nil)
		state := NewThemeState()
		context := &ui.LayoutContext{}
		constraints := ui.Constraints{Max: ui.Size{Width: 500, Height: 200}}
		Expect(state.SetTheme(PrismLightTheme())).To(Succeed())
		_, err := button.Layout(state.LayoutContext(context), constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(button.style.TextColor).To(Equal(PrismLightPalette().TextColor))
		Expect(button.style.Gradient).NotTo(BeNil())

		Expect(state.SetTheme(PrismDarkTheme())).To(Succeed())
		_, err = button.Layout(state.LayoutContext(context), constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(button.style.TextColor).To(Equal(PrismDarkPalette().TextColor))
		Expect(button.style.Gradient).NotTo(BeNil())
	})

	ginkgo.It("rejects malformed themes and keeps the previous active theme after an invalid replacement", func() {
		_, err := NewTheme("", `button { color: #000000; }`)
		Expect(err).To(MatchError(ContainSubstring("theme name")))
		_, err = NewTheme("invalid", `button { border-radius: 65; }`)
		Expect(err).To(MatchError(ContainSubstring("between 0 and 64")))

		state := NewThemeState()
		Expect(state.SetTheme(PrismLightTheme())).To(Succeed())
		active := state.Theme()
		Expect(state.SetTheme(&Theme{Name: "missing stylesheet"})).To(MatchError(ContainSubstring("stylesheet")))
		Expect(state.Theme()).To(BeIdenticalTo(active))
		Expect(state.SetTheme(nil)).To(Succeed())
		Expect(state.Theme()).To(BeNil())
	})

	ginkgo.It("resolves constructor defaults below themes and inline styles when replacing themes", func() {
		defaultStyle := DefaultStyle()
		defaultStyle.TextColor = ui.Color{R: 1, G: 2, B: 3, A: 255}
		defaultStyle.Padding = 7
		defaultStyle.BorderRadius = 2
		light, err := NewTheme("test-light", `button { text-color: #102030; border-radius: 4; }`)
		Expect(err).NotTo(HaveOccurred())
		dark, err := NewTheme("test-dark", `button { text-color: #a0b0c0; border-radius: 6; }`)
		Expect(err).NotTo(HaveOccurred())
		button := NewButton(ui.ID("save"), "Save", defaultStyle, nil)
		state := NewThemeState()
		Expect(state.SetTheme(light)).To(Succeed())
		context := &ui.LayoutContext{}
		constraints := ui.Constraints{Max: ui.Size{Width: 500, Height: 200}}

		_, err = button.Layout(state.LayoutContext(context), constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(button.style.TextColor).To(Equal(ui.Color{R: 0x10, G: 0x20, B: 0x30, A: 255}))
		Expect(button.style.Padding).To(Equal(float32(7)))
		Expect(button.style.BorderRadius).To(Equal(float32(4)))
		Expect(context.StyleSheet).To(BeIdenticalTo(light.Stylesheet))

		button.SetInlineStyle("text-color: #aabbcc; border-radius: 9")
		_, err = button.Layout(state.LayoutContext(context), constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(button.style.TextColor).To(Equal(ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 255}))
		Expect(button.style.BorderRadius).To(Equal(float32(9)))

		button.SetInlineStyle("")
		Expect(state.SetTheme(dark)).To(Succeed())
		_, err = button.Layout(state.LayoutContext(context), constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(button.style.TextColor).To(Equal(ui.Color{R: 0xa0, G: 0xb0, B: 0xc0, A: 255}))
		Expect(button.style.BorderRadius).To(Equal(float32(6)))
		Expect(context.StyleSheet).To(BeIdenticalTo(dark.Stylesheet))

		Expect(state.SetTheme(nil)).To(Succeed())
		_, err = button.Layout(state.LayoutContext(context), constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(button.style.TextColor).To(Equal(defaultStyle.TextColor))
		Expect(button.style.Padding).To(Equal(float32(7)))
		Expect(button.style.BorderRadius).To(Equal(float32(2)))
		Expect(context.StyleSheet).To(BeNil())
	})
})
