package main

import (
	"path/filepath"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	switchParityID    ui.ID = "parity-switch"
	switchParityLabel       = "Sync files"
)

var _ = Describe("Prism file-themed switch", Ordered, ContinueOnFailure, func() {
	wide := rect(0, 0, 160, 80)
	glowEdge := rect(10, 0, 150, 80) // The row fits, but the glow crosses the viewport edge.
	partial := rect(16.625, 24.25, 99.5, 20.5)
	cases := []switchParityCase{
		{name: "unchecked"},
		{name: "checked", checked: true},
		{name: "hover and active", state: ui.StateMetadata{Hover: true, Active: true}},
		{name: "focus glow", state: ui.StateMetadata{Focus: true}, clip: &wide, glow: true},
		{name: "checked focus with only glow clipped", checked: true, state: ui.StateMetadata{Focus: true}, clip: &glowEdge},
		{name: "checked focus hover and active with row clipped", checked: true, state: ui.StateMetadata{Focus: true, Hover: true, Active: true}, clip: &partial, cutRow: true},
		{name: "disabled", state: ui.StateMetadata{Disabled: true}},
		{name: "disabled checked", checked: true, state: ui.StateMetadata{Disabled: true}},
		{name: "narrow checked caption", checked: true, narrow: true},
	}
	layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
		return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 14}, nil
	}}
	var galleryTheme *themeStyles
	BeforeAll(func() {
		var err error
		galleryTheme, err = newThemeStyles(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
	})

	palettes := []struct {
		name string
		mode css.Theme
	}{{"light", css.ThemeLight}, {"dark", css.ThemeDark}}
	for _, p := range palettes {
		It("pins the independent gallery reference in "+p.name, func() {
			Expect(galleryTheme.SwitchTheme(p.mode)).To(Succeed())
			for _, c := range cases {
				By(c.name)
				commands, _, _ := c.gallery(galleryTheme.current(), layout, false)
				actual, g, state := c.gallery(galleryTheme.current(), layout, true)
				Expect(actual).To(Equal(commands), "shared gallery Switch versus frozen reference")
				Expect(commands).To(Equal(c.referenceCommands(p.mode)), "ordered gallery commands")
				c.checkGalleryHit(g, state)
			}
		})
	}

	Context("ordinary widget parity", func() {
		for _, p := range palettes {
			for _, c := range cases {
				It(p.name+": "+c.name, func() {
					Expect(galleryTheme.SwitchTheme(p.mode)).To(Succeed())
					want, _, _ := c.gallery(galleryTheme.current(), layout, false)
					got := c.widgetCommands(p.mode, layout)
					Expect(got).To(Equal(want), "exact ordered commands: ordinary Switch versus gallery choice")
				})
			}
		}
	})
})

type switchParityCase struct {
	name                          string
	state                         ui.StateMetadata
	checked, narrow, glow, cutRow bool
	clip                          *ui.Rect
}

func (c switchParityCase) row() ui.Rect {
	if c.narrow {
		return rect(12.375, 20.75, 70.75, 28)
	}
	return rect(12.375, 20.75, 128.5, 28)
}

func (c switchParityCase) context() *ui.PaintContext {
	ctx := ui.NewPaintContext(ui.Point{})
	if c.clip != nil {
		ctx.SetClip(*c.clip)
	}
	return ctx
}

func (c switchParityCase) gallery(frame styledFrame, layout *ui.LayoutContext, shared bool) ([]ui.PaintCommand, *gallery, *widget.SwitchState) {
	GinkgoHelper()
	state := widget.NewSwitchState()
	state.SetChecked(c.checked)
	// The switch is only the input target. The gallery lays out and paints its own choice.
	target := widget.NewSwitch(switchParityID, switchParityLabel, state, widget.DefaultStyle(), nil)
	target.SetStateMetadata(ui.StateMetadata{Disabled: c.state.Disabled})
	g := &gallery{body: c.row()}
	if c.clip != nil {
		g.body = *c.clip
	}
	if c.state.Focus {
		g.focus, g.keyboard = target.ID(), true
	}
	if c.state.Hover {
		g.hover = target.ID()
	}
	if c.state.Active {
		g.press = target.ID()
	}
	ctx := c.context()
	v := galleryView{g: g, content: true, painter: &painter{
		styledFrame: frame, ctx: ctx, effectsClip: c.clip, layout: *layout, measured: make(map[textKey]ui.Size),
	}}
	if shared {
		ctx.EnableAccessibilityBounds()
		v.choice(c.row(), target, "switch", switchParityLabel, "", c.checked)
		checkChoicePaintBounds(ctx, target.ID(), c.row(), c.clip)
		Expect(target.Accessibility().Name).To(Equal(switchParityLabel))
	} else {
		v.referenceChoice(c.row(), target, "switch", switchParityLabel, "", c.checked)
	}
	Expect(v.err).NotTo(HaveOccurred())
	return ctx.Commands(), g, state
}

func (c switchParityCase) referenceCommands(mode css.Theme) []ui.PaintCommand {
	// Keep the expected palette independent of CSS resolution and both renderers.
	type inks struct{ border, top, bottom, thumb, caption uint32 }
	ink := inks{0x7785a0, 0xe4eef9, 0xcbd9eb, 0x506992, 0x3b4160}
	focusInk, activeInk, glowInk := uint32(0x44318f), uint32(0x174fc5), ui.Color{R: 0x51, G: 0x4b, B: 0xb4, A: 0x3a}
	if c.checked {
		ink = inks{0x174fc5, 0x527fdb, 0x2859c4, 0xffffff, 0x3b4160}
	}
	if c.state.Disabled {
		ink = inks{0xd4d7e1, 0xf0f1f5, 0xe6e8ef, 0xf7f8fb, 0x9aa7ba}
	}
	if mode == css.ThemeDark {
		ink = inks{0x8999bd, 0x4b556f, 0x3c455d, 0xf4f6ff, 0xdce2f3}
		focusInk, activeInk, glowInk = 0xdce5ff, 0x8fb6ff, ui.Color{R: 0xa4, G: 0xa8, B: 0xff, A: 0x35}
		if c.checked {
			ink = inks{0xb0c0ff, 0xbdcaff, 0x91a8ff, 0x20274c, 0xdce2f3}
		}
		if c.state.Disabled {
			ink = inks{0x414a60, 0x373f54, 0x2b3245, 0xa2a9ba, 0x8f98b1}
		}
	}
	stroke := float32(1)
	if c.state.Active {
		ink.border = activeInk
	}
	if c.state.Focus {
		ink.border, stroke = focusInk, 2
	}
	rgb := func(n uint32) ui.Color { return ui.Color{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255} }
	track := rect(12.375, 25.75, 35, 18)
	thumbX := float32(14.375)
	if c.checked {
		thumbX = 31.375
	}
	captionClip := rect(56.375, 20.75, c.row().Width-44, 28)
	if c.cutRow {
		captionClip = rect(56.375, 24.25, 59.75, 20.5)
	}
	text, width := switchParityLabel, float32(80)
	if c.narrow {
		text, width = "Sy…", 24
	}
	var commands []ui.PaintCommand
	if c.glow {
		commands = append(commands, ui.PaintCommand{Type: ui.PaintShadow, Rect: track, Clip: c.clip, Color: glowInk,
			Shadow: ui.Shadow{Radius: 9, Blur: 4}})
	}
	return append(commands,
		ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: track, Clip: c.clip, Color: rgb(ink.border), RoundedRect: ui.RoundedRect{Radius: 9}},
		ui.PaintCommand{Type: ui.PaintGradient, Rect: inset(track, stroke, stroke), Clip: c.clip, RoundedRect: ui.RoundedRect{Radius: 9 - stroke},
			Gradient: ui.Gradient{From: rgb(ink.top), To: rgb(ink.bottom), Direction: ui.GradientToBottom}},
		ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: rect(thumbX, 27.75, 14, 14), Clip: c.clip, Color: rgb(ink.thumb), RoundedRect: ui.RoundedRect{Radius: 7}},
		ui.PaintCommand{Type: ui.PaintText, Rect: rect(56, 28, width, 14), Clip: &captionClip, Color: rgb(ink.caption), Text: text, FontSize: 14},
	)
}

func (c switchParityCase) checkGalleryHit(g *gallery, state *widget.SwitchState) {
	GinkgoHelper()
	row := c.row()
	p := ui.Point{X: row.X + row.Width - 2, Y: row.Y + row.Height/2}
	if c.cutRow {
		Expect(g.hitAt(p).id).To(BeEmpty(), "the clipped part of the row is not a hit")
		p.X = c.clip.X + c.clip.Width - 2
	}
	if c.state.Disabled {
		Expect(g.hits).To(BeEmpty())
	} else {
		h := g.hitAt(p)
		Expect(h.id).To(Equal(switchParityID), "the caption side is a hit")
		Expect(h.rect).To(Equal(row))
	}
	g.event(ui.Event{Type: ui.EventPointerDown, Pointer: p})
	Expect(g.event(ui.Event{Type: ui.EventPointerUp, Pointer: p})).To(Equal(!c.state.Disabled))
	Expect(state.Checked() != c.checked).To(Equal(!c.state.Disabled), "only an enabled gallery hit toggles the switch")
}

func (c switchParityCase) widgetCommands(mode css.Theme, layout *ui.LayoutContext) []ui.PaintCommand {
	GinkgoHelper()
	state := widget.NewSwitchState()
	state.SetChecked(c.checked)
	sw := widget.NewSwitch(switchParityID, switchParityLabel, state, widget.DefaultStyle(), nil)
	sw.SetStyleClasses("switch")
	theme, err := widget.LoadFileTheme(filepath.Join(testThemeDir, "base.css"),
		filepath.Join(testThemeDir, "light.css"), filepath.Join(testThemeDir, "dark.css"), sw)
	Expect(err).NotTo(HaveOccurred())
	Expect(theme.SetDark(mode == css.ThemeDark)).To(Succeed())
	sw.SetStateMetadata(c.state)
	row := c.row()
	size := ui.Size{Width: row.Width, Height: row.Height}
	tight := ui.Constraints{Min: size, Max: size}
	Expect(sw.Layout(layout, tight)).To(Equal(size))

	root := c.context()
	root.EnableAccessibilityBounds()
	child := root.Child(ui.Point{X: row.X, Y: row.Y})
	sw.Paint(child)
	bounds := row
	if c.cutRow {
		bounds = *c.clip
	}
	visible, ok := root.AccessibilityBounds(sw.ID())
	Expect(ok).To(BeTrue())
	Expect(visible).To(Equal(bounds), "visible row, not track or glow, is the accessible bound")
	Expect(sw.Accessibility()).To(Equal(ui.Accessibility{Role: ui.RoleSwitch, Name: switchParityLabel,
		Checked: c.checked, Focusable: !c.state.Disabled, Activatable: !c.state.Disabled}))

	stack := ui.NewStack("switch-parity-row", sw)
	Expect(stack.Layout(layout, tight)).To(Equal(size))
	var router ui.Router
	Expect(router.Register(stack)).To(Succeed())
	Expect(router.Register(sw)).To(Succeed())
	for _, kind := range []ui.EventType{ui.EventPointerDown, ui.EventPointerUp} {
		Expect(router.Route(ui.Event{Type: kind, Target: stack.ID(), Pointer: ui.Point{X: size.Width - 2, Y: size.Height / 2}})).
			To(Equal(!c.state.Disabled), "route a caption-side hit through the row, not directly to the switch ID")
	}
	Expect(state.Checked() != c.checked).To(Equal(!c.state.Disabled), "only an enabled widget hit toggles the switch")
	return child.Commands()
}
