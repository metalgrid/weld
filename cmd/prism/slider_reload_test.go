package main

import (
	"os"
	"path/filepath"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism slider binding", func() {
	const light, dark = "light.css", "dark.css"
	var dir string
	var g *gallery
	write := func(file, rules string) {
		GinkgoHelper()
		Expect(os.WriteFile(filepath.Join(dir, file), []byte(rules), 0o600)).To(Succeed())
	}

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		write("base.css", `
			.slider { padding: 0; }
			.slider::part(track) { height: 6px; background-color: #222; }
			.slider::part(thumb) { width: 16px; height: 16px; background-color: #333; }
		`)
		write(light, "")
		write(dark, "")
		var err error
		g, err = newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
	})

	paint := func(cell ui.Rect) []ui.PaintCommand {
		GinkgoHelper()
		g.hits = g.hits[:0]
		g.body = cell
		p := &painter{styledFrame: g.theme.current(), ctx: ui.NewPaintContext(ui.Point{})}
		v := galleryView{painter: p, g: g, content: true}
		v.slider(cell)
		Expect(v.err).NotTo(HaveOccurred())
		h, ok := g.find(level)
		Expect(ok).To(BeTrue())
		Expect(h.rect).To(Equal(cell))
		Expect(h.target).To(BeIdenticalTo(g.levelControl))
		return p.ctx.Commands()
	}

	It("keeps the same slider and capture when reloading its geometry and repainting at a new cell", func() {
		slider := g.levelControl
		paint(rect(12, 20, 180, 34))
		Expect(g.event(ui.Event{Type: ui.EventPointerDown, Pointer: ui.Point{X: 61, Y: 37}})).To(BeTrue())
		Expect(g.slider.Value()).To(Equal(float32(25)))

		write(light, `
			.slider:active { padding: 10px; }
			.slider:active::part(thumb) { width: 40px; background-color: #ace; }
		`)
		g.reloadTheme()
		Expect(g.problem).To(BeFalse())
		Expect(g.levelControl).To(BeIdenticalTo(slider))
		Expect(g.focus).To(Equal(level))
		Expect(g.slider.Value()).To(Equal(float32(25)))
		Expect(paint(rect(112, 80, 180, 34))).To(ContainElement(And(
			HaveField("Rect", rect(152, 89, 40, 16)),
			HaveField("Color", ui.Color{R: 0xaa, G: 0xcc, B: 0xee, A: 255}),
		)))

		// The reloaded track spans x=142..262. The captured release at
		// three quarters is outside the moved cell vertically.
		Expect(g.event(ui.Event{Type: ui.EventPointerUp, Pointer: ui.Point{X: 232, Y: 120}})).To(BeTrue())
		Expect(g.slider.Value()).To(Equal(float32(75)))
	})

	DescribeTable("rejects edits in an inactive palette that break a fixed slider cell",
		func(mode css.Theme, activeFile, inactiveFile, diagnostic, rule string) {
			Expect(g.theme.SwitchTheme(mode)).To(Succeed())
			before := g.theme.current()
			write(activeFile, `.slider::part(thumb) { background-color: #ace; }`)
			write(inactiveFile, rule)
			Expect(g.theme.refresh()).To(MatchError(And(ContainSubstring(diagnostic),
				ContainSubstring(".slider slider state 0x7"), ContainSubstring("nonzero margin or outward host shadow"))))
			Expect(g.theme.current()).To(Equal(before))
		},
		Entry("margin in dark", css.ThemeLight, light, dark, "validate dark palette",
			`.slider:hover:focus:active { margin: 1px; }`),
		Entry("outward host shadow in light", css.ThemeDark, dark, light, "validate light palette",
			`.slider:hover:focus:active { shadow: 0 0 2 0 #123; }`),
	)

	It("clears the hit and cancels capture on a slider layout failure", func() {
		g.selectTab(inputs)
		size := ui.Size{Width: defaultWidth, Height: defaultHeight}
		Expect(g.frame(size, nil, nil)).Error().NotTo(HaveOccurred())
		h, ok := g.find(level)
		Expect(ok).To(BeTrue())
		p := ui.Point{X: h.rect.X + h.rect.Width/2, Y: h.rect.Y + h.rect.Height/2}
		Expect(g.event(ui.Event{Type: ui.EventPointerDown, Pointer: p})).To(BeTrue())
		Expect(g.press).To(Equal(level))
		value := g.slider.Value()

		// Bypass publication validation to reach the runtime layout failure.
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{
			Key: "slider", Classes: []string{"slider"}, States: []presentation.State{hovered | pressed},
		}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload([]css.Source{{Name: "unchecked", Text: `.slider { margin: 1px; }`}}, nil, nil)).To(Succeed())
		previous := g.theme
		g.theme = &themeStyles{Bindings: bindings}
		commands, err := g.frame(size, nil, nil)
		Expect(err).To(MatchError(ContainSubstring("fixed border box")))
		Expect(commands).To(BeNil())
		Expect(g.hits).To(BeEmpty())
		Expect(g.press).To(BeEmpty())
		Expect(g.hover).To(BeEmpty())
		Expect(g.focus).To(Equal(level))
		Expect(g.levelControl.StateMetadata().Active).To(BeFalse())

		g.theme = previous
		Expect(g.frame(size, nil, nil)).Error().NotTo(HaveOccurred())
		Expect(g.event(ui.Event{Type: ui.EventPointerUp, Pointer: ui.Point{X: h.rect.X, Y: p.Y}})).To(BeFalse())
		Expect(g.slider.Value()).To(Equal(value))
	})
})
