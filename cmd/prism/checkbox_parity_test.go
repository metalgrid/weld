package main

import (
	"path/filepath"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	checkboxParityID    ui.ID = "parity-check"
	checkboxParityLabel       = "Sync files"
)

var _ = Describe("Prism file-themed checkbox", Ordered, ContinueOnFailure, func() {
	wide := rect(0, 0, 160, 80)
	glowEdge := rect(10, 0, 150, 80) // The whole row fits, but the glow crosses the viewport edge.
	partial := rect(16.625, 24.25, 99.5, 20.5)
	cases := []checkboxParityCase{
		{name: "unchecked", border: checkboxParityInk{0x7785a0, 0x8999bd}},
		{name: "checked", checked: true, border: checkboxParityInk{0x375fb9, 0xb0c0ff}},
		{name: "hover", state: ui.StateMetadata{Hover: true}, border: checkboxParityInk{0x6175a3, 0x9db2ff}},
		{name: "active", state: ui.StateMetadata{Hover: true, Active: true}, border: checkboxParityInk{0x3f70d2, 0xb0c0ff}},
		{name: "focus with room for glow", state: ui.StateMetadata{Focus: true}, clip: &wide, glow: true, border: checkboxParityInk{0x44318f, 0xdce5ff}},
		{name: "checked focus with only glow clipped", checked: true, state: ui.StateMetadata{Focus: true}, clip: &glowEdge, border: checkboxParityInk{0x44318f, 0xdce5ff}},
		{name: "checked focus hover and active with row clipped", checked: true, state: ui.StateMetadata{Focus: true, Hover: true, Active: true}, clip: &partial, cutRow: true, border: checkboxParityInk{0x44318f, 0xdce5ff}},
		{name: "disabled", state: ui.StateMetadata{Disabled: true}, border: checkboxParityInk{0xd4d7e1, 0x3b4359}},
		{name: "disabled checked", checked: true, state: ui.StateMetadata{Disabled: true}, border: checkboxParityInk{0xd4d7e1, 0x3b4359}},
		{name: "narrow checked caption", checked: true, narrow: true, border: checkboxParityInk{0x375fb9, 0xb0c0ff}},
	}
	palettes := []struct {
		name string
		mode css.Theme
	}{{"light", css.ThemeLight}, {"dark", css.ThemeDark}}
	layout := &ui.LayoutContext{Measure: func(text, font string, _ float32) (ui.Size, error) {
		if font == icons.FontIdentifier {
			return ui.Size{Width: 7.5, Height: 9.5}, nil
		}
		return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 14}, nil
	}}
	var frames map[css.Theme]styledFrame
	var theme *widget.FileTheme
	state := widget.NewCheckboxState()
	box := widget.NewCheckbox(checkboxParityID, checkboxParityLabel, state, widget.DefaultStyle(), nil)
	box.SetStyleClasses("check")
	BeforeAll(func() {
		galleryTheme, err := newThemeStyles(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		frames = make(map[css.Theme]styledFrame, len(palettes))
		for _, p := range palettes {
			Expect(galleryTheme.SwitchTheme(p.mode)).To(Succeed())
			frames[p.mode] = galleryTheme.current()
		}
	})

	It("pins the independent gallery reference", func() {
		for _, p := range palettes {
			for _, c := range cases {
				By(p.name + ": " + c.name)
				c.checkGallery(frames[p.mode], layout, p.mode)
			}
		}
	})

	Context("ordinary widget parity", func() {
		for _, p := range palettes {
			for _, c := range cases {
				It(p.name+": "+c.name, func() {
					if theme == nil {
						var err error
						theme, err = widget.LoadFileTheme(filepath.Join(testThemeDir, "base.css"),
							filepath.Join(testThemeDir, "light.css"), filepath.Join(testThemeDir, "dark.css"), box)
						Expect(err).NotTo(HaveOccurred(), "ordinary Checkbox must load the shipped .check theme")
					}
					Expect(theme.SetDark(p.mode == css.ThemeDark)).To(Succeed())
					state.SetChecked(c.checked)
					box.SetStateMetadata(c.state)
					c.checkWidget(box, state, frames[p.mode], layout)
				})
			}
		}
	})
})

type checkboxParityInk [2]uint32

func (ink checkboxParityInk) color(mode css.Theme) ui.Color {
	rgb := ink[0]
	if mode == css.ThemeDark {
		rgb = ink[1]
	}
	return ui.Color{R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb), A: 255}
}

type checkboxParityCase struct {
	name                          string
	state                         ui.StateMetadata
	checked, narrow, glow, cutRow bool
	clip                          *ui.Rect
	border                        checkboxParityInk
}

func (c checkboxParityCase) row() ui.Rect {
	width := float32(120.5)
	if c.narrow {
		width = 53.75
	}
	return rect(12.375, 20.75, width, 28)
}

func (c checkboxParityCase) context() *ui.PaintContext {
	ctx := ui.NewPaintContext(ui.Point{})
	if c.clip != nil {
		ctx.SetClip(*c.clip)
	}
	return ctx
}

func (c checkboxParityCase) gallery(frame styledFrame, layout *ui.LayoutContext, shared bool) ([]ui.PaintCommand, *gallery, *widget.CheckboxState) {
	GinkgoHelper()
	state := widget.NewCheckboxState()
	state.SetChecked(c.checked)
	// The gallery owns the paint; the target exists only for disabled state and input.
	box := widget.NewCheckbox(checkboxParityID, checkboxParityLabel, state, widget.DefaultStyle(), nil)
	box.SetStateMetadata(ui.StateMetadata{Disabled: c.state.Disabled})
	g := &gallery{body: c.row()}
	if c.clip != nil {
		g.body = *c.clip
	}
	if c.state.Focus {
		g.focus, g.keyboard = box.ID(), true
	}
	if c.state.Hover {
		g.hover = box.ID()
	}
	if c.state.Active {
		g.press = box.ID()
	}
	ctx := c.context()
	v := galleryView{g: g, content: true, painter: &painter{
		styledFrame: frame, ctx: ctx, effectsClip: c.clip, layout: *layout, measured: make(map[textKey]ui.Size),
	}}
	if shared {
		ctx.EnableAccessibilityBounds()
		v.choice(c.row(), box, "check", checkboxParityLabel, "Space", c.checked)
		checkChoicePaintBounds(ctx, box.ID(), c.row(), c.clip)
		Expect(box.Accessibility().Name).To(Equal(checkboxParityLabel))
	} else {
		v.referenceChoice(c.row(), box, "check", checkboxParityLabel, "Space", c.checked)
	}
	Expect(v.err).NotTo(HaveOccurred())
	return ctx.Commands(), g, state
}

func (c checkboxParityCase) checkGallery(frame styledFrame, layout *ui.LayoutContext, mode css.Theme) {
	GinkgoHelper()
	commands, _, _ := c.gallery(frame, layout, false)
	actual, g, state := c.gallery(frame, layout, true)
	Expect(actual).To(Equal(commands), "shared gallery Checkbox versus frozen reference")
	kinds := []string{"rounded rectangle", "gradient", "text"}
	if c.checked {
		kinds = append(kinds, "text")
	}
	if c.glow {
		kinds = append([]string{"shadow"}, kinds...)
	}
	Expect(checkboxPaintKinds(commands)).To(Equal(kinds), "gallery layer order")
	indicator := rect(12.375, 25.75, 18, 18)
	if c.glow {
		glow := commands[0]
		ink := (checkboxParityInk{0x514bb4, 0xa4a8ff}).color(mode)
		ink.A = 0x3a
		if mode == css.ThemeDark {
			ink.A = 0x35
		}
		Expect(glow.Color).To(Equal(ink))
		Expect(glow.Shadow.Blur).To(Equal(float32(4)))
		Expect(glow.Bounds()).To(Equal(rect(8.375, 21.75, 26, 26)))
		Expect(glow.RenderClip()).To(Equal(c.clip))
		commands = commands[1:]
	}
	border, fill, caption := commands[0], commands[1], commands[len(commands)-1]
	Expect(border.Rect).To(Equal(indicator))
	Expect(border.Color).To(Equal(c.border.color(mode)))
	Expect(border.RoundedRect.Radius).To(Equal(float32(4)))
	stroke := float32(1)
	if c.state.Focus {
		stroke = 2
	}
	Expect(fill.Rect).To(Equal(inset(indicator, stroke, stroke)))
	Expect(border.Clip).To(Equal(c.clip))
	Expect(fill.Clip).To(Equal(c.clip))

	text, width := checkboxParityLabel, float32(80)
	if c.narrow {
		text, width = "Sy…", 24
	}
	captionClip := rect(39.375, 20.75, c.row().Width-27, 28)
	iconClip := indicator
	if c.cutRow {
		captionClip = rect(39.375, 24.25, 76.75, 20.5)
		iconClip = rect(16.625, 25.75, 13.75, 18)
	}
	captionInk, markInk := checkboxParityInk{0x292d4b, 0xe9ecf8}, checkboxParityInk{0xffffff, 0x20274c}
	if c.state.Disabled {
		captionInk, markInk = checkboxParityInk{0xa0a5b5, 0x777f98}, checkboxParityInk{0xf7f8fb, 0xa2a9ba}
	}
	Expect(caption).To(Equal(ui.PaintCommand{Type: ui.PaintText, Text: text, FontSize: 14,
		Rect: rect(39, 28, width, 14), Clip: &captionClip, Color: captionInk.color(mode)}))
	if c.checked {
		Expect(commands[2]).To(Equal(ui.PaintCommand{Type: ui.PaintText, Text: string(icons.IconCheck),
			FontPath: icons.FontIdentifier, FontSize: 11.34, Rect: rect(18, 30, 7.5, 9.5), Clip: &iconClip, Color: markInk.color(mode)}))
	}

	row := c.row()
	p := ui.Point{X: row.X + row.Width - 2, Y: row.Y + row.Height/2}
	if c.cutRow {
		Expect(g.hitAt(p).id).To(BeEmpty(), "clipped part of the row is not a hit")
		p.X = c.clip.X + c.clip.Width - 2
	}
	h := g.hitAt(p) // Far past the indicator, near the visible caption end of the row.
	if c.state.Disabled {
		Expect(h.id).To(BeEmpty())
	} else {
		Expect(h.id).To(Equal(checkboxParityID))
		Expect(h.rect).To(Equal(row))
	}
	g.event(ui.Event{Type: ui.EventPointerDown, Pointer: p})
	Expect(g.event(ui.Event{Type: ui.EventPointerUp, Pointer: p})).To(Equal(!c.state.Disabled))
	Expect(state.Checked() != c.checked).To(Equal(!c.state.Disabled), "only an enabled gallery hit toggles the checkbox")
}

func (c checkboxParityCase) checkWidget(box *widget.Checkbox, state *widget.CheckboxState, frame styledFrame, layout *ui.LayoutContext) {
	GinkgoHelper()
	row := c.row()
	size := ui.Size{Width: row.Width, Height: row.Height}
	tight := ui.Constraints{Min: size, Max: size}
	actual, err := box.Layout(layout, tight)
	Expect(err).NotTo(HaveOccurred())
	Expect(actual).To(Equal(size), "tight full-row layout")
	root := c.context()
	root.EnableAccessibilityBounds()
	child := root.Child(ui.Point{X: row.X, Y: row.Y})
	box.Paint(child)
	visible, ok := root.AccessibilityBounds(box.ID())
	Expect(ok).To(BeTrue())
	wantBounds := row
	if c.cutRow {
		wantBounds = *c.clip
	}
	Expect(visible).To(Equal(wantBounds), "clipped row border bounds, not the indicator or glow")
	Expect(box.Accessibility()).To(Equal(ui.Accessibility{Role: ui.RoleCheckbox, Name: checkboxParityLabel,
		Checked: c.checked, Focusable: !c.state.Disabled, Activatable: !c.state.Disabled}))

	stack := ui.NewStack("parity-row", box)
	_, err = stack.Layout(layout, tight)
	Expect(err).NotTo(HaveOccurred())
	var router ui.Router
	Expect(router.Register(stack)).To(Succeed())
	Expect(router.Register(box)).To(Succeed())
	for _, kind := range []ui.EventType{ui.EventPointerDown, ui.EventPointerUp} {
		handled, err := router.Route(ui.Event{Type: kind, Target: stack.ID(), Pointer: ui.Point{X: size.Width - 2, Y: size.Height / 2}})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(Equal(!c.state.Disabled), "route a real hit through the row, not directly to the checkbox ID")
	}
	Expect(state.Checked() != c.checked).To(Equal(!c.state.Disabled), "only an enabled widget hit toggles the checkbox")

	want, _, _ := c.gallery(frame, layout, false)
	got := child.Commands()
	Expect(checkboxPaintKinds(got)).To(Equal(checkboxPaintKinds(want)), "ordered paint layers: widget versus gallery")
	for i, command := range got {
		Expect(command).To(Equal(want[i]), "paint command %d: exact geometry, clip, text, and color", i)
	}
}

func checkboxPaintKinds(commands []ui.PaintCommand) []string {
	names := map[ui.PaintCommandType]string{
		ui.PaintRoundedRect: "rounded rectangle", ui.PaintGradient: "gradient",
		ui.PaintText: "text", ui.PaintShadow: "shadow", ui.PaintRect: "rectangle",
	}
	kinds := make([]string, 0, len(commands))
	for _, command := range commands {
		kinds = append(kinds, names[command.Type])
	}
	return kinds
}
