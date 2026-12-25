package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Prism themes and external theme state", func() {
	ginkgo.It("provides valid light and dark themes with distinct palettes", func() {
		light := PrismLightTheme()
		dark := PrismDarkTheme()
		Expect(light.Validate()).To(Succeed())
		Expect(dark.Validate()).To(Succeed())
		Expect(light.Name).To(Equal("prism-light"))
		Expect(dark.Name).To(Equal("prism-dark"))
		Expect(light.Palette.TextColor).NotTo(Equal(dark.Palette.TextColor))
		Expect(light.Palette.BackgroundColor).NotTo(Equal(dark.Palette.BackgroundColor))
		Expect(light.Stylesheet).NotTo(BeNil())
		Expect(dark.Stylesheet).NotTo(BeNil())
	})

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
