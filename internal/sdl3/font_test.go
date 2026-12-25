package sdl3

import (
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism icon font", func() {
	It("measures and renders every catalog glyph from the embedded bytes", func() {
		Expect(sdl.Init(sdl.InitVideo)).To(BeTrue())
		DeferCleanup(sdl.Quit)
		Expect(ttf.Init()).To(BeTrue())
		DeferCleanup(ttf.Quit)
		font := ttf.OpenFontIO(sdl.IOFromConstMem(icons.FontTTF), true, 16)
		Expect(font).NotTo(BeNil())
		DeferCleanup(func() { ttf.CloseFont(font) })

		for _, icon := range icons.Catalog {
			text := string(icon.Rune)
			Expect(ttf.FontHasGlyph(font, icon.Rune)).To(BeTrue(), icon.Name)
			var width, height int32
			Expect(ttf.GetStringSize(font, text, uint64(len(text)), &width, &height)).To(BeTrue(), icon.Name)
			Expect(width).To(BeNumerically(">", 0), icon.Name)
			Expect(height).To(BeNumerically(">", 0), icon.Name)

			surface := ttf.RenderGlyphBlended(font, icon.Rune, sdl.Color{R: 255, A: 255})
			Expect(surface).NotTo(BeNil(), icon.Name)
			Expect(surface.W).To(BeNumerically(">", 0), icon.Name)
			Expect(surface.H).To(BeNumerically(">", 0), icon.Name)
			sdl.DestroySurface(surface)
		}
	})

	It("loads and renders every catalog glyph through prism-icons", func() {
		platform, err := NewPlatform("icon font test", 160, 160)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(platform.Close)

		for _, icon := range icons.Catalog {
			text := string(icon.Rune)
			size, err := platform.MeasureText(text, icons.FontIdentifier, 16)
			Expect(err).NotTo(HaveOccurred(), icon.Name)
			Expect(size.Width).To(BeNumerically(">", 0), icon.Name)
			Expect(size.Height).To(BeNumerically(">", 0), icon.Name)
			Expect(platform.Render([]ui.PaintCommand{{
				Type:     ui.PaintText,
				Rect:     ui.Rect{Width: size.Width, Height: size.Height},
				Color:    ui.Color{R: 255, A: 255},
				Text:     text,
				FontPath: icons.FontIdentifier,
				FontSize: 16,
			}})).To(Succeed(), icon.Name)
		}
	})
})
