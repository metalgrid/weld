package widget_test

import (
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Public pickers with the Demo file theme", func() {
	const controlFont = "controls.ttf"
	const regularFont, monoFont = "regular.ttf", "mono.ttf"
	layout := &ui.LayoutContext{Measure: func(text, _ string, px float32) (ui.Size, error) {
		return ui.Size{Width: float32(len(text)) * px / 2, Height: px}, nil
	}}
	var (
		theme                *widget.FileTheme
		dir                  string
		font                 *widget.FontPicker
		size                 *widget.FontSizePicker
		fontState, sizeState *widget.SelectionState
		preview              *widget.Label
		fonts                []string
		sizes                []float32
		previewFont          string
		previewSize          float32
		router               ui.Router
	)
	ginkgo.BeforeEach(func() {
		dir = ginkgo.GinkgoT().TempDir()
		for _, name := range []string{"base.css", "light.css", "dark.css"} {
			data, err := os.ReadFile(filepath.Join("..", "..", "themes", "demo", name))
			Expect(err).NotTo(HaveOccurred())
			Expect(os.WriteFile(filepath.Join(dir, name), data, 0o600)).To(Succeed())
		}

		defaults := widget.DefaultStyle()
		defaults.FontPath = controlFont
		fontState, sizeState = widget.NewSelectionState(), widget.NewSelectionState()
		fontState.Select(0)
		sizeState.Select(1)
		fonts, sizes = nil, nil
		previewFont, previewSize = regularFont, 16
		font = widget.NewFontPickerWithOptions("font", []widget.FontOption{
			{Label: "Go Regular", Path: regularFont}, {Label: "Go Mono", Path: monoFont},
		}, fontState, defaults, func(path string) {
			fonts = append(fonts, path)
			previewFont = path
		})
		size = widget.NewFontSizePickerWithOptions("size", []widget.FontSizeOption{
			{Label: "12 pt", Value: 12}, {Label: "16 pt", Value: 16}, {Label: "24 pt", Value: 24},
		}, sizeState, defaults, func(px float32) {
			sizes = append(sizes, px)
			previewSize = px
		})
		defaults.FontPath = regularFont
		preview = widget.NewLabel("preview", "Live preview", defaults)
		// Keep the Demo's variable-dependent ID and part rules in validation scope
		// without stripping unrelated CSS. A List provides a row scope, and a
		// searchable Dropdown provides both option and search scopes.
		var err error
		theme, err = widget.LoadFileTheme(filepath.Join(dir, "base.css"), filepath.Join(dir, "light.css"), filepath.Join(dir, "dark.css"),
			font, size, preview,
			widget.NewLabel("demo-window", "", defaults),
			widget.NewLabel("gallery-label", "Reference controls", defaults),
			widget.NewSlider("gallery-slider", widget.NewSliderState(), 0, 100, 1, defaults, nil),
			widget.NewSwitch("gallery-switch", "Enabled", widget.NewSwitchState(), defaults, nil),
			widget.NewProgressBar("gallery-progress", .65, defaults),
			widget.NewDataTable("gallery-table", []string{"Name"}, nil, defaults),
			widget.NewList("list", []string{"Item 1"}, widget.NewListState(), defaults, nil),
			widget.NewDropdown("searchable-dropdown", []string{"Alpha", "Beta"}, widget.NewDropdownState(), defaults, nil, true),
		)
		Expect(err).NotTo(HaveOccurred())
		router = ui.Router{}
		Expect(router.Register(font)).To(Succeed())
		Expect(router.Register(size)).To(Succeed())
	})

	selectNext := func(element ui.Element) {
		ginkgo.GinkgoHelper()
		Expect(router.Focus(element.ID())).To(Succeed())
		handled, err := router.Route(ui.Event{Type: ui.EventKeyDown, Key: "ArrowDown"})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue(), "ArrowDown on %s", element.ID())
	}
	appendCSS := func(name, css string) {
		ginkgo.GinkgoHelper()
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(path, append(append(data, '\n'), css...), 0o600)).To(Succeed())
	}

	ginkgo.It("repaints both palettes and keeps keyboard selections and preview typography across reloads", func() {
		lightInk := ui.Color{R: 0x18, G: 0x20, B: 0x30, A: 255}
		darkInk := ui.Color{R: 0xee, G: 0xf2, B: 0xff, A: 255}
		lightFill := ui.Color{R: 0xe0, G: 0xeb, B: 0xfa, A: 255}
		darkFill := ui.Color{R: 0x17, G: 0x20, B: 0x2e, A: 255}
		constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 120}}
		checkPicker := func(element ui.Element, caption string, ink, fill ui.Color, px float32, direction ui.GradientDirection) {
			ginkgo.GinkgoHelper()
			_, err := element.Layout(layout, constraints)
			Expect(err).NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			element.Paint(paint)
			text := And(HaveField("Type", ui.PaintText), HaveField("Color", ink),
				HaveField("FontPath", controlFont), HaveField("FontSize", px))
			Expect(paint.Commands()).To(ContainElements(
				And(text, HaveField("Text", caption)),
				And(text, HaveField("Text", "v")),
				And(HaveField("Type", ui.PaintRoundedRect), HaveField("Color", fill)),
				And(HaveField("Type", ui.PaintGradient), HaveField("Gradient.Direction", direction)),
			), "paint for %s", element.ID())
		}
		checkPreview := func(ink ui.Color, themeSize float32, path string, px float32) {
			ginkgo.GinkgoHelper()
			style, err := theme.HostStyle(preview)
			Expect(err).NotTo(HaveOccurred())
			Expect(style.FontPath).To(Equal(regularFont))
			Expect(style.FontSize).To(Equal(themeSize))
			// Use the same public frame-local override as the Demo's preview.
			style.FontPath, style.FontSize = previewFont, previewSize
			_, err = preview.LayoutResolved(layout, constraints, style)
			Expect(err).NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			preview.Paint(paint)
			Expect(paint.Commands()).To(ContainElement(And(
				HaveField("Type", ui.PaintText), HaveField("Text", "Live preview"), HaveField("Color", ink),
				HaveField("FontPath", path), HaveField("FontSize", px),
			)))
		}

		checkPicker(font, "Go Regular", lightInk, lightFill, 16, ui.GradientToBottom)
		checkPicker(size, "16 pt", lightInk, lightFill, 16, ui.GradientToBottom)
		checkPreview(lightInk, 16, regularFont, 16)
		selectNext(font)
		Expect(sizeState.Selected()).To(Equal(1), "the font key must not move the size picker")
		Expect(sizes).To(BeEmpty())
		selectNext(size)
		checkRetained := func() {
			ginkgo.GinkgoHelper()
			Expect(fontState.Selected()).To(Equal(1))
			Expect(sizeState.Selected()).To(Equal(2))
			Expect(fonts).To(Equal([]string{monoFont}))
			Expect(sizes).To(Equal([]float32{24}))
			Expect(router.Focused()).To(Equal(size.ID()))
		}
		checkRetained()
		Expect(theme.SetDark(true)).To(Succeed())
		checkPicker(font, "Go Mono", darkInk, darkFill, 16, ui.GradientToRight)
		checkPicker(size, "24 pt", darkInk, darkFill, 16, ui.GradientToRight)
		checkPreview(darkInk, 16, monoFont, 24)

		appendCSS("base.css", `font-picker#font { font-size: 19px; } font-size-picker#size { font-size: 21px; }
			#preview { font-size: 33px; }`)
		appendCSS("dark.css", `:root { --ink: #dcedff; --surface: #223344; }`)
		Expect(theme.Reload()).To(Succeed())
		updatedInk := ui.Color{R: 0xdc, G: 0xed, B: 0xff, A: 255}
		updatedFill := ui.Color{R: 0x22, G: 0x33, B: 0x44, A: 255}
		checkDark := func() {
			ginkgo.GinkgoHelper()
			checkPicker(font, "Go Mono", updatedInk, updatedFill, 19, ui.GradientToRight)
			checkPicker(size, "24 pt", updatedInk, updatedFill, 21, ui.GradientToRight)
			checkPreview(updatedInk, 33, monoFont, 24)
			checkRetained()
		}
		checkDark()

		appendCSS("dark.css", `:root { --ink: #abcdef; --surface: #102030; }`)
		appendCSS("light.css", `font-size-picker#size { font-size: 0px; }`)
		Expect(theme.Reload()).To(MatchError(And(ContainSubstring("light"), ContainSubstring("font size must be positive"))))
		checkDark()
		Expect(theme.SetDark(false)).To(Succeed())
		checkPicker(font, "Go Mono", lightInk, lightFill, 19, ui.GradientToBottom)
		checkPicker(size, "24 pt", lightInk, lightFill, 21, ui.GradientToBottom)
		checkPreview(lightInk, 33, monoFont, 24)
		checkRetained()
	})

	ginkgo.It("clips both captions and chevrons to the constrained picker and the parent clip", func() {
		for _, tc := range []struct {
			element ui.Element
			caption string
		}{{font, "Go Mono"}, {size, "24 pt"}} {
			selectNext(tc.element)
			limit := ui.Size{Width: 52, Height: 36}
			Expect(tc.element.Layout(layout, ui.Constraints{Max: limit})).To(Equal(limit))
			paint := ui.NewPaintContext(ui.Point{X: 10, Y: 20})
			paint.SetClip(ui.Rect{X: 11, Y: 4, Width: 50, Height: 16})
			tc.element.Paint(paint)
			// The parent clips the 38x22 picker surface on the left, top, and bottom.
			// The caption is also clipped on the right, where the marker starts.
			hostClip := ui.Rect{X: 21, Y: 24, Width: 34, Height: 16}
			captionClip := ui.Rect{X: 21, Y: 24, Width: 18, Height: 16}
			Expect(paint.Commands()).To(ContainElements(
				And(HaveField("Type", ui.PaintText), HaveField("Text", tc.caption), HaveField("Clip", &captionClip), HaveField("Rect", ui.Rect{
					X: 25, Y: 26, Width: float32(len(tc.caption)) * 8, Height: 16,
				})),
				And(HaveField("Type", ui.PaintText), HaveField("Text", "v"), HaveField("Clip", &hostClip)),
			), "clipped paint for %s", tc.element.ID())
		}
	})
})
