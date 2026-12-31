package widget_test

import (
	"errors"
	"image"
	"image/color"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func newButtonTestSkin() ui.NineSlice {
	ginkgo.GinkgoHelper()
	pixels := image.NewRGBA(image.Rect(0, 0, 211, 177))
	for i, c := range [...]color.RGBA{{R: 80, A: 255}, {G: 100, A: 255}, {B: 120, A: 255}} {
		for y := range 59 {
			for x := range 211 {
				pixels.SetRGBA(x, i*59+y, c)
			}
		}
	}
	sheet, err := ui.NewImage(pixels)
	Expect(err).NotTo(HaveOccurred())
	region, err := sheet.Region(image.Rect(0, 59, 211, 118))
	Expect(err).NotTo(HaveOccurred())
	skin, err := ui.NewNineSlice(region, ui.SliceInsets{Left: 44, Top: 29, Right: 44, Bottom: 29}, 2)
	Expect(err).NotTo(HaveOccurred())
	return skin
}

var _ = ginkgo.Describe("Button skin", func() {
	ginkgo.It("replaces and restores the legacy background only after a successful layout", func() {
		style := widget.DefaultStyle()
		tile := ui.NineTile{Path: "legacy.png", Slice: ui.Edges{Left: 3}}
		style.Background = new(tile)
		style.Shadow = &ui.Shadow{Blur: 2}
		style.ShadowColor = ui.Color{A: 40}
		button := widget.NewButton("legacy", "Save", style, nil)
		box := ui.Size{Width: 100, Height: 60}
		constraints := ui.Constraints{Min: box, Max: box}
		layout := fileThemeButtonLayout()
		failure := errors.New("test measurement failure")
		broken := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
			return ui.Size{}, failure
		}}

		Expect(button.Layout(layout, constraints)).To(Equal(box))
		normal := fileThemeButtonPaint(button)
		Expect(normal).To(HaveExactElements(
			HaveField("Type", ui.PaintShadow),
			And(HaveField("Type", ui.PaintNineTile), HaveField("NineTile", new(tile))),
			And(HaveField("Type", ui.PaintText), HaveField("Text", "Save")),
		))

		button.SetSkin(newButtonTestSkin())
		Expect(fileThemeButtonPaint(button)).To(Equal(normal))
		_, err := button.Layout(broken, constraints)
		Expect(err).To(MatchError(failure))
		Expect(fileThemeButtonPaint(button)).To(Equal(normal))

		Expect(button.LayoutResolved(layout, constraints, style)).To(Equal(box))
		skinned := fileThemeButtonPaint(button)
		Expect(skinned).To(HaveLen(11))
		Expect(skinned[0]).To(Equal(normal[0]))
		Expect(skinned[1:10]).To(HaveEach(HaveField("Type", ui.PaintImage)))
		Expect(skinned[10]).To(Equal(normal[2]))

		button.SetSkin(ui.NineSlice{})
		Expect(fileThemeButtonPaint(button)).To(Equal(skinned))
		_, err = button.LayoutResolved(broken, constraints, style)
		Expect(err).To(MatchError(failure))
		Expect(fileThemeButtonPaint(button)).To(Equal(skinned))
		Expect(button.Layout(layout, constraints)).To(Equal(box))
		Expect(fileThemeButtonPaint(button)).To(Equal(normal))
	})

	ginkgo.It("maps the skin to the full button while preserving CSS layers and content", func() {
		style := widget.DefaultStyle()
		style.Shadow = &ui.Shadow{Blur: 2}
		style.ShadowColor = ui.Color{A: 40}
		button := widget.NewButton("styled", "Go", style, nil)
		button.SetIcon("", '+')
		newFileThemeButtonFiles(`
			button { width: 48px; height: 36px; padding: 0px;
				border-width: 4px; border-color: #abc; background-color: #345; }
			button::part(top) { background-color: #456; }
			button::part(shadow) { background-color: #123; }
			button::part(glow) { background-color: #def; }
			button::part(highlight) { background-color: #fff; height: 2px; }
		`, "", "").load(button)
		constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 100}}
		layout := fileThemeButtonLayout()

		size, err := button.Layout(layout, constraints)
		Expect(err).NotTo(HaveOccurred())
		normal := fileThemeButtonPaint(button)
		Expect(normal).To(HaveExactElements(
			HaveField("Type", ui.PaintShadow), HaveField("Type", ui.PaintShadow), HaveField("Type", ui.PaintShadow),
			HaveField("Type", ui.PaintRect), HaveField("Type", ui.PaintGradient),
			HaveField("Type", ui.PaintRoundedRect),
			And(HaveField("Type", ui.PaintText), HaveField("Text", "+")),
			And(HaveField("Type", ui.PaintText), HaveField("Text", "Go")),
		))

		button.SetSkin(newButtonTestSkin())
		Expect(button.Layout(layout, constraints)).To(Equal(size))
		skinned := fileThemeButtonPaint(button)
		Expect(skinned).To(HaveLen(16))
		Expect(skinned[:4]).To(Equal(normal[:4]))
		Expect(skinned[13:]).To(Equal(normal[5:]))
		border := normal[3].Rect
		interior := ui.Rect{X: border.X + 4, Y: border.Y + 4, Width: 40, Height: 28}
		images := skinned[4:13]
		Expect(images).To(HaveEach(And(HaveField("Type", ui.PaintImage), HaveField("Clip", new(interior)))))
		// The interior is too small for both corners on either axis. The full
		// button is not, so the background still has nine tiles at asset density.
		Expect(images[0].Bounds()).To(Equal(ui.Rect{X: interior.X, Y: interior.Y, Width: 18, Height: 10.5}))
		Expect(images).To(ContainElement(HaveField("Rect", ui.Rect{
			X: border.X, Y: border.Y, Width: 22, Height: 14.5,
		})))

		button.SetSkin(ui.NineSlice{})
		Expect(button.Layout(layout, constraints)).To(Equal(size))
		Expect(fileThemeButtonPaint(button)).To(Equal(normal))
	})
})
