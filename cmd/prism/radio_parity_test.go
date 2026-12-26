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
	radioParityID    ui.ID = "parity-radio"
	radioParityLabel       = "Option A"
)

var _ = Describe("Prism standalone file-themed radio", Ordered, ContinueOnFailure, func() {
	palettes := []radioParityPalette{
		{
			name: "light", mode: css.ThemeLight,
			rest:        radioParityWell{0x7785a0, 0xffffff, 0xf8f9fd},
			chosen:      radioParityWell{0x375fb9, 0x527fdb, 0x3363c8},
			disabled:    radioParityWell{0xd4d7e1, 0xf0f1f5, 0xe6e8ef},
			hoverBorder: 0x6175a3, focusBorder: 0x44318f, glow: ui.Color{R: 0x51, G: 0x4b, B: 0xb4, A: 0x3a},
			caption: 0x292d4b, dot: 0xffffff, disabledCaption: 0xa0a5b5, disabledDot: 0xf7f8fb,
		},
		{
			name: "dark", mode: css.ThemeDark,
			rest:        radioParityWell{0x8999bd, 0x303850, 0x202639},
			chosen:      radioParityWell{0xb0c0ff, 0xb7c6ff, 0x8fa6ff},
			disabled:    radioParityWell{0x3b4359, 0x30364a, 0x272d40},
			hoverBorder: 0x9db2ff, focusBorder: 0xdce5ff, glow: ui.Color{R: 0xa4, G: 0xa8, B: 0xff, A: 0x35},
			caption: 0xe9ecf8, dot: 0x20274c, disabledCaption: 0x777f98, disabledDot: 0xa2a9ba,
		},
	}
	combined := ui.StateMetadata{Focus: true, Hover: true, Active: true}
	cases := []radioParityCase{
		{name: "unselected"},
		{name: "selected", selected: true},
		{name: "selected with focus, hover and active", selected: true, state: combined, glow: true, clip: new(rect(0, 0, 160, 80))},
		{name: "selected at an edge that cuts only the glow", selected: true, state: combined, clip: new(rect(10.125, 0, 149.875, 80))},
		{name: "selected but disabled", selected: true, state: ui.StateMetadata{Disabled: true, Focus: true, Hover: true, Active: true}},
		{name: "hovered with a narrow, partly clipped caption", state: ui.StateMetadata{Hover: true}, width: 50.25,
			clip: new(rect(19.625, 22.25, 38.5, 25.875)), caption: "O…", captionClip: new(rect(39.625, 22.25, 18.5, 25.875))},
		{name: "too narrow for even an ellipsis", width: 33.25},
	}
	layout := ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
		return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 14}, nil
	}}
	var frames map[css.Theme]styledFrame
	BeforeAll(func() {
		theme, err := newThemeStyles(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		frames = make(map[css.Theme]styledFrame, len(palettes))
		for _, p := range palettes {
			Expect(theme.SwitchTheme(p.mode)).To(Succeed())
			frames[p.mode] = theme.current()
		}
	})

	for _, p := range palettes {
		Context(p.name, func() {
			for _, c := range cases {
				It("pins the gallery reference: "+c.name, func() {
					got, _ := c.paintGallery(frames[p.mode], layout, nil, false)
					actual, _ := c.paintGallery(frames[p.mode], layout, nil, true)
					Expect(actual).To(Equal(got), "shared gallery Radio versus frozen reference")
					Expect(got).To(Equal(c.expectedCommands(p)), "ordered gallery commands with exact geometry, colors and clips")
				})
				It("matches through public Radio: "+c.name, func() {
					want, _ := c.paintGallery(frames[p.mode], layout, nil, false)
					_, radio := c.radio(nil)
					theme, err := widget.LoadFileTheme(filepath.Join(testThemeDir, "base.css"),
						filepath.Join(testThemeDir, "light.css"), filepath.Join(testThemeDir, "dark.css"), radio)
					Expect(err).NotTo(HaveOccurred(), "standalone Radio must accept Prism .radio CSS")
					Expect(theme.SetDark(p.mode == css.ThemeDark)).To(Succeed())
					row := c.row()
					box := ui.Size{Width: row.Width, Height: row.Height}
					size, err := radio.Layout(&layout, ui.Constraints{Min: box, Max: box})
					Expect(err).NotTo(HaveOccurred())
					Expect(size).To(Equal(box))
					ctx := c.paintContext().Child(ui.Point{X: row.X, Y: row.Y})
					radio.Paint(ctx)
					Expect(ctx.Commands()).To(Equal(want), "ordered public Radio commands, not a glyph approximation")
				})
			}
		})
	}

	It("routes the shared gallery's whole row to the radio and excludes a disabled row", func() {
		c := radioParityCase{}
		row := c.row()
		// Use blank space near the trailing bottom corner, outside both the indicator and caption.
		point := ui.Point{X: row.X + row.Width - 1, Y: row.Y + row.Height - 1}
		for _, disabled := range []bool{false, true} {
			c.state.Disabled = disabled
			var selections []ui.ID
			state, radio := c.radio(func(id ui.ID) { selections = append(selections, id) })
			_, g := c.paintGallery(frames[css.ThemeLight], layout, radio, true)
			down := ui.Event{Type: ui.EventPointerDown, Pointer: point}
			up := ui.Event{Type: ui.EventPointerUp, Pointer: point}
			if disabled {
				Expect(g.hits).To(BeEmpty())
				g.event(down)
				Expect(g.event(up)).To(BeFalse())
				Expect(g.focus).To(BeEmpty())
				Expect(state.Selected()).To(BeEmpty())
				Expect(selections).To(BeEmpty())
				continue
			}
			Expect(g.hits).To(Equal([]hit{{id: radioParityID, rect: row, target: radio}}))
			g.event(down)
			Expect(state.Selected()).To(BeEmpty(), "selection happens on release, not press")
			Expect(g.event(up)).To(BeTrue())
			Expect(state.Selected()).To(Equal(radioParityID))
			Expect(selections).To(Equal([]ui.ID{radioParityID}))
		}
	})
})

type radioParityWell struct{ border, top, bottom uint32 }

type radioParityPalette struct {
	name                                       string
	mode                                       css.Theme
	rest, chosen, disabled                     radioParityWell
	hoverBorder, focusBorder                   uint32
	caption, dot, disabledCaption, disabledDot uint32
	glow                                       ui.Color
}

type radioParityCase struct {
	name, caption     string
	selected, glow    bool
	state             ui.StateMetadata
	width             float32
	clip, captionClip *ui.Rect
}

func (c radioParityCase) row() ui.Rect {
	width := c.width
	if width == 0 {
		width = 120.5
	}
	return rect(12.625, 20.75, width, 28)
}

func (c radioParityCase) radio(onSelect func(ui.ID)) (*widget.RadioGroupState, *widget.Radio) {
	state := widget.NewRadioGroupState()
	if c.selected {
		state.Select(radioParityID)
	}
	radio := widget.NewRadio(radioParityID, state, radioParityLabel, widget.DefaultStyle(), onSelect)
	radio.SetStyleClasses("radio")
	radio.SetStateMetadata(c.state)
	return state, radio
}

func (c radioParityCase) paintContext() *ui.PaintContext {
	ctx := ui.NewPaintContext(ui.Point{})
	if c.clip != nil {
		ctx.SetClip(*c.clip)
	}
	return ctx
}

func (c radioParityCase) paintGallery(frame styledFrame, layout ui.LayoutContext, radio *widget.Radio, shared bool) ([]ui.PaintCommand, *gallery) {
	GinkgoHelper()
	if radio == nil {
		_, radio = c.radio(nil)
	}
	g := &gallery{}
	if c.state.Focus {
		g.setFocus(radio.ID(), true)
	}
	if c.state.Hover {
		g.hover = radio.ID()
	}
	if c.state.Active {
		g.press = radio.ID()
	}
	ctx := c.paintContext()
	v := galleryView{g: g, painter: &painter{
		styledFrame: frame, ctx: ctx, layout: layout, effectsClip: c.clip, measured: make(map[textKey]ui.Size),
	}}
	if shared {
		ctx.EnableAccessibilityBounds()
		v.choice(c.row(), radio, "radio", radioParityLabel, "", c.selected)
		checkChoicePaintBounds(ctx, radio.ID(), c.row(), c.clip)
	} else {
		v.referenceChoice(c.row(), radio, "radio", radioParityLabel, "", c.selected)
	}
	Expect(v.err).NotTo(HaveOccurred())
	return ctx.Commands(), g
}

func (c radioParityCase) expectedCommands(p radioParityPalette) []ui.PaintCommand {
	well, caption, dot := p.rest, p.caption, p.dot
	if c.selected {
		well = p.chosen
	}
	if c.state.Hover && !c.selected {
		well.border = p.hoverBorder
	}
	stroke := float32(1)
	switch {
	case c.state.Disabled:
		well, caption, dot = p.disabled, p.disabledCaption, p.disabledDot
	case c.state.Focus:
		well.border, stroke = p.focusBorder, 2
	}

	indicator := rect(12.625, 25.75, 18, 18)
	var commands []ui.PaintCommand
	if c.glow {
		commands = append(commands, ui.PaintCommand{Type: ui.PaintShadow, Rect: indicator, Clip: c.clip,
			Color: p.glow, Shadow: ui.Shadow{Blur: 4, Radius: 9}})
	}
	commands = append(commands,
		ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: indicator, Clip: c.clip,
			Color: radioParityColor(well.border), RoundedRect: ui.RoundedRect{Radius: 9}},
		ui.PaintCommand{Type: ui.PaintGradient, Rect: rect(12.625+stroke, 25.75+stroke, 18-2*stroke, 18-2*stroke), Clip: c.clip,
			Gradient:    ui.Gradient{From: radioParityColor(well.top), To: radioParityColor(well.bottom), Direction: ui.GradientToBottom},
			RoundedRect: ui.RoundedRect{Radius: 9 - stroke}},
	)
	if c.selected {
		commands = append(commands, ui.PaintCommand{Type: ui.PaintRoundedRect, Rect: rect(17.395, 30.52, 8.46, 8.46), Clip: c.clip,
			Color: radioParityColor(dot), RoundedRect: ui.RoundedRect{Radius: 4.23}})
	}
	text, clip := c.caption, c.captionClip
	if c.width == 0 {
		text, clip = radioParityLabel, new(rect(39.625, 20.75, 93.5, 28))
	}
	if text != "" {
		commands = append(commands, ui.PaintCommand{Type: ui.PaintText, Rect: rect(40, 28, 8*float32(utf8.RuneCountInString(text)), 14),
			Text: text, Clip: clip, Color: radioParityColor(caption), FontSize: 14})
	}
	return commands
}

func radioParityColor(rgb uint32) ui.Color {
	return ui.Color{R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb), A: 255}
}
