package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism file-themed progress bar", func() {
	palettes := []struct {
		name string
		mode css.Theme
		inks progressParityInks
	}{
		{"light", css.ThemeLight, progressParityInks{0x7284a1, 0xc6d9ed, 0x2162e8, 0x174fc5}},
		{"dark", css.ThemeDark, progressParityInks{0x8999bd, 0x2b3a52, 0xb7a0ff, 0x9a84e5}},
	}
	const wide = 128.5
	cases := []progressParityCase{
		{name: "zero", width: wide},
		{name: "partial", width: wide, percent: 37.5, fillWidth: 47.4375},
		{name: "full", width: wide, percent: 100, fillWidth: 126.5},
		{name: "narrow partial with width-limited corners", width: 7.25, percent: 37.5, fillWidth: 1.96875},
		{name: "partial with a viewport cutting through the fill", width: wide, percent: 37.5, fillWidth: 47.4375,
			clip: new(ui.Rect{X: 16.625, Y: 65.25, Width: 30.5, Height: 10.5})},
	}
	for _, p := range palettes {
		Context(p.name, func() {
			for _, c := range cases {
				It("matches the pinned commands in the gallery and public widget at "+c.name, func() {
					g, err := newGallery(testThemeDir, p.mode)
					Expect(err).NotTo(HaveOccurred())
					g.slider.SetValue(c.percent)
					want := c.referenceCommands(p.inks)
					Expect(c.galleryCommands(g)).To(Equal(want), "ordered gallery progress paint")
					Expect(c.widgetCommands(p.mode)).To(Equal(want), "ordered public ProgressBar paint")
				})
			}
		})
	}
})

var _ = Describe("Prism progress binding", func() {
	const light, dark = "light.css", "dark.css"
	var dir string
	var sources map[string]string
	var g *gallery
	c := progressParityCase{width: 128.5, fillWidth: 47.4375}
	lightInks := progressParityInks{0x7284a1, 0xc6d9ed, 0x2162e8, 0x174fc5}
	darkInks := progressParityInks{0x8999bd, 0x2b3a52, 0xb7a0ff, 0x9a84e5}
	edit := func(file, rules string) {
		GinkgoHelper()
		Expect(os.WriteFile(filepath.Join(dir, file), []byte(sources[file]+"\n"+rules), 0o600)).To(Succeed())
	}

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		sources = make(map[string]string)
		for _, file := range []string{"base.css", light, dark} {
			data, err := os.ReadFile(filepath.Join(testThemeDir, file))
			Expect(err).NotTo(HaveOccurred())
			sources[file] = string(data)
			edit(file, "")
		}
		var err error
		g, err = newGallery(dir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		g.slider.SetValue(37.5)
	})

	It("keeps slider progress live across paint edits and clips decorative effects to the viewport", func() {
		Expect(c.galleryCommands(g)).To(Equal(c.referenceCommands(lightInks)))
		edit(light, `
			.progress { border-color: #963; }
			.progress::part(fill) { color: #eab; background-color: #735; }
			.progress::part(shadow) { height: 2px; margin-top: 0; background-color: #123; }
		`)
		before := g.theme.current()
		g.reloadTheme()
		Expect(g.problem).To(BeFalse())
		Expect(g.theme.current().Generation()).To(Equal(before.Generation() + 1))
		Expect(g.slider.Value()).To(Equal(float32(37.5)))

		edited := progressParityInks{0x996633, lightInks.track, 0xeeaabb, 0x773355}
		visible := c
		visible.clip = new(ui.Rect{X: 5, Y: 58, Width: 145, Height: 25})
		want := visible.referenceCommands(edited)
		shadow := ui.PaintCommand{Type: ui.PaintShadow, Rect: want[0].Rect, Clip: visible.clip,
			Color: ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}, Shadow: ui.Shadow{Radius: 7, Blur: 2}}
		Expect(visible.galleryCommands(g)).To(Equal(append([]ui.PaintCommand{shadow}, want...)))

		clipped := c
		clipped.clip = new(ui.Rect{X: 5, Y: 63, Width: 145, Height: 25})
		Expect(clipped.galleryCommands(g)).To(Equal(clipped.referenceCommands(edited)), "suppress only the shadow that crosses the viewport")
		g.setFocus(level, true)
		Expect(g.event(ui.Event{Type: ui.EventKeyDown, Key: "End"})).To(BeTrue())
		clipped.fillWidth = 126.5
		Expect(clipped.galleryCommands(g)).To(Equal(clipped.referenceCommands(edited)))
		Expect(g.event(ui.Event{Type: ui.EventKeyDown, Key: "Home"})).To(BeTrue())
		clipped.fillWidth = 0
		Expect(clipped.galleryCommands(g)).To(Equal(clipped.referenceCommands(edited)))
	})

	It("reloads CSS fill padding without moving the bar or changing progress", func() {
		before := c.galleryCommands(g)
		Expect(before).To(Equal(c.referenceCommands(lightInks)))
		checkFill := func(want ui.Rect) {
			GinkgoHelper()
			g.reloadTheme()
			Expect(g.problem).To(BeFalse())
			Expect(g.slider.Value()).To(Equal(float32(37.5)))
			commands := c.galleryCommands(g)
			Expect(commands).To(HaveLen(3))
			Expect(commands[:2]).To(Equal(before[:2]), "the bar border and track stay in place")
			Expect(commands[2].Type).To(Equal(ui.PaintGradient))
			Expect(commands[2].Rect).To(Equal(want))
		}

		edit(light, `.progress { padding: 3px; }`)
		checkFill(ui.Rect{X: 15.375, Y: 66.75, Width: 45.9375, Height: 8})

		noInset := ui.Rect{X: 12.375, Y: 63.75, Width: 48.1875, Height: 14}
		edit(light, `.progress { padding: 0; }`)
		checkFill(noInset)

		// With neither sheet setting padding, no Go fallback should add an inset.
		sources["base.css"] = strings.Replace(sources["base.css"], `.progress { height: 14px; padding: 1px;`, `.progress { height: 14px;`, 1)
		edit("base.css", "")
		edit(light, "")
		checkFill(noInset)
	})

	DescribeTable("rejects fixed-cell insets in either inactive palette without publishing any edits",
		func(mode, other css.Theme, activeFile, inactiveFile, diagnostic, rule string, activeInks, inactiveInks progressParityInks) {
			Expect(g.theme.SwitchTheme(mode)).To(Succeed())
			before := g.theme.current()
			edit(activeFile, `.progress::part(fill) { background-color: #123; }`)
			edit(inactiveFile, rule)
			Expect(g.theme.refresh()).To(MatchError(And(ContainSubstring(diagnostic),
				ContainSubstring(".progress progress bar state 0x0"), ContainSubstring("nonzero margin or outward host shadow"))))
			Expect(g.theme.current()).To(Equal(before))
			Expect(c.galleryCommands(g)).To(Equal(c.referenceCommands(activeInks)))
			Expect(g.theme.SwitchTheme(other)).To(Succeed())
			Expect(c.galleryCommands(g)).To(Equal(c.referenceCommands(inactiveInks)))
		},
		Entry("margin in dark", css.ThemeLight, css.ThemeDark, light, dark, "validate dark palette",
			`.progress { margin: 1px; }`, lightInks, darkInks),
		Entry("outward host shadow in light", css.ThemeDark, css.ThemeLight, dark, light, "validate light palette",
			`.progress { shadow: 0 0 2 0 #123; }`, darkInks, lightInks),
	)

	It("records a progress layout failure without appending widget paint", func() {
		view := galleryView{g: g, painter: &painter{styledFrame: g.theme.current(), ctx: c.context()}}
		view.progress(ui.Rect{Width: float32(math.Inf(1)), Height: progressParityH}, .5)
		Expect(view.err).To(MatchError(ContainSubstring("progress bar maximum width must be finite")))
		Expect(view.ctx.Commands()).To(BeEmpty())
		Expect(c.galleryCommands(g)).To(Equal(c.referenceCommands(lightInks)))
	})
})

const (
	progressParityX    = 12.375
	progressParityRowY = 20.75
	progressParityY    = 63.75
	progressParityH    = 14
)

type progressParityCase struct {
	name                      string
	width, percent, fillWidth float32
	clip                      *ui.Rect
}

type progressParityInks struct{ border, track, fillTop, fillBottom uint32 }

func (c progressParityCase) context() *ui.PaintContext {
	ctx := ui.NewPaintContext(ui.Point{})
	if c.clip != nil {
		ctx.SetClip(*c.clip)
	}
	return ctx
}

func (c progressParityCase) galleryCommands(g *gallery) []ui.PaintCommand {
	GinkgoHelper()
	view := galleryView{
		g: g,
		painter: &painter{
			styledFrame: g.theme.current(), ctx: c.context(), effectsClip: c.clip,
			measured: make(map[textKey]ui.Size),
		},
	}
	row := ui.Rect{X: progressParityX, Y: progressParityRowY, Width: c.width + 48, Height: 70}
	g.hits = g.hits[:0]
	Expect(view.valueControls(row)).To(Equal(float32(progressParityY + progressParityH)))
	Expect(view.err).NotTo(HaveOccurred())

	// The progress layers are below the 34-unit slider/stepper row. Keep every
	// non-text layer in that region, without filtering by color, shape, or clip.
	var progress []ui.PaintCommand
	for _, cmd := range view.ctx.Commands() {
		if cmd.Rect.Y >= row.Y+34 && cmd.Type != ui.PaintText {
			progress = append(progress, cmd)
		}
	}
	return progress
}

func (c progressParityCase) referenceCommands(inks progressParityInks) []ui.PaintCommand {
	// Use literal palette values and geometry, not the gallery's style or paint helpers.
	rgb := func(n uint32) ui.Color {
		return ui.Color{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}
	}
	inner := ui.Rect{X: 13.375, Y: 64.75, Width: c.width - 2, Height: 12}
	gradient := func(bounds ui.Rect, radius float32, from, to uint32) ui.PaintCommand {
		return ui.PaintCommand{Type: ui.PaintGradient, Rect: bounds, Clip: c.clip,
			RoundedRect: ui.RoundedRect{Radius: radius},
			Gradient:    ui.Gradient{From: rgb(from), To: rgb(to), Direction: ui.GradientToBottom}}
	}
	commands := []ui.PaintCommand{
		{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: progressParityX, Y: progressParityY, Width: c.width, Height: progressParityH},
			Clip: c.clip, Color: rgb(inks.border), RoundedRect: ui.RoundedRect{Radius: min(7, c.width/2)}},
		gradient(inner, min(6, inner.Width/2), inks.track, inks.track),
	}
	if c.fillWidth > 0 {
		inner.Width = c.fillWidth
		commands = append(commands, gradient(inner, min(6, c.fillWidth/2), inks.fillTop, inks.fillBottom))
	}
	return commands
}

func (c progressParityCase) widgetCommands(mode css.Theme) []ui.PaintCommand {
	GinkgoHelper()
	bar := widget.NewProgressBar("parity-progress", c.percent/100, widget.DefaultStyle())
	bar.SetStyleClasses("progress")
	theme, err := widget.LoadFileTheme(filepath.Join(testThemeDir, "base.css"),
		filepath.Join(testThemeDir, "light.css"), filepath.Join(testThemeDir, "dark.css"), bar)
	Expect(err).NotTo(HaveOccurred())
	Expect(theme.SetDark(mode == css.ThemeDark)).To(Succeed())
	size := ui.Size{Width: c.width, Height: progressParityH}
	Expect(bar.Layout(nil, ui.Constraints{Min: size, Max: size})).To(Equal(size))
	ctx := c.context().Child(ui.Point{X: progressParityX, Y: progressParityY})
	bar.Paint(ctx)
	return ctx.Commands()
}
