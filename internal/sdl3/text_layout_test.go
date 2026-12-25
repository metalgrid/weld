package sdl3

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/internal/icons"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/image/font/gofont/goregular"
)

type textLayoutFixture struct{ data []byte }

func (f textLayoutFixture) withFont(check func(*ttf.Font)) {
	// Use Go defers inside a single spec node: separate Ginkgo cleanup nodes
	// would not establish that SDL_ttf teardown is on this same OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	Expect(ttf.Init()).To(BeTrue(), "SDL_ttf: %s", sdl.GetError())
	defer ttf.Quit()
	stream := sdl.IOFromConstMem(f.data)
	Expect(stream).NotTo(BeNil())
	font := ttf.OpenFontIO(stream, true, 20)
	Expect(font).NotTo(BeNil(), "SDL_ttf: %s", sdl.GetError())
	defer ttf.CloseFont(font)
	check(font)
}

func (l textLayout) expectCurrentSize(font *ttf.Font, value string) {
	// This is the same native measurement used by Platform.MeasureText, on
	// the very same font, without needing a window or a render text engine.
	var w, h int32
	Expect(ttf.GetStringSize(font, value, uint64(len(value)), &w, &h)).To(BeTrue())
	Expect(l.width).To(Equal(w))
	Expect(l.height).To(Equal(h))
}

var _ = Describe("Native SDL_ttf text layout proof", func() {
	regular := textLayoutFixture{data: goregular.TTF}
	icon := textLayoutFixture{data: icons.FontTTF}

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

	It("measures Go Regular and maps multibyte offsets and native point hits", func() {
		regular.withFont(func(font *ttf.Font) {
			const value = "AéB"
			layout, err := probeTextLayout(font, value)
			Expect(err).NotTo(HaveOccurred())
			layout.expectCurrentSize(font, value)
			Expect(layout.clusters).To(HaveLen(3))
			for i, offsets := range [][2]int{{0, 1}, {1, 3}, {3, 4}} {
				c := layout.clusters[i]
				Expect([2]int{c.start, c.end}).To(Equal(offsets))
				Expect(c.rect.W).To(BeNumerically(">", 0))
				Expect(c.rect.H).To(BeNumerically(">", 0))
				Expect(layout.caretAt(c.start)).To(Equal(sdl.Rect{X: c.rect.X, Y: c.rect.Y, H: c.rect.H}))
			}
			for _, offset := range []int{-1, 2, len(value) + 1} {
				Expect(layout.caretAt(offset)).Error().To(MatchError(ContainSubstring("not a layout cluster boundary")))
			}
			end, err := layout.caretAt(len(value))
			Expect(err).NotTo(HaveOccurred())
			Expect(end.W).To(BeZero())
			Expect(end.X).To(BeNumerically(">", layout.clusters[2].rect.X))
			middle := layout.clusters[1].rect
			y := middle.Y + middle.H/2
			layout, err = probeTextLayout(font, value,
				sdl.Point{X: -1, Y: y},
				sdl.Point{X: middle.X + middle.W/4, Y: y},
				sdl.Point{X: middle.X + 3*middle.W/4, Y: y},
				sdl.Point{X: end.X, Y: y},
				sdl.Point{X: end.X + 50, Y: y},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(layout.hits).To(Equal([]int{0, 1, 3, 4, 4}))
		})
	})

	It("observes HarfBuzz and keeps a decomposed Go Regular sample in one shaping cluster", func() {
		requireHarfBuzz()
		regular.withFont(func(font *ttf.Font) {
			const value = "e\u0301x"
			layout, err := probeTextLayout(font, value)
			Expect(err).NotTo(HaveOccurred())
			layout.expectCurrentSize(font, value)
			Expect(layout.clusters).To(HaveLen(2))
			first := layout.clusters[0]
			Expect(first.start).To(Equal(0))
			Expect(first.end).To(Equal(len("e\u0301")))
			Expect(layout.clusters[1].start).To(Equal(first.end))
			Expect(layout.caretAt(1)).Error().To(MatchError(ContainSubstring("not a layout cluster boundary")))
			Expect(layout.caretAt(2)).Error().To(MatchError(ContainSubstring("not a layout cluster boundary")))
			layout, err = probeTextLayout(font, value, sdl.Point{X: first.rect.X + first.rect.W - 1, Y: first.rect.H / 2})
			Expect(err).NotTo(HaveOccurred())
			Expect(layout.hits).To(Equal([]int{first.end}))
		})
	})

	It("matches the native endpoint for trailing spaces independently of measured width", func() {
		regular.withFont(func(font *ttf.Font) {
			const value = "A  "
			text := ttf.CreateText(nil, font, value, uint64(len(value)))
			Expect(text).NotTo(BeNil())
			defer ttf.DestroyText(text)
			var nativeEnd ttf.SubString
			Expect(ttf.GetTextSubString(text, int32(len(value)), &nativeEnd)).To(BeTrue())

			layout, err := probeTextLayout(font, value)
			Expect(err).NotTo(HaveOccurred())
			layout.expectCurrentSize(font, value)
			Expect(layout.caretAt(len(value))).To(Equal(nativeEnd.Rect))
			layout, err = probeTextLayout(font, value, sdl.Point{
				X: max(nativeEnd.Rect.X, layout.width) + 10,
				Y: nativeEnd.Rect.Y + nativeEnd.Rect.H/2,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(layout.hits).To(Equal([]int{len(value)}))
		})
	})

	It("preserves embedded icon geometry after repeated native text teardown", func() {
		var snapshot textLayout
		icon.withFont(func(font *ttf.Font) {
			value := string([]rune{icons.IconClose, icons.IconSearch})
			var err error
			snapshot, err = probeTextLayout(font, value)
			Expect(err).NotTo(HaveOccurred())
			Expect(snapshot.clusters).To(HaveLen(2))
			Expect(snapshot.clusters[1].start).To(Equal(len(string(icons.IconClose))))
			Expect(snapshot.clusters[1].end).To(Equal(len(value)))
			Expect(snapshot.clusters[1].rect.W).To(BeNumerically(">", 0))
			for range 100 {
				layout, err := probeTextLayout(font, value)
				Expect(err).NotTo(HaveOccurred())
				Expect(layout).To(Equal(snapshot))
			}
			snapshot.expectCurrentSize(font, value)
		})
		// Caret queries need neither a native text object nor a live font.
		Expect(snapshot.caretAt(snapshot.byteLen)).To(Equal(snapshot.endCaret))
	})

	It("reports empty native text without substituting the legacy font height", func() {
		regular.withFont(func(font *ttf.Font) {
			layout, err := probeTextLayout(font, "", sdl.Point{X: 20, Y: -5})
			Expect(err).NotTo(HaveOccurred())
			Expect(layout.width).To(BeZero())
			Expect(layout.height).To(BeZero())
			Expect(layout.clusters).To(BeEmpty())
			Expect(layout.caretAt(0)).To(Equal(sdl.Rect{}))
			Expect(layout.hits).To(Equal([]int{0}))
			var w, h int32
			Expect(ttf.GetStringSize(font, "", 0, &w, &h)).To(BeTrue())
			Expect(w).To(Equal(layout.width))
			Expect(h).To(BeNumerically(">", layout.height))
		})
	})

	It("terminates traversal at the byte limit", func() {
		regular.withFont(func(font *ttf.Font) {
			value := strings.Repeat("a", maxTextLayoutBytes)
			layout, err := probeTextLayout(font, value)
			Expect(err).NotTo(HaveOccurred())
			Expect(layout.clusters).To(HaveLen(maxTextLayoutBytes))
			Expect(layout.clusters[maxTextLayoutBytes-1].end).To(Equal(len(value)))
			layout.expectCurrentSize(font, value)
		})
	})

	It("rejects a missing font", func() {
		Expect(probeTextLayout(nil, "a")).Error().To(MatchError(ContainSubstring("requires a font")))
	})

	It("rejects a non-LTR font direction without changing it", func() {
		requireHarfBuzz()
		regular.withFont(func(font *ttf.Font) {
			Expect(ttf.SetFontDirection(font, ttf.DirectionRtl)).To(BeTrue())
			Expect(probeTextLayout(font, "a")).Error().To(MatchError(ContainSubstring("font direction")))
			Expect(ttf.GetFontDirection(font)).To(Equal(ttf.DirectionRtl))
		})
	})

	It("rejects points outside the safe native search range", func() {
		regular.withFont(func(font *ttf.Font) {
			Expect(probeTextLayout(font, "a", sdl.Point{Y: -maxTextLayoutPixels - 1})).Error().To(MatchError(ContainSubstring("pixel range")))
		})
	})

	DescribeTable("rejects unsupported input before creating native text", func(value, message string) {
		regular.withFont(func(font *ttf.Font) {
			Expect(probeTextLayout(font, value)).Error().To(MatchError(ContainSubstring(message)))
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
