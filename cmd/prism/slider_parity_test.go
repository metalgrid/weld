package main

import (
	"path/filepath"
	"slices"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	sliderParityMin  = -20
	sliderParityMax  = 180
	sliderParityStep = 2
)

var _ = Describe("Prism file-themed slider parity", func() {
	wide := rect(0, 0, 360, 90)
	glowEdge := rect(0, 0, 192.375, 90) // Full thumb fits, but its glow does not.
	partial := rect(21.625, 34.25, 100.5, 14.5)
	cases := []sliderParityCase{
		{name: "zero"},
		{name: "hover partial", percent: 25, state: ui.StateMetadata{Hover: true}},
		{name: "active full", percent: 100, state: ui.StateMetadata{Hover: true, Active: true}},
		{name: "focus with both glows", percent: 50, state: ui.StateMetadata{Focus: true}, clip: &wide, trackGlow: true, thumbGlow: true},
		{name: "focus hover with only track glow", percent: 100, state: ui.StateMetadata{Focus: true, Hover: true}, clip: &glowEdge, trackGlow: true},
		{name: "focus hover active with clipped surfaces", percent: 25, state: ui.StateMetadata{Focus: true, Hover: true, Active: true}, clip: &partial},
	}
	for _, p := range []struct {
		name string
		mode css.Theme
	}{{"light", css.ThemeLight}, {"dark", css.ThemeDark}} {
		Context(p.name, Ordered, ContinueOnFailure, func() {
			var galleryTheme *themeStyles
			BeforeAll(func() {
				var err error
				galleryTheme, err = newThemeStyles(testThemeDir, p.mode)
				Expect(err).NotTo(HaveOccurred())
			})

			for _, c := range cases {
				It("gallery paints "+c.name, func() {
					got, _ := c.gallery(galleryTheme.current())
					Expect(got).To(Equal(c.reference(p.mode)))
				})
				It("public Slider matches "+c.name, func() {
					want := c.reference(p.mode)
					slider, _ := c.widget(p.mode, nil)
					b := c.bounds()
					ctx := c.context().Child(ui.Point{X: b.X, Y: b.Y})
					slider.Paint(ctx)
					Expect(ctx.Commands()).To(Equal(want), "ordered track, range, thumb and effects")
				})
			}

			It("captures slider drags outside the hit cell and stops on release or cancellation", func() {
				c := sliderParityCase{percent: 50}
				_, g := c.gallery(galleryTheme.current())
				for _, move := range c.gesture() {
					g.event(ui.Event{Type: move.kind, Pointer: move.point})
					Expect(g.slider.Value()).To(Equal(move.percent), move.name)
				}
				Expect(g.focus).To(Equal(level))
				for _, step := range []struct {
					key   ui.Key
					value float32
				}{{"ArrowRight", 26}, {"ArrowLeft", 25}, {"End", 100}, {"Home", 0}} {
					Expect(g.event(ui.Event{Type: ui.EventKeyDown, Key: step.key})).To(BeTrue())
					Expect(g.slider.Value()).To(Equal(step.value))
				}
			})
			It("public Slider maps the same track endpoints and drag", func() {
				c := sliderParityCase{percent: 50}
				var changes []float32
				var router ui.Router
				b := c.bounds()
				slider, state := c.widget(p.mode, func(value float32) { changes = append(changes, value) })
				Expect(router.Register(slider)).To(Succeed())
				for _, move := range c.gesture() {
					local := ui.Point{X: move.point.X - b.X, Y: move.point.Y - b.Y}
					Expect(router.Route(ui.Event{Type: move.kind, Target: slider.ID(), Pointer: local})).
						To(Equal(move.handled), move.name)
					Expect(state.Value()).To(Equal(sliderParityValue(move.percent)), move.name)
				}
				Expect(changes).To(Equal([]float32{sliderParityMin, 30, sliderParityMax, 130, sliderParityMin, 80, 30}))
			})
		})
	}
})

type sliderParityCase struct {
	name                 string
	percent              float32
	state                ui.StateMetadata
	clip                 *ui.Rect
	trackGlow, thumbGlow bool
}

func (c sliderParityCase) bounds() ui.Rect { return rect(12.375, 20.75, 180, 34) }

func (c sliderParityCase) context() *ui.PaintContext {
	ctx := ui.NewPaintContext(ui.Point{})
	if c.clip != nil {
		ctx.SetClip(*c.clip)
	}
	return ctx
}

func (c sliderParityCase) gallery(frame styledFrame) ([]ui.PaintCommand, *gallery) {
	GinkgoHelper()
	b := c.bounds()
	g := &gallery{body: b}
	Expect(g.initSlider()).To(Succeed())
	g.initStepperButtons()
	g.slider.SetValue(c.percent)
	if c.clip != nil {
		g.body = *c.clip
	}
	if c.state.Focus {
		g.setFocus(level, true)
	}
	if c.state.Hover {
		g.hover = level
	}
	if c.state.Active {
		g.press = level
	}
	ctx := c.context()
	v := galleryView{g: g, content: true, painter: &painter{
		styledFrame: frame, ctx: ctx, effectsClip: c.clip, measured: make(map[textKey]ui.Size),
		layout: ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 14}, nil
		}},
	}}
	row := b
	row.Width += 117 + 13 // Shipped gallery reserves this space for the stepper and gap.
	v.valueControls(row)
	Expect(v.err).NotTo(HaveOccurred())
	h, ok := g.find(level)
	Expect(ok).To(BeTrue())
	Expect(h.rect).To(Equal(b))
	Expect(h.target).To(BeIdenticalTo(g.levelControl))

	// Filter by the command's uncut surface, not by clip or paint type:
	// slider shadows belong here, but the adjacent stepper and lower progress do not.
	return slices.DeleteFunc(ctx.Commands(), func(cmd ui.PaintCommand) bool {
		r := cmd.Rect
		return r.X >= b.X+b.Width || r.X+r.Width <= b.X || r.Y >= b.Y+b.Height || r.Y+r.Height <= b.Y
	}), g
}

func (c sliderParityCase) reference(mode css.Theme) []ui.PaintCommand {
	// Keep the palette and geometry independent of the stylesheet resolver and both painters.
	type inks struct{ trackRim, trackWell, rangeTop, rangeBottom, thumbRim, thumbTop, thumbBottom uint32 }
	ink := inks{0x7284a1, 0xc6d9ed, 0x2162e8, 0x174fc5, 0x2456bb, 0xffffff, 0xffffff}
	if mode == css.ThemeDark {
		ink = inks{0x8999bd, 0x2b3a52, 0xb7a0ff, 0x9a84e5, 0x8fb6ff, 0xffffff, 0xe9ecf8}
	}
	if c.state.Hover {
		ink.trackRim, ink.thumbRim = 0x5e7397, 0x20479a
		if mode == css.ThemeDark {
			ink.trackRim, ink.thumbRim = 0x9dadd0, 0xd2dbff
		}
	}
	stroke := float32(1)
	glow := ui.Color{R: 0x51, G: 0x4b, B: 0xb4, A: 0x3a}
	if c.state.Focus {
		stroke, ink.trackRim, ink.thumbRim = 2, 0x44318f, 0x44318f
		if mode == css.ThemeDark {
			ink.trackRim, ink.thumbRim = 0xdce5ff, 0xdce5ff
			ink.thumbTop, ink.thumbBottom = 0x504579, 0x363064
			glow = ui.Color{R: 0xa4, G: 0xa8, B: 0xff, A: 0x35}
		}
	}
	rgb := func(n uint32) ui.Color { return ui.Color{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255} }
	var commands []ui.PaintCommand
	gradient := func(r ui.Rect, radius float32, top, bottom uint32) {
		commands = append(commands, ui.PaintCommand{Type: ui.PaintGradient, Rect: r, Clip: c.clip,
			RoundedRect: ui.RoundedRect{Radius: radius},
			Gradient:    ui.Gradient{From: rgb(top), To: rgb(bottom), Direction: ui.GradientToBottom}})
	}
	surface := func(r ui.Rect, radius float32, rim, top, bottom uint32, showGlow bool) {
		if showGlow {
			commands = append(commands, ui.PaintCommand{Type: ui.PaintShadow, Rect: r, Clip: c.clip, Color: glow,
				Shadow: ui.Shadow{Radius: radius, Blur: 4}})
		}
		commands = append(commands, ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: r, Clip: c.clip, Color: rgb(rim),
			RoundedRect: ui.RoundedRect{Radius: radius}})
		gradient(inset(r, stroke, stroke), radius-stroke, top, bottom)
	}
	surface(rect(20.375, 34.75, 164, 6), 3, ink.trackRim, ink.trackWell, ink.trackWell, c.trackGlow)
	if c.percent > 0 {
		gradient(rect(21.375, 35.75, 162*c.percent/100, 4), 2, ink.rangeTop, ink.rangeBottom)
	}
	surface(rect(12.375+164*c.percent/100, 29.75, 16, 16), 8, ink.thumbRim, ink.thumbTop, ink.thumbBottom, c.thumbGlow)
	return commands
}

func sliderParityValue(percent float32) float32 {
	return sliderParityMin + (sliderParityMax-sliderParityMin)*percent/100
}

func (c sliderParityCase) widget(mode css.Theme, changed func(float32)) (*widget.Slider, *widget.SliderState) {
	GinkgoHelper()
	state := widget.NewSliderState()
	state.SetValue(sliderParityValue(c.percent))
	slider := widget.NewSlider(level, state, sliderParityMin, sliderParityMax, sliderParityStep, widget.DefaultStyle(), changed)
	slider.SetStyleClasses("slider")
	theme, err := widget.LoadFileTheme(filepath.Join(testThemeDir, "base.css"),
		filepath.Join(testThemeDir, "light.css"), filepath.Join(testThemeDir, "dark.css"), slider)
	Expect(err).NotTo(HaveOccurred())
	Expect(theme.SetDark(mode == css.ThemeDark)).To(Succeed())
	slider.SetStateMetadata(c.state)
	b := c.bounds()
	size := ui.Size{Width: b.Width, Height: b.Height}
	Expect(slider.Layout(nil, ui.Constraints{Min: size, Max: size})).To(Equal(size))
	return slider, state
}

type sliderParityMove struct {
	name    string
	kind    ui.EventType
	point   ui.Point
	percent float32
	handled bool
}

func (c sliderParityCase) gesture() []sliderParityMove {
	// Use the pinned endpoints, independent of gallery or widget geometry.
	track := rect(20.375, 34.75, 164, 6)
	at := func(x float32) ui.Point { return ui.Point{X: x, Y: track.Y + track.Height/2} }
	return []sliderParityMove{
		{"press minimum thumb center", ui.EventPointerDown, at(track.X), 0, true},
		{"drag to quarter", ui.EventPointerMove, at(track.X + track.Width/4), 25, true},
		{"snap a small move to the same step", ui.EventPointerMove, at(track.X + track.Width/4 + .375), 25, true},
		{"drag to maximum thumb center", ui.EventPointerMove, at(track.X + track.Width), 100, true},
		{"drag right outside the slider", ui.EventPointerMove, at(c.bounds().X + c.bounds().Width + 2), 100, true},
		{"drag back to three quarters", ui.EventPointerMove, at(track.X + 3*track.Width/4), 75, true},
		{"drag left outside the slider", ui.EventPointerMove, at(c.bounds().X - 2), 0, true},
		{"release at a new value outside the slider", ui.EventPointerUp, ui.Point{X: track.X + track.Width/2, Y: c.bounds().Y - 2}, 50, true},
		{"move without capture", ui.EventPointerMove, at(track.X), 50, false},
		{"press again at quarter", ui.EventPointerDown, at(track.X + track.Width/4), 25, true},
		{"cancel without changing the value", ui.EventPointerCancel, at(track.X), 25, true},
		{"move after cancellation", ui.EventPointerMove, at(track.X), 25, false},
		{"release after cancellation", ui.EventPointerUp, at(track.X), 25, false},
	}
}
