package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism retained chrome labels", func() {
	for _, palette := range []struct {
		mode css.Theme
		name string
	}{{css.ThemeLight, "Light"}, {css.ThemeDark, "Dark"}} {
		Context(palette.name, func() {
			It("matches the frozen header, toolbar and footer commands at visibility boundaries", func() {
				g, err := newGallery(testThemeDir, palette.mode)
				Expect(err).NotTo(HaveOccurred())
				for _, width := range []float32{64.25, 369.875, 370, 489.875, 490, 609.875, 610, 700.625} {
					for _, clip := range []*ui.Rect{nil, new(rect(56.125, 3.75, width-67, 117.5))} {
						g.backend = ""
						if clip != nil {
							g.backend = "renderer extended backend"
						}
						view := galleryButtonView(g, clip, chromeMetrics)
						header := rect(0, .375, width, 47.25)
						toolbar := rect(0, 47.625, width, 41.5)
						footer := rect(0, 92.125, width, 34.75)
						view.header(header)
						view.toolbar(toolbar)
						view.footer(footer)
						Expect(view.err).NotTo(HaveOccurred())
						ref := galleryButtonView(g, clip, chromeMetrics)
						ref.frozenChrome(width, palette.name, header, toolbar, footer)
						Expect(ref.err).NotTo(HaveOccurred())
						Expect(view.ctx.Commands()).To(Equal(ref.ctx.Commands()), "width %g, clip %v", width, clip)
					}
				}
			})
		})
	}

	It("snaps the retained label in window coordinates without rounding or double-translating its clip", func() {
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		view := galleryButtonView(g, nil, chromeMetrics)
		parent := ui.NewPaintContext(ui.Point{X: 9.25, Y: 13.25})
		parent.SetClip(rect(60.125, 4.375, 195.25, 33.25))
		view.ctx = parent.Child(ui.Point{X: 1.5, Y: 2.5})
		view.header(rect(0, .375, 400, 47.25))
		Expect(view.err).NotTo(HaveOccurred())
		// The old reference receives absolute geometry. Alignment is rounded in
		// that space, after applying both origins, and the clip is not rounded.
		ref := galleryButtonView(g, new(rect(69.375, 17.625, 195.25, 33.25)), chromeMetrics)
		ref.referenceText(rect(60.75, 16.125, 338, 47.25), "Weld — Widget gallery", "title", 0, left)
		Expect(view.ctx.Commands()).To(ContainElement(ref.ctx.Commands()[0]))
	})

	It("discards a failed fit and reuses measurements in both passes of the recovered frame", func() {
		g, err := newGallery(testThemeDir, css.ThemeDark)
		Expect(err).NotTo(HaveOccurred())
		g.backend = "extended renderer backend"
		size := ui.Size{Width: 960, Height: 1080}
		before, err := g.frame(size, chromeMetrics, nil)
		Expect(err).NotTo(HaveOccurred())
		measurements := make(map[string]int)
		failure := errors.New("backend ellipsis measurement failed")
		measure := func(text, font string, size float32) (ui.Size, error) {
			measurements[text]++
			if text == "EXTENDED REND…" && measurements[text] == 1 {
				return ui.Size{}, failure
			}
			return chromeMetrics(text, font, size)
		}
		g.scroll = g.maxScroll + 24
		commands, err := g.frame(size, measure, nil)
		Expect(err).To(MatchError(failure))
		Expect(err.Error()).To(ContainSubstring("widget: fit label"))
		Expect(commands).To(BeNil())
		Expect(g.hits).To(BeEmpty())
		Expect(g.body).To(BeZero())
		Expect(g.paintContext).To(BeNil())
		Expect(g.intent()).To(Equal(ui.TextInputIntent{}))
		Expect(measurements["EXTENDED RENDERER BACKEND"]).To(Equal(1))
		Expect(measurements["EXTENDED REND…"]).To(Equal(1))

		g.scroll = g.maxScroll + 24
		commands, err = g.frame(size, measure, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(g.scroll).To(BeZero())
		Expect(commands).To(Equal(before))
		Expect(g.intent().Owner).To(Equal(ui.ID("editor")))
		Expect(measurements["EXTENDED RENDERER BACKEND"]).To(Equal(2))
		Expect(measurements["EXTENDED REND…"]).To(Equal(2))
	})

	It("reloads label padding and alignment, but rejects fixed-cell outsets in either palette", func() {
		dir := GinkgoT().TempDir()
		write := func(name, source string) {
			Expect(os.WriteFile(filepath.Join(dir, name+".css"), []byte(source), 0o600)).To(Succeed())
		}
		write("base", `.title, .muted { justify-content: start; } .caption { justify-content: end; }`)
		write("light", `.window { color: #123; }`)
		write("dark", `.window { color: #def; }`)
		g, err := newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		paintTitle := func() ui.PaintCommand {
			view := galleryButtonView(g, nil, chromeMetrics)
			view.header(rect(0, .375, 400, 47.25))
			Expect(view.err).NotTo(HaveOccurred())
			for _, c := range view.ctx.Commands() {
				if c.Text == "Weld — Widget gallery" {
					return c
				}
			}
			Fail("expected the header title")
			return ui.PaintCommand{}
		}
		before, generation := paintTitle(), g.theme.current().Generation()
		Expect(before.Clip).To(Equal(new(rect(52, .375, 336, 47.25))))
		Expect(before.Color).To(Equal(ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}))
		const edit = `.window { color: #456; } .title { padding: 2px 6px 4px 8px; justify-content: end; width: 10px; height: 12px; margin: 0; shadow: 0 0 0 0 #123; }`
		write("light", edit)
		g.reloadTheme()
		Expect(g.problem).To(BeFalse())
		after := paintTitle()
		Expect(after.Clip).To(Equal(new(rect(60, 2.375, 322, 41.25))))
		Expect(after.Rect).To(Equal(rect(230, 15, 152.25, 15.5)))
		Expect(after.Color).To(Equal(ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}))
		Expect(g.theme.current().Generation()).To(Equal(generation + 1))

		for _, invalid := range []struct {
			palette, class, property string
		}{
			{"dark", "caption", "margin-left: 1px;"},
			{"light", "muted", "shadow: 2px 0 0 0 #123;"},
			{"dark", "title", "margin-top: 1px;"},
		} {
			published := g.theme.current()
			write("light", `.window { color: #abc; }`)
			write("dark", `.window { color: #789; }`)
			write(invalid.palette, `.`+invalid.class+` { `+invalid.property+` }`)
			Expect(g.theme.refresh()).To(MatchError(And(
				ContainSubstring("validate "+invalid.palette+" palette"),
				ContainSubstring("."+invalid.class+" label state 0x0"),
				ContainSubstring("fixed border box"),
			)))
			Expect(g.theme.current() == published).To(BeTrue())
			Expect(paintTitle()).To(Equal(after))
			Expect(g.theme.SwitchTheme(css.ThemeDark)).To(Succeed())
			Expect(paintTitle().Color).To(Equal(ui.Color{R: 0xdd, G: 0xee, B: 0xff, A: 255}))
			Expect(g.theme.SwitchTheme(css.ThemeLight)).To(Succeed())
		}
	})
})

func chromeMetrics(text, font string, _ float32) (ui.Size, error) {
	if font == icons.FontIdentifier {
		return ui.Size{Width: 13, Height: 12.25}, nil
	}
	return ui.Size{Width: float32(utf8.RuneCountInString(text)) * 7.25, Height: 15.5}, nil
}

// frozenChrome combines the original chrome cells and their frozen text and
// button painters. Only the unchanged surface renderer and fitting are shared.
func (v *galleryView) frozenChrome(w float32, palette string, head, tool, foot ui.Rect) {
	v.surface(head, "header", 0)
	badge := rect(14, 12, 24, 24)
	v.surface(badge, "prism", 0)
	v.referenceSymbol(badge, gemGlyph, 16, v.style("prism", 0).RGBA("color"))
	v.referenceText(rect(50, .375, w-62, 47.25), "Weld — Widget gallery", "title", 0, left)
	if w >= 490 {
		v.referenceText(rect(w-182, .375, 166, 47.25), "P R I S M   /   G A L L E R Y", "caption", 0, right)
	}
	v.separator(rect(0, 46.625, w, 1))

	v.surface(tool, "toolbar", 0)
	bw, tw := float32(90), float32(100)
	reload, reset := "Reload", "Reset"
	if w < 390 {
		bw, tw, reload, reset, palette = 36, 36, "", "", ""
	}
	v.referenceButton(rect(12, 50.625, min(bw, (w-40)/3), 35.5), "reload", "button", reload, reloadGlyph, 0, nil)
	v.referenceButton(rect(19+bw, 50.625, min(bw, (w-40)/3), 35.5), "reset", "button", reset, resetGlyph, 0, nil)
	v.referenceButton(rect(w-tw-12, 50.625, tw, 35.5), "theme", "button", palette, icons.IconCircleHalf, 0, nil)
	if w >= 610 {
		v.separator(rect(220, 55.625, 1, 25.5))
		v.referenceText(rect(233, 50.625, w-360, 35.5), "Widget samples", "muted", 0, left)
	}
	v.separator(rect(0, 88.125, w, 1))

	v.surface(foot, "statusbar", 0)
	v.separator(rect(0, 92.125, w, 1))
	v.referenceGlyph(rect(11, 92.125, 20, 34.75), icons.IconInfo, "icon", 0)
	items := "4 files · 1 selected"
	if w < 360 {
		items = "4 files"
	}
	infoW := min(170, w*.43)
	v.referenceText(rect(36, 92.125, infoW-36, 34.75), items, "statusbar", 0, left)
	end := w - 10
	if w >= 370 {
		backend := strings.ToUpper(v.g.backend)
		if backend == "" {
			backend = "WELD"
		}
		v.referenceText(rect(w-96, 92.125, 83, 34.75), backend, "caption", 0, right)
		end -= 92
		v.separator(rect(end, 100.125, 1, 18.75))
	}
	end -= 9
	statusW := min(end-infoW, 28+v.measure(v.g.message, "", v.textSize(v.style("statusbar", 0), 14)).Width)
	if statusW >= 30 && end-infoW >= 84 {
		x := end - statusW
		v.referenceGlyph(rect(x+4, 92.125, 18, 34.75), icons.IconCheck, "statusbar", 0)
		v.referenceText(rect(x+28, 92.125, statusW-28, 34.75), v.g.message, "statusbar", 0, right)
	}
}
