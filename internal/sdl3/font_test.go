package sdl3

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/image/font/gofont/gomono"
)

var _ = Describe("SDL text fonts", func() {
	for _, id := range []string{GoMonoFontIdentifier, icons.FontIdentifier} {
		It("does not retain the backing string for "+id, func() {
			const padding = 1 << 20
			backing := strings.Repeat("x", padding) + id
			input := backing[padding:]
			source := string(newFontSource(input))
			Expect(source).To(Equal(id))
			Expect(unsafe.StringData(source) == unsafe.StringData(input)).To(BeFalse(),
				"embedded font source must not retain the caller's backing string")
		})
	}

	It("keeps embedded faces and arbitrary files usable until the renderer closes", func() {
		initialTTF := ttf.WasInit()
		platform, err := NewPlatform("text font test", 160, 80)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(platform.Close)

		const size = 16
		measure := func(text, path string) ui.Size {
			metrics, err := platform.MeasureText(text, path, size)
			Expect(err).NotTo(HaveOccurred())
			Expect(metrics.Width).To(BeNumerically(">", 0))
			return metrics
		}
		regular := measure("WWWW", "")
		Expect(measure("WWWW", GoRegularFontIdentifier)).To(Equal(regular))
		Expect(measure("iiii", GoRegularFontIdentifier)).NotTo(Equal(regular))
		mono := measure("WWWW", GoMonoFontIdentifier)
		Expect(mono).NotTo(Equal(regular))
		Expect(measure("iiii", GoMonoFontIdentifier)).To(Equal(mono))

		path := filepath.Join(GinkgoT().TempDir(), "arbitrary.ttf")
		_, err = platform.MeasureText("WWWW", path, size)
		Expect(err).To(MatchError(ContainSubstring("sdl3: open font")))
		Expect(os.WriteFile(path, gomono.TTF, 0o600)).To(Succeed())
		Expect(measure("WWWW", path)).To(Equal(mono))

		runtime.GC()
		for i, path := range []string{GoRegularFontIdentifier, GoMonoFontIdentifier, path} {
			Expect(platform.Render([]ui.PaintCommand{{
				Type: ui.PaintText, Text: "Weld", FontPath: path, FontSize: size,
				Rect: ui.Rect{Y: float32(i * 20)}, Color: ui.Color{A: 255, R: 255},
			}})).To(Succeed())
		}

		cache := platform.text.fonts
		Expect(cache).To(HaveLen(3))
		Expect(platform.Close()).To(Succeed())
		Expect(platform.Close()).To(Succeed())
		for _, entry := range cache {
			Expect(entry.font).To(BeNil())
			Expect(entry.stream).To(BeNil())
		}
		Expect(ttf.WasInit()).To(Equal(initialTTF))
	})
})

var _ = Describe("Prism icon font", func() {
	It("measures and renders every catalog glyph from the embedded bytes", func() {
		Expect(sdl.Init(sdl.InitVideo)).To(BeTrue())
		DeferCleanup(sdl.Quit)
		Expect(ttf.Init()).To(BeTrue())
		DeferCleanup(ttf.Quit)
		var face nativeFont
		Expect(face.open(icons.FontTTF, 16)).To(Succeed())
		DeferCleanup(face.close)
		font := face.font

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
