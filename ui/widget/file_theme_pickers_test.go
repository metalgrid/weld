package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File themes on typography pickers", func() {
	ginkgo.It("styles both hosts without changing their independent selections or callback values", func() {
		fontState, sizeState := NewSelectionState(), NewSelectionState()
		var fonts []string
		var sizes []float32
		defaults := DefaultStyle()
		defaults.FontPath = "display.ttf"
		font := NewFontPickerWithOptions("family", []FontOption{{Label: "Sans", Path: "sans.ttf"}, {Label: "Mono", Path: "mono.ttf"}},
			fontState, defaults, func(path string) { fonts = append(fonts, path) })
		size := NewFontSizePickerWithOptions("size", []FontSizeOption{{Label: "Tiny", Value: 8}, {Label: "Wide", Value: 32}},
			sizeState, defaults, func(value float32) { sizes = append(sizes, value) })
		font.SetStyleClasses("typography")
		size.SetStyleClasses("typography")
		font.SetInlineStyle("padding: bogus")
		size.SetInlineStyle("font-size: bogus")
		sheet, err := ui.ParseStyleSheet(`font-picker, font-size-picker { padding: bogus; }`)
		Expect(err).NotTo(HaveOccurred())
		layout := &ui.LayoutContext{StyleSheet: sheet, Measure: func(label, path string, px float32) (ui.Size, error) {
			Expect(path).To(Equal("display.ttf"))
			return ui.Size{Width: float32(len(label)) * px / 2, Height: px}, nil
		}}
		constraints := ui.Constraints{Max: ui.Size{Width: 250, Height: 100}}
		for _, picker := range []ui.Element{font, size} {
			Expect(picker.Layout(layout, constraints)).Error().To(MatchError(ContainSubstring("invalid stylesheet")))
		}

		paths := newFileThemePaths(`
			font-picker#family.typography, font-size-picker#size.typography {
				margin: 7px; padding: 4px; font-size: 18px; color: #123;
				background-color: #234; border-radius: 2px;
			}
			font-picker#family.typography:focus:active { color: #345; }
			font-size-picker#size.typography:disabled { color: #456; }
		`, "", `font-picker#family.typography, font-size-picker#size.typography { font-size: 20px; }`)
		theme, err := paths.load(font, size)
		Expect(err).NotTo(HaveOccurred())
		check := func(element ui.Element, label string, red uint8, px float32) {
			Expect(element.Layout(layout, constraints)).To(Equal(ui.Size{Width: 38 + 2*px, Height: 22 + px}))
			textStyle := And(HaveField("FontPath", "display.ttf"), HaveField("FontSize", px), HaveField("Color.R", red))
			Expect(hostPaintCommands(element)).To(ContainElements(
				And(HaveField("Text", label), textStyle, HaveField("Rect", ui.Rect{X: 11, Y: 11, Width: 2 * px, Height: px})),
				And(HaveField("Text", "v"), textStyle),
				And(HaveField("Color.R", uint8(0x22)), HaveField("RoundedRect.Radius", float32(2)),
					HaveField("Rect", ui.Rect{X: 7, Y: 7, Width: 24 + 2*px, Height: 8 + px})),
			))
		}
		check(font, "Sans", 0x11, 18)
		check(size, "Tiny", 0x11, 18)

		var router ui.Router
		Expect(router.Register(font)).To(Succeed())
		Expect(router.Register(size)).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: font.ID()})).To(BeTrue())
		check(font, "Sans", 0x33, 18)
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: font.ID()})).To(BeTrue())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "ArrowDown"})).To(BeTrue())
		Expect(fontState.Selected()).To(Equal(1))
		Expect(sizeState.Selected()).To(Equal(-1))
		Expect(router.SetDisabled(size.ID(), true)).To(Succeed())
		check(size, "Tiny", 0x44, 18)
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Target: size.ID(), Key: "ArrowUp"})).To(BeFalse())
		Expect(router.SetDisabled(size.ID(), false)).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Target: size.ID(), Key: "ArrowUp"})).To(BeTrue())

		Expect(theme.SetDark(true)).To(Succeed())
		check(font, "Mono", 0x11, 20)
		check(size, "Wide", 0x11, 20)
		writeThemeCSS(paths.dark, `font-picker#family.typography, font-size-picker#size.typography { font-size: 24px; color: #567; }`)
		Expect(theme.Reload()).To(Succeed())
		check(font, "Mono", 0x55, 24)
		check(size, "Wide", 0x55, 24)
		Expect(theme.SetDark(false)).To(Succeed())
		check(font, "Mono", 0x11, 18)
		check(size, "Wide", 0x11, 18)
		Expect(fontState.Selected()).To(Equal(1))
		Expect(sizeState.Selected()).To(Equal(1))
		Expect(fonts).To(Equal([]string{"sans.ttf", "mono.ttf"}))
		Expect(sizes).To(Equal([]float32{32}))
	})
})
