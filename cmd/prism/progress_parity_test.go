package main

import (
	"path/filepath"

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
				It("pins the gallery reference at "+c.name, func() {
					Expect(c.galleryCommands(p.mode)).To(Equal(c.referenceCommands(p.inks)), "ordered progress paint")
				})
				It("matches the gallery with an ordinary ProgressBar at "+c.name, func() {
					want := c.galleryCommands(p.mode)
					Expect(c.widgetCommands(p.mode)).To(Equal(want), "ordered ProgressBar paint versus the gallery progress region")
				})
			}
		})
	}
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

func (c progressParityCase) galleryCommands(mode css.Theme) []ui.PaintCommand {
	GinkgoHelper()
	theme, err := newThemeStyles(testThemeDir, mode)
	Expect(err).NotTo(HaveOccurred())
	slider := widget.NewSliderState()
	slider.SetValue(c.percent)
	view := galleryView{
		g: &gallery{slider: slider},
		painter: &painter{
			styledFrame: theme.current(), ctx: c.context(), effectsClip: c.clip,
			measured: make(map[textKey]ui.Size),
		},
	}
	row := ui.Rect{X: progressParityX, Y: progressParityRowY, Width: c.width + 48, Height: 70}
	view.valueControls(row)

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
