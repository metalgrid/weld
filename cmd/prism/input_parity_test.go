package main

import (
	"path/filepath"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const inputParityID ui.ID = "parity-input"

var _ = Describe("Prism file-themed input", Ordered, func() {
	palettes := []struct {
		name string
		mode css.Theme
		mark ui.Color
	}{
		{"light", css.ThemeLight, ui.Color{R: 0xbc, G: 0xd2, B: 0xff, A: 255}},
		{"dark", css.ThemeDark, ui.Color{R: 0x46, G: 0x5b, B: 0x94, A: 255}},
	}
	bounds := rect(12.375, 20.75, 120.5, 36)
	wide := rect(0, 0, 160, 80)
	partial := rect(28.625, 21.25, 94.5, 21.875)
	cases := []inputParityCase{
		{name: "rest", text: "Weld"},
		{name: "hover", text: "Weld", state: ui.StateMetadata{Hover: true}},
		{name: "focus with a scrolled run and room for glow", text: "abcdefghijklmnopqrstuvwxyz", state: ui.StateMetadata{Focus: true}, clip: &wide},
		{name: "focus and hover with clipped preedit", text: "Weld", state: ui.StateMetadata{Focus: true, Hover: true}, clip: &partial, preedit: "漢かな"},
	}
	layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
		return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 14}, nil
	}}
	var frames map[css.Theme]styledFrame
	BeforeAll(func() {
		theme, err := newThemeStyles(testThemeDir, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		frames = make(map[css.Theme]styledFrame, len(palettes))
		for _, palette := range palettes {
			Expect(theme.SwitchTheme(palette.mode)).To(Succeed())
			frames[palette.mode] = theme.current()
		}
	})

	It("exercises the independent gallery editor reference", func() {
		for _, palette := range palettes {
			for _, c := range cases {
				By(palette.name + ": " + c.name)
				frame := c.paintReference(frames[palette.mode], layout, bounds)
				c.checkReference(frame, bounds, palette.mark)
			}
		}
	})

	It("matches the independent reference through the actual gallery editor", func() {
		for _, palette := range palettes {
			for _, c := range cases {
				By(palette.name + ": " + c.name)
				want := c.paintReference(frames[palette.mode], layout, bounds)
				got := c.paintEditor(frames[palette.mode], layout, bounds, newEditor(inputParityID), (*galleryView).editor)
				Expect(got.visibleCommands()).To(Equal(want.visibleCommands()), "ordered visible commands, with exact geometry and clips")
				Expect(got.area).To(Equal(want.area), "IME candidate area, including its cursor and presence")
			}
		}
	})

	It("uses the 36px natural height and matches the independent reference through public InputBox", func() {
		text := widget.NewTextState()
		box := widget.NewInputBox(inputParityID, text, widget.DefaultStyle(), nil)
		box.SetStyleClasses("input")
		theme, err := widget.LoadFileTheme(filepath.Join(testThemeDir, "base.css"),
			filepath.Join(testThemeDir, "light.css"), filepath.Join(testThemeDir, "dark.css"), box)
		Expect(err).NotTo(HaveOccurred(), "ordinary InputBox must load Prism CSS, including padding: 8.55px")
		for _, palette := range palettes {
			Expect(theme.SetDark(palette.mode == css.ThemeDark)).To(Succeed())
			box.SetStateMetadata(ui.StateMetadata{})
			text.SetText("Weld")
			size, err := box.Layout(layout, ui.Constraints{Max: ui.Size{Width: 200, Height: 100}})
			Expect(err).NotTo(HaveOccurred())
			Expect(size.Height).To(Equal(float32(36)), palette.name+" natural height under loose constraints")

			for _, c := range cases {
				By(palette.name + ": " + c.name)
				want := c.paintReference(frames[palette.mode], layout, bounds)
				text.SetText(c.text)
				box.SetStateMetadata(ui.StateMetadata{})
				box.SetStateMetadata(c.state)
				c.applyPreedit(box)
				dim := ui.Size{Width: bounds.Width, Height: bounds.Height}
				size, err := box.Layout(layout, ui.Constraints{Min: dim, Max: dim})
				Expect(err).NotTo(HaveOccurred())
				Expect(size).To(Equal(dim))
				root := c.paintContext()
				ctx := root.Child(ui.Point{X: bounds.X, Y: bounds.Y})
				box.Paint(ctx)
				root.Append(ctx.Commands())
				got := captureInputParityFrame(root)
				Expect(got.visibleCommands()).To(Equal(want.visibleCommands()), "ordered visible commands, with exact geometry and clips")
				Expect(got.area).To(Equal(want.area), "IME candidate area, including its cursor and presence")
			}
		}
	})
})

type inputParityCase struct {
	name, text string
	state      ui.StateMetadata
	clip       *ui.Rect
	preedit    string
}

func (c inputParityCase) paintContext() *ui.PaintContext {
	ctx := ui.NewPaintContext(ui.Point{})
	if c.clip != nil {
		ctx.SetClip(*c.clip)
	}
	return ctx
}

func (c inputParityCase) applyPreedit(box *widget.InputBox) {
	if c.preedit != "" {
		Expect(box.HandleEvent(nil, ui.Event{
			Type: ui.EventTextEditing, Target: inputParityID, Text: c.preedit, EditStart: 1, EditLength: 1,
		})).To(BeTrue())
	}
}

func (c inputParityCase) paintReference(frame styledFrame, layout *ui.LayoutContext, bounds ui.Rect) inputParityFrame {
	text := widget.NewTextState()
	ed := &editor{text: text, box: widget.NewInputBox(inputParityID, text, widget.DefaultStyle(), nil)}
	return c.paintEditor(frame, layout, bounds, ed, (*galleryView).referenceEditor)
}

func (c inputParityCase) paintEditor(frame styledFrame, layout *ui.LayoutContext, bounds ui.Rect, ed *editor, paint func(*galleryView, ui.ID, ui.Rect)) inputParityFrame {
	ed.text.SetText(c.text)
	g := &gallery{editors: map[ui.ID]*editor{inputParityID: ed}}
	if c.state.Focus {
		g.setFocus(inputParityID, false)
	}
	if c.state.Hover {
		g.hover = inputParityID
	}
	c.applyPreedit(ed.box)
	ctx := c.paintContext()
	v := galleryView{g: g, painter: &painter{
		styledFrame: frame, ctx: ctx, effectsClip: c.clip, layout: *layout,
	}}
	paint(&v, inputParityID, bounds)
	Expect(v.err).NotTo(HaveOccurred())
	return captureInputParityFrame(ctx)
}

// referenceEditor freezes the former Prism layout and well paint. Keep it independent of the gallery editor.
func (v *galleryView) referenceEditor(id ui.ID, r ui.Rect) {
	if !valid(r) {
		return
	}
	g := v.g
	s := v.state(id, 0)
	v.surface(r, "input", s)
	binding := v.binding("input", s)
	style := binding.Slots(presentation.Host)
	ed := g.editors[id]
	// The reusable input owns composition, grapheme edits, shaping, and the
	// platform caret area; the surrounding well is painted from Prism CSS.
	font := v.textSize(style, 14)
	in := widget.Style{
		TextColor:      style.RGBA("color"),
		SelectionColor: binding.Slots(presentation.Mark).RGBA("background-color"),
		FontSize:       font,
		Padding:        min(r.Width/3, style.Pixels("padding-left", 9), max(0, (r.Height-font*1.35)/2)),
	}
	if ed.box == nil {
		ed.box = widget.NewInputBox(id, ed.text, widget.DefaultStyle(), nil)
		ed.box.SetPlaceholder("Type here")
	}
	ed.box.SetStateMetadata(ui.StateMetadata{Focus: g.focus == id})
	dim := ui.Size{Width: r.Width, Height: r.Height}
	if _, err := ed.box.LayoutResolved(&v.layout, ui.Constraints{Min: dim, Max: dim}, in); err != nil {
		v.err = err
		return
	}
	ctx := v.ctx.Child(ui.Point{X: r.X, Y: r.Y})
	ed.box.Paint(ctx)
	v.ctx.Append(ctx.Commands())
}

type inputParityFrame struct {
	commands []ui.PaintCommand
	area     *ui.TextInputArea
}

func captureInputParityFrame(ctx *ui.PaintContext) inputParityFrame {
	frame := inputParityFrame{commands: ctx.Commands()}
	if area, ok := ctx.TextInputArea(inputParityID); ok {
		frame.area = new(area)
	}
	return frame
}

func (f inputParityFrame) visibleCommands() []ui.PaintCommand {
	var visible []ui.PaintCommand
	for _, cmd := range f.commands {
		// The reference's LayoutResolved path emits transparent solid rectangles
		// over the CSS well. Ignore only alpha-zero solid rectangles: gradients
		// and images can still draw with zero command alpha.
		if cmd.Type == ui.PaintRect && cmd.Color.A == 0 {
			continue
		}
		visible = append(visible, cmd)
	}
	return visible
}

func (c inputParityCase) checkReference(frame inputParityFrame, bounds ui.Rect, mark ui.Color) {
	visible := frame.visibleCommands()
	kinds := []ui.PaintCommandType{ui.PaintRoundedRect, ui.PaintGradient, ui.PaintRoundedRect}
	if c.state.Focus && c.preedit == "" {
		kinds = append([]ui.PaintCommandType{ui.PaintShadow}, kinds...)
	}
	if c.preedit != "" {
		kinds = append(kinds, ui.PaintRect)
	}
	kinds = append(kinds, ui.PaintText)
	if c.preedit != "" {
		kinds = append(kinds, ui.PaintRect)
	}
	if c.state.Focus {
		kinds = append(kinds, ui.PaintRect)
	}
	actual := make([]ui.PaintCommandType, 0, len(visible))
	for _, cmd := range visible {
		actual = append(actual, cmd.Type)
	}
	Expect(actual).To(Equal(kinds))

	switch {
	case c.preedit != "":
		selection, text, underline, caret := visible[3], visible[4], visible[5], visible[6]
		Expect(text.Text).To(Equal("Weld漢かな"))
		Expect(selection.Color).To(Equal(mark))
		Expect(selection.Rect).To(Equal(rect(60.925, 29.3, 8, 14)))
		Expect(underline.Rect).To(Equal(rect(52.925, 42.3, 24, 1)))
		Expect(caret.Rect).To(Equal(rect(60.925, 29.3, 1, 14)))
		textY := float32(29.3)
		Expect(text.Clip).To(Equal(new(rect(c.clip.X, textY, c.clip.Width, c.clip.Y+c.clip.Height-textY))))
		Expect(frame.area).To(Equal(&ui.TextInputArea{Owner: inputParityID, Bounds: *c.clip, Cursor: 60.925}))
	case c.state.Focus:
		text, caret := visible[4], visible[5]
		Expect(text.Text).To(Equal(c.text))
		Expect(text.Rect.X).To(BeNumerically("<", 0), "long text scrolls instead of truncating")
		Expect(caret.Rect).To(Equal(rect(123.325, 29.3, 1, 14)))
		// The text run and the candidate area add the fractional offsets in a different order.
		Expect(frame.area).To(Equal(&ui.TextInputArea{Owner: inputParityID, Bounds: bounds, Cursor: 123.325005}))
	default:
		Expect(visible[3].Text).To(Equal(c.text))
		Expect(visible[3].Rect).To(Equal(rect(20.925, 29.3, 32, 14)))
		Expect(frame.area).To(BeNil())
	}
}
