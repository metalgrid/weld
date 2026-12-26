package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestGallery(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Prism gallery")
}

const testThemeDir = "../../themes/prism"

var _ = Describe("Prism gallery", func() {
	It("routes live interactions and retains the edited widget state across themes", func() {
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(g.smoke()).To(Succeed())
	})

	DescribeTable("reads edited theme files during smoke rather than resetting to bundled palettes",
		func(edit string, wantError bool) {
			dir := GinkgoT().TempDir()
			for _, name := range []string{"base.css", "light.css", "dark.css"} {
				data, err := os.ReadFile(filepath.Join(testThemeDir, name))
				Expect(err).NotTo(HaveOccurred())
				Expect(os.WriteFile(filepath.Join(dir, name), data, 0600)).To(Succeed())
			}
			g, err := newGallery(dir, css.ThemeDark)
			Expect(err).NotTo(HaveOccurred())
			path := filepath.Join(dir, "light.css")
			original, err := os.ReadFile(path)
			Expect(err).NotTo(HaveOccurred())
			edited := append(original, edit...)
			Expect(os.WriteFile(path, edited, 0600)).To(Succeed())

			err = g.smoke()
			if wantError {
				Expect(err).To(MatchError(ContainSubstring("reload did not publish")))
				Expect(g.problem).To(BeTrue())
				Expect(g.slider.Value()).To(Equal(float32(30)), "failed reload must not proceed to reset")
			} else {
				Expect(err).NotTo(HaveOccurred())
				Expect(g.theme.current().ActiveTheme()).To(Equal(css.ThemeLight))
				Expect(g.theme.current().style("window", 0).RGBA("background-color")).To(Equal(ui.Color{R: 18, G: 52, B: 86, A: 255}))
				Expect(g.message).To(Equal("Samples reset"))
			}
			Expect(os.ReadFile(path)).To(Equal(edited))
		},
		Entry("with a valid local edit", "\n.window { background-color: #123456; }\n", false),
		Entry("with a rejected local edit", "\n.input { margin-top: 1px; }\n", true),
	)

	It("rejects missing and clipped smoke targets rather than clicking an arbitrary point", func() {
		g := &gallery{}
		Expect(g.smokeClick("missing")).To(MatchError(ContainSubstring(`missing hit "missing"`)))
		g.hits = []hit{{id: "clipped", rect: rect(0, 0, 20, 20), content: true}}
		g.body = rect(0, 20, 100, 100)
		Expect(g.smokeClick("clipped")).To(MatchError(ContainSubstring(`hit "clipped" is clipped or covered`)))
	})

	It("routes slider keys only while the slider has Tab focus without a prior pointer press", func() {
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		_, err = g.frame(ui.Size{Width: defaultWidth, Height: defaultHeight}, nil, nil)
		Expect(err).NotTo(HaveOccurred())

		key := func(key ui.Key) bool { return g.event(ui.Event{Type: ui.EventKeyDown, Key: key}) }
		for range len(g.hits) {
			Expect(key("Tab")).To(BeTrue())
			if g.focus == level {
				break
			}
		}
		Expect(g.focus).To(Equal(level))

		steps := []struct {
			key   ui.Key
			value float32
		}{{"ArrowRight", 69}, {"ArrowLeft", 68}, {"Home", 0}, {"End", 100}}
		for _, step := range steps {
			Expect(key(step.key)).To(BeTrue(), string(step.key))
			Expect(g.slider.Value()).To(Equal(step.value), string(step.key))
		}

		Expect(key("Tab")).To(BeTrue())
		Expect(g.focus).NotTo(Equal(level))
		for _, step := range steps {
			Expect(key(step.key)).To(BeFalse(), string(step.key))
			Expect(g.slider.Value()).To(Equal(float32(100)), string(step.key))
		}
	})

	It("keeps both previously published variants when either external sheet is rejected", func() {
		dir := GinkgoT().TempDir()
		for _, name := range []string{"base.css", "light.css", "dark.css"} {
			data, err := os.ReadFile(filepath.Join(testThemeDir, name))
			Expect(err).NotTo(HaveOccurred())
			Expect(os.WriteFile(filepath.Join(dir, name), data, 0600)).To(Succeed())
		}
		g, err := newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		before := g.theme.current()
		Expect(os.WriteFile(filepath.Join(dir, "light.css"), []byte(`.window { color: #ff0000; }`), 0600)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(dir, "dark.css"), []byte(`@import url("https://example.invalid/style.css");`), 0600)).To(Succeed())
		g.reloadTheme()
		after := g.theme.current()
		Expect(g.problem).To(BeTrue())
		Expect(after.Generation()).To(Equal(before.Generation()))
		Expect(after.style("window", 0).RGBA("color")).To(Equal(before.style("window", 0).RGBA("color")))
		g.switchTheme()
		Expect(g.theme.current().ActiveTheme()).To(Equal(css.ThemeDark))

		Expect(os.WriteFile(filepath.Join(dir, "dark.css"), []byte(`.window { color: #ffeedd; }`), 0600)).To(Succeed())
		base, err := os.ReadFile(filepath.Join(dir, "base.css"))
		Expect(err).NotTo(HaveOccurred())
		base = append(base, []byte("\n.header { height: 55px; }\n")...)
		Expect(os.WriteFile(filepath.Join(dir, "base.css"), base, 0600)).To(Succeed())
		g.reloadTheme()
		current := g.theme.current()
		Expect(g.problem).To(BeFalse())
		Expect(current.ActiveTheme()).To(Equal(css.ThemeDark))
		Expect(current.style("window", 0).RGBA("color")).To(Equal(ui.Color{R: 255, G: 238, B: 221, A: 255}))
		Expect(current.style("header", 0).Pixels("height", 0)).To(Equal(float32(55)))
	})

	It("repaints the progress fill from the selected theme after a successful reload", func() {
		dir := GinkgoT().TempDir()
		write := func(name, source string) {
			Expect(os.WriteFile(filepath.Join(dir, name), []byte(source), 0600)).To(Succeed())
		}
		write("base.css", `.progress::part(fill) { color: #ffffff; }`)
		write("light.css", `.progress::part(fill) { background-color: #111111; }`)
		write("dark.css", `.progress::part(fill) { background-color: #222222; }`)
		g, err := newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		paintedFill := func(shade uint8) {
			commands, err := g.frame(ui.Size{Width: defaultWidth, Height: defaultHeight}, nil, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(commands).To(ContainElement(And(HaveField("Type", ui.PaintGradient), HaveField("Gradient", ui.Gradient{
				From: ui.Color{R: 255, G: 255, B: 255, A: 255}, To: ui.Color{R: shade, G: shade, B: shade, A: 255},
			}))))
		}
		paintedFill(0x11)
		g.switchTheme()
		paintedFill(0x22)
		write("dark.css", `.progress::part(fill) { background-color: #333333; }`)
		g.reloadTheme()
		Expect(g.problem).To(BeFalse())
		paintedFill(0x33)
	})

	It("scrolls clipped content into view as keyboard focus advances on a narrow window", func() {
		g, err := newGallery(testThemeDir, css.ThemeDark)
		Expect(err).NotTo(HaveOccurred())
		g.setFocus("", false)
		size := ui.Size{Width: 350, Height: 430}
		_, err = g.frame(size, nil, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(g.maxScroll).To(BeNumerically(">", 0))
		for range len(g.hits) {
			g.event(ui.Event{Type: ui.EventKeyDown, Key: "Tab"})
			_, err = g.frame(size, nil, nil)
			Expect(err).NotTo(HaveOccurred())
			if g.focus == "file-3" {
				h, ok := g.find(g.focus)
				Expect(ok).To(BeTrue())
				Expect(h.rect.Y + h.rect.Height).To(BeNumerically("<=", g.body.Y+g.body.Height))
				return
			}
		}
		Fail("keyboard traversal never reached the final file")
	})

	It("sorts the sample table without losing the selected file", func() {
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		size := ui.Size{Width: 960, Height: 684}
		_, err = g.frame(size, nil, nil)
		Expect(err).NotTo(HaveOccurred())
		g.setFocus("column-2", true)
		Expect(g.event(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		_, err = g.frame(size, nil, nil)
		Expect(err).NotTo(HaveOccurred())
		first, ok := g.find("file-3") // Archive sorts before Dataset, Document and Image.
		Expect(ok).To(BeTrue())
		last, ok := g.find("file-1")
		Expect(ok).To(BeTrue())
		Expect(first.rect.Y).To(BeNumerically("<", last.rect.Y))
		Expect(g.selected).To(Equal(1))
		Expect(g.event(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		_, err = g.frame(size, nil, nil)
		Expect(err).NotTo(HaveOccurred())
		first, _ = g.find("file-3")
		last, _ = g.find("file-1")
		Expect(first.rect.Y).To(BeNumerically(">", last.rect.Y))
	})

	It("paints the slider thumb using the slider's interaction state", func() {
		dir := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(dir, "base.css"), []byte(`
			.slider { padding: 0; }
			.slider::part(thumb) { width: 16px; height: 16px; background-color: #111111; }
			.slider:hover::part(thumb) { background-color: #222222; }
			.slider:focus::part(thumb) { background-color: #333333; }
			.slider:active::part(thumb) { background-color: #444444; }
		`), 0600)).To(Succeed())
		for _, name := range []string{"light.css", "dark.css"} {
			Expect(os.WriteFile(filepath.Join(dir, name), nil, 0600)).To(Succeed())
		}
		g, err := newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		paintedThumb := func(shade uint8) {
			commands, err := g.frame(ui.Size{Width: 960, Height: 730}, nil, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(commands).To(ContainElement(HaveField("Color", ui.Color{R: shade, G: shade, B: shade, A: 255})))
		}
		paintedThumb(0x11)
		h, ok := g.find(level)
		Expect(ok).To(BeTrue())
		pos := ui.Point{X: h.rect.X + h.rect.Width/2, Y: h.rect.Y + h.rect.Height/2}
		g.event(ui.Event{Type: ui.EventPointerMove, Pointer: pos})
		paintedThumb(0x22)
		g.event(ui.Event{Type: ui.EventPointerDown, Pointer: pos})
		paintedThumb(0x44)
		g.event(ui.Event{Type: ui.EventPointerCancel})
		g.setFocus(level, true)
		paintedThumb(0x33)
	})

	It("bounds custom font sizes and shares the GPU key budget across both faces", func() {
		dir := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(dir, "base.css"), []byte(`
			.window, .icon, .input { color: #ffffff; }
			.icon, .input { font-size: 1px; }
			.caption { font-size: 4000px; }
			.input:focus { font-size: 5000px; }
			.title { font-size: 15px; }
			.button { font-size: 16px; }
			.muted { font-size: 17px; }
			.nav { font-size: 18px; }
			.tab { font-size: 19px; }
			.primary { font-size: 20px; }
			.check { font-size: 21px; }
			.radio { font-size: 22px; }
			.switch { font-size: 23px; }
			.column { font-size: 24px; }
			.row { font-size: 25px; }
			.statusbar { font-size: 26px; }
		`), 0600)).To(Succeed())
		for _, name := range []string{"light.css", "dark.css"} {
			Expect(os.WriteFile(filepath.Join(dir, name), nil, 0600)).To(Succeed())
		}
		g, err := newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		commands, err := g.frame(ui.Size{Width: 1920, Height: 1080}, nil, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(commands).To(ContainElements(
			And(HaveField("Text", "Text input"), HaveField("FontSize", float32(6))),
			And(HaveField("Text", "Focused input"), HaveField("FontSize", float32(64))),
		))
		primary, ok := g.find("primary")
		Expect(ok).To(BeTrue())
		Expect(primary.rect.Y - g.body.Y).To(Equal(float32(12 + 64 + 8 + 4)))

		keys := make(map[fontKey]struct{})
		for _, command := range commands {
			if command.Type != ui.PaintText {
				continue
			}
			Expect(command.FontSize).To(BeNumerically(">=", 6))
			Expect(command.FontSize).To(BeNumerically("<=", 64))
			keys[fontKey{command.FontPath, command.FontSize}] = struct{}{}
		}
		Expect(len(keys)).To(BeNumerically("<=", 16))
		Expect(commands).To(ContainElement(And(HaveField("Text", "Modified"), Not(HaveField("FontSize", float32(24))))))
	})

	It("does not leave an editor hit or IME area when its layout fails", func() {
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		size := ui.Size{Width: defaultWidth, Height: defaultHeight}
		_, err = g.frame(size, nil, nil)
		Expect(err).NotTo(HaveOccurred())
		before, ok := g.find("editor")
		Expect(ok).To(BeTrue())

		failure := errors.New("editor measurement failed")
		_, err = g.frame(size, func(text, _ string, _ float32) (ui.Size, error) {
			if text == "Focused input" {
				return ui.Size{}, failure
			}
			return ui.Size{Width: 16, Height: 14}, nil
		}, nil)
		Expect(err).To(MatchError(failure))
		_, ok = g.find("editor")
		Expect(ok).To(BeFalse())
		Expect(g.paintContext).To(BeNil())
		Expect(g.hitAt(ui.Point{X: before.rect.X + 1, Y: before.rect.Y + 1}).id).NotTo(Equal(ui.ID("editor")))
		Expect(g.intent()).To(Equal(ui.TextInputIntent{}))
		Expect(g.focus).To(Equal(ui.ID("editor")))

		_, err = g.frame(size, nil, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(g.intent().Owner).To(Equal(ui.ID("editor")))
	})

	It("discards a failed frame instead of retrying it after a scroll clamp", func() {
		const owner ui.ID = "editor"
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		size := ui.Size{Width: defaultWidth, Height: 1080}
		_, err = g.frame(size, nil, nil)
		Expect(err).NotTo(HaveOccurred())
		before, ok := g.find(owner)
		Expect(ok).To(BeTrue())
		area, ok := g.paintContext.TextInputArea(owner)
		Expect(ok).To(BeTrue())
		Expect(g.maxScroll).To(BeZero())

		failure := errors.New("transient editor measurement failure")
		var measurements int
		var fallback *ui.LayoutContext
		measure := func(text, font string, size float32) (ui.Size, error) {
			if text == "Focused input" {
				measurements++
				if measurements == 1 {
					return ui.Size{}, failure
				}
			}
			return fallback.MeasureText(text, font, size)
		}
		g.scroll = g.maxScroll + 24
		commands, err := g.frame(size, measure, nil)
		Expect(err).To(MatchError(failure))
		_, ok = g.find(owner)
		Expect(ok).To(BeFalse(), "a failed frame must not publish the editor hit from a retry")
		Expect(measurements).To(Equal(1))
		Expect(commands).To(BeNil())
		Expect(g.hits).To(BeEmpty(), "no partial hit map is usable after a failed frame")
		Expect(g.body).To(BeZero())
		Expect(g.paintContext).To(BeNil(), "no partial or stale IME area is usable after a failed frame")
		Expect(g.intent()).To(Equal(ui.TextInputIntent{}))
		Expect(g.focus).To(Equal(owner))

		// A later successful clamp still redraws and publishes the clamped geometry.
		g.scroll = g.maxScroll + 24
		_, err = g.frame(size, measure, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(measurements).To(Equal(3))
		Expect(g.scroll).To(BeZero())
		after, ok := g.find(owner)
		Expect(ok).To(BeTrue())
		Expect(after.rect).To(Equal(before.rect))
		afterArea, ok := g.paintContext.TextInputArea(owner)
		Expect(ok).To(BeTrue())
		Expect(afterArea).To(Equal(area))
		Expect(g.intent().Owner).To(Equal(owner))
	})

	It("refreshes hit and IME geometry on input-only layout after resizing", func() {
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		n := &nativePlatform{size: ui.Size{Width: defaultWidth, Height: defaultHeight}}
		p := &prism{platform: n, gallery: g}
		Expect(p.layoutForInput()).To(Succeed())
		before, ok := g.find("editor")
		Expect(ok).To(BeTrue())
		beforeArea, ok := g.paintContext.TextInputArea("editor")
		Expect(ok).To(BeTrue())

		n.size.Width -= 80
		p.layoutDirty = true
		Expect(p.layoutForInput()).To(Succeed())
		Expect(p.viewport).To(Equal(n.size))
		after, ok := g.find("editor")
		Expect(ok).To(BeTrue())
		Expect(after.rect).NotTo(Equal(before.rect))
		area, ok := g.paintContext.TextInputArea("editor")
		Expect(ok).To(BeTrue())
		Expect(area.Bounds).NotTo(Equal(beforeArea.Bounds))
		Expect(area.Bounds.X).To(BeNumerically(">=", after.rect.X))
		Expect(n.draws).To(BeZero())
	})

	It("emits layered native paint and reports clipped geometry for the focused input", func() {
		g, err := newGallery(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		commands, err := g.frame(ui.Size{Width: 960, Height: 730}, nil, nil)
		Expect(err).NotTo(HaveOccurred())
		for _, kind := range []ui.PaintCommandType{ui.PaintText, ui.PaintGradient, ui.PaintShadow, ui.PaintRoundedRect} {
			Expect(commands).To(ContainElement(HaveField("Type", kind)))
		}
		Expect(g.intent().Owner).To(Equal(ui.ID("editor")))
		area, ok := g.paintContext.TextInputArea("editor")
		Expect(ok).To(BeTrue())
		Expect(area.Cursor).To(BeNumerically(">", area.Bounds.X))
	})
})

func BenchmarkPrismEditor(b *testing.B) {
	g, err := newGallery(testThemeDir, css.ThemeLight)
	if err != nil {
		b.Fatal(err)
	}
	v := galleryView{painter: &painter{styledFrame: g.theme.current()}, g: g}
	bounds := rect(0, 0, 320, 36)
	v.ctx = ui.NewPaintContext(ui.Point{})
	v.editor("editor", bounds)
	if v.err != nil {
		b.Fatal(v.err)
	}
	// Benchmark a warmed, focused widget with a composition already in flight.
	if !g.editors["editor"].box.HandleEvent(nil, ui.Event{
		Target: "editor", Type: ui.EventTextEditing, Text: "候", EditStart: 1,
	}) {
		b.Fatal("editor rejected preedit")
	}
	b.ReportAllocs()
	for b.Loop() {
		v.ctx = ui.NewPaintContext(ui.Point{})
		v.editor("editor", bounds)
		if v.err != nil {
			b.Fatal(v.err)
		}
	}
}

func BenchmarkGalleryInputLayout(b *testing.B) {
	g, err := newGallery(testThemeDir, css.ThemeLight)
	if err != nil {
		b.Fatal(err)
	}
	size := ui.Size{Width: defaultWidth, Height: defaultHeight}
	p := &prism{platform: &nativePlatform{size: size}, gallery: g}
	if err := p.layoutForInput(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		p.layoutDirty = true
		if err := p.layoutForInput(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGalleryFrame(b *testing.B) {
	g, err := newGallery(testThemeDir, css.ThemeLight)
	if err != nil {
		b.Fatal(err)
	}
	size := ui.Size{Width: defaultWidth, Height: defaultHeight}
	if _, err := g.frame(size, nil, nil); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := g.frame(size, nil, nil); err != nil {
			b.Fatal(err)
		}
	}
}
