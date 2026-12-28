package sdl3

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Platform text geometry", func() {
	withFonts := func(fonts map[string]ui.Font, check func(*Platform)) {
		// Use one spec node for native creation, calls and teardown, all on
		// the same OS thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		p, err := NewPlatformWithOptions(PlatformOptions{Title: "text geometry", Width: 100, Height: 50, Backend: BackendRenderer, Fonts: fonts})
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(p.Close()).To(Succeed()) }()
		check(p)
	}

	withPlatform := func(check func(*Platform)) { withFonts(nil, check) }

	requireHarfBuzz := func() {
		ttfMajor, ttfMinor, ttfPatch := ttf.Version()
		hbMajor, hbMinor, hbPatch := ttf.GetHarfBuzzVersion()
		fmt.Fprintf(GinkgoWriter, "SDL_ttf %d.%d.%d; HarfBuzz %d.%d.%d\n", ttfMajor, ttfMinor, ttfPatch, hbMajor, hbMinor, hbPatch)
		if hbMajor != 0 || hbMinor != 0 || hbPatch != 0 {
			return
		}
		const missing = "SDL_ttf reports no HarfBuzz support (0.0.0)"
		if os.Getenv("WELD_REQUIRE_HARFBUZZ") == "1" {
			Fail(missing + " with WELD_REQUIRE_HARFBUZZ=1")
		}
		Skip(missing)
	}

	It("matches renderer measurement and hits multibyte cluster boundaries", func() {
		withPlatform(func(p *Platform) {
			const value = "AéB"
			size, err := p.MeasureText(value, "", 20)
			Expect(err).NotTo(HaveOccurred())
			font := p.text.fonts[fontKey{size: 20}]
			Expect(font).NotTo(BeNil())
			layout, err := p.ShapeText(value, "", 20)
			Expect(err).NotTo(HaveOccurred())
			Expect(p.text.fonts).To(HaveLen(1))
			Expect(p.text.fonts[fontKey{size: 20}]).To(BeIdenticalTo(font))
			Expect(layout.Size).To(Equal(size))
			Expect(layout.Clusters).To(HaveLen(3))
			for i, offsets := range [][2]int{{0, 1}, {1, 3}, {3, 4}} {
				c := layout.Clusters[i]
				Expect([2]int{c.Start, c.End}).To(Equal(offsets))
				Expect(c.Bounds.Width).To(BeNumerically(">", 0))
				Expect(c.Bounds.Height).To(BeNumerically(">", 0))
				Expect(layout.CaretAt(c.Start)).To(Equal(ui.Rect{X: c.Bounds.X, Y: c.Bounds.Y, Height: c.Bounds.Height}))
			}
			Expect(layout.CaretAt(2)).Error().To(MatchError(ContainSubstring("not a shaping cluster boundary")))
			middle, right := layout.Clusters[1].Bounds.X, layout.Clusters[2].Bounds.X
			Expect(layout.HitTest(middle + (right-middle)/4)).To(Equal(1))
			Expect(layout.HitTest(right - (right-middle)/4)).To(Equal(3))
			Expect(layout.HitTest(-50)).To(BeZero())
			Expect(layout.HitTest(layout.EndCaret.X)).To(Equal(len(value)))
		})
	})

	It("keeps a decomposed Go Regular sample in one native shaping cluster", func() {
		withPlatform(func(p *Platform) {
			requireHarfBuzz()
			const value = "e\u0301x"
			layout, err := p.ShapeText(value, "", 20)
			Expect(err).NotTo(HaveOccurred())
			Expect(p.MeasureText(value, "", 20)).To(Equal(layout.Size))
			Expect(layout.Clusters).To(HaveLen(2))
			first := layout.Clusters[0]
			Expect(first.Start).To(Equal(0))
			Expect(first.End).To(Equal(len("e\u0301")))
			Expect(layout.Clusters[1].Start).To(Equal(first.End))
			for _, interior := range []int{1, 2} {
				Expect(layout.CaretAt(interior)).Error().To(MatchError(ContainSubstring("not a shaping cluster boundary")))
			}
			Expect(layout.HitTest(first.Bounds.X + first.Bounds.Width - 1)).To(Equal(first.End))
		})
	})

	It("does not invent a caret inside a native ligature", func() {
		// These fonts are optional. The Go Regular fixture has no GSUB table,
		// while DejaVu Sans shapes ffi into one cluster using HarfBuzz.
		var path string
		for _, candidate := range []string{
			"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
			"/usr/share/fonts/dejavu-sans-fonts/DejaVuSans.ttf",
			"/usr/share/fonts/TTF/DejaVuSans.ttf",
		} {
			if _, err := os.Stat(candidate); err == nil {
				path = candidate
				break
			}
		}
		if path == "" {
			Skip("optional DejaVu Sans font not installed")
		}
		face, err := ui.LoadFontFS(os.DirFS(filepath.Dir(path)), filepath.Base(path))
		Expect(err).NotTo(HaveOccurred())
		withFonts(map[string]ui.Font{"ligatures": face}, func(p *Platform) {
			requireHarfBuzz()
			const value = "ffi"
			layout, err := p.ShapeText(value, "ligatures", 20)
			Expect(err).NotTo(HaveOccurred())
			Expect(p.MeasureText(value, "ligatures", 20)).To(Equal(layout.Size))
			Expect(layout.Clusters).To(HaveLen(1))
			Expect(layout.Clusters[0].Start).To(BeZero())
			Expect(layout.Clusters[0].End).To(Equal(len(value)))
			for _, interior := range []int{1, 2} {
				Expect(layout.CaretAt(interior)).Error().To(MatchError(ContainSubstring("not a shaping cluster boundary")))
			}
			Expect(layout.HitTest(layout.EndCaret.X)).To(Equal(len(value)))
		})
	})

	It("uses the native endpoint for trailing spaces independently of measured width", func() {
		withPlatform(func(p *Platform) {
			for _, value := range []string{"A  ", "   "} {
				layout, err := p.ShapeText(value, "", 20)
				Expect(err).NotTo(HaveOccurred())
				Expect(p.MeasureText(value, "", 20)).To(Equal(layout.Size))
				font := p.text.fonts[fontKey{size: 20}].font
				text := ttf.CreateText(nil, font, value, uint64(len(value)))
				Expect(text).NotTo(BeNil())
				defer ttf.DestroyText(text)
				var end ttf.SubString
				Expect(ttf.GetTextSubString(text, int32(len(value)), &end)).To(BeTrue())
				Expect(layout.CaretAt(len(value))).To(Equal(layoutRect(end.Rect)))
				Expect(layout.HitTest(layout.EndCaret.X + 10)).To(Equal(len(value)))
			}
		})
	})

	It("matches rendered password mask metrics and the final bullet caret", func() {
		withPlatform(func(p *Platform) {
			const value, size = "••••", 20
			layout, err := p.ShapeText(value, "", size)
			Expect(err).NotTo(HaveOccurred())
			Expect(p.MeasureText(value, "", size)).To(Equal(layout.Size))
			Expect(layout.Clusters).To(HaveLen(4))
			for i, cluster := range layout.Clusters {
				Expect(cluster.Start).To(Equal(i * len("•")))
				Expect(cluster.End).To(Equal((i + 1) * len("•")))
			}

			font := p.text.fonts[fontKey{size: size}].font
			rendered := ttf.CreateText(p.text.engine, font, value, uint64(len(value)))
			Expect(rendered).NotTo(BeNil())
			defer ttf.DestroyText(rendered)
			var w, h int32
			Expect(ttf.GetTextSize(rendered, &w, &h)).To(BeTrue())
			Expect(w).To(BeNumerically(">", 0))
			Expect(layout.Size).To(Equal(ui.Size{Width: float32(w), Height: float32(h)}))
			var end ttf.SubString
			Expect(ttf.GetTextSubString(rendered, int32(len(value)), &end)).To(BeTrue())
			Expect(layout.CaretAt(len(value))).To(Equal(layoutRect(end.Rect)))
			Expect(layout.HitTest(layout.EndCaret.X)).To(Equal(len(value)))

			frame, err := p.DrawFrame(ui.Color{A: 255}, []ui.PaintCommand{{
				Type: ui.PaintText, Text: value, FontSize: size, Color: ui.Color{R: 255, A: 255},
			}}, false)
			Expect(err).NotTo(HaveOccurred())
			Expect(frame.Presented).To(BeTrue())
		})
	})

	It("keeps icon geometry after repeated native text teardown and platform close", func() {
		const size = 20
		value := string([]rune{icons.IconClose, icons.IconSearch})
		var snapshot ui.TextGeometry
		withPlatform(func(p *Platform) {
			var err error
			snapshot, err = p.ShapeText(value, icons.FontIdentifier, size)
			Expect(err).NotTo(HaveOccurred())
			Expect(snapshot.Clusters).To(HaveLen(2))
			Expect(snapshot.Clusters[1].Start).To(Equal(len(string(icons.IconClose))))
			Expect(snapshot.Clusters[1].End).To(Equal(len(value)))
			Expect(snapshot.Clusters[1].Bounds.Width).To(BeNumerically(">", 0))
			for range 100 {
				Expect(p.ShapeText(value, icons.FontIdentifier, size)).To(Equal(snapshot))
			}
			Expect(p.MeasureText(value, icons.FontIdentifier, size)).To(Equal(snapshot.Size))
			Expect(p.Close()).To(Succeed())
			Expect(p.ShapeText(value, icons.FontIdentifier, size)).Error().To(MatchError("sdl3: Platform is closed"))
		})
		Expect(snapshot.CaretAt(len(value))).To(Equal(snapshot.EndCaret))
		Expect(snapshot.HitTest(snapshot.EndCaret.X)).To(Equal(len(value)))
	})

	It("retains the measured line height and one caret for empty text", func() {
		withPlatform(func(p *Platform) {
			layout, err := p.ShapeText("", "", 20)
			Expect(err).NotTo(HaveOccurred())
			Expect(p.MeasureText("", "", 20)).To(Equal(layout.Size))
			Expect(layout.Size.Width).To(BeZero())
			Expect(layout.Size.Height).To(BeNumerically(">", 0))
			Expect(layout.Clusters).To(BeEmpty())
			Expect(layout.CaretAt(0)).To(Equal(ui.Rect{Height: layout.Size.Height}))
			Expect(layout.HitTest(20)).To(BeZero())
		})
	})

	It("terminates traversal at the renderer byte limit", func() {
		withPlatform(func(p *Platform) {
			value := strings.Repeat("a", maxTextLayoutBytes)
			layout, err := p.ShapeText(value, "", 20)
			Expect(err).NotTo(HaveOccurred())
			Expect(layout.Clusters).To(HaveLen(maxTextLayoutBytes))
			Expect(layout.Clusters[maxTextLayoutBytes-1].End).To(Equal(len(value)))
			Expect(p.MeasureText(value, "", 20)).To(Equal(layout.Size))
		})
	})

	It("rejects a non-LTR cached font direction without changing it", func() {
		withPlatform(func(p *Platform) {
			requireHarfBuzz()
			_, err := p.MeasureText("a", "", 20)
			Expect(err).NotTo(HaveOccurred())
			font := p.text.fonts[fontKey{size: 20}].font
			Expect(ttf.SetFontDirection(font, ttf.DirectionRtl)).To(BeTrue())
			Expect(p.ShapeText("a", "", 20)).Error().To(MatchError(ContainSubstring("font direction")))
			Expect(ttf.GetFontDirection(font)).To(Equal(ttf.DirectionRtl))
		})
	})

	It("still measures and draws scripts outside the geometry repertoire", func() {
		withPlatform(func(p *Platform) {
			const value = "κόσμος"
			Expect(p.ShapeText(value, "", 20)).Error().To(MatchError(ui.ErrTextShapeUnsupported))
			size, err := p.MeasureText(value, "", 20)
			Expect(err).NotTo(HaveOccurred())
			Expect(size.Width).To(BeNumerically(">", 0))
			_, err = p.DrawFrame(ui.Color{A: 255}, []ui.PaintCommand{{
				Type: ui.PaintText, Text: value, FontSize: 20, Color: ui.Color{R: 255, A: 255},
			}}, false)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	DescribeTable("rejects unsupported input before creating native text", func(value, message string) {
		withPlatform(func(p *Platform) {
			layout, err := p.ShapeText(value, "", 20)
			Expect(err).To(MatchError(ui.ErrTextShapeUnsupported))
			Expect(err).To(MatchError(ContainSubstring(message)))
			Expect(layout).To(BeZero())
			Expect(p.text).To(BeNil())
		})
	},
		Entry("invalid UTF-8", "a\xff", "valid UTF-8"),
		Entry("embedded NUL", "a\x00b", "U+0000"),
		Entry("newline", "a\nb", "U+000A"),
		Entry("carriage return", "a\rb", "U+000D"),
		Entry("tab", "a\tb", "U+0009"),
		Entry("Unicode line separator", "a\u2028b", "U+2028"),
		Entry("RTL character", "aא", "U+05D0"),
		Entry("bidi control", "a\u202Eb", "U+202E"),
		Entry("input over the byte limit", strings.Repeat("é", maxTextLayoutBytes/2+1), "exceeds 4096 bytes"),
	)
})
