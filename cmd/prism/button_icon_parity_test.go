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

var _ = Describe("Prism public Button icon parity", func() {
	for _, palette := range []struct {
		name string
		mode css.Theme
	}{{"light", css.ThemeLight}, {"dark", css.ThemeDark}} {
		Context(palette.name, func() {
			for _, state := range []struct {
				name string
				meta ui.StateMetadata
			}{{"normal", ui.StateMetadata{}}, {"hover and focus", ui.StateMetadata{Hover: true, Focus: true}}} {
				Context(state.name, func() {
					DescribeTable("matches independent ordered paint commands",
						func(width float32, caption string, clip *ui.Rect, runs int) {
							cell := rect(12.375, 20.75, width, 38)
							want := iconButtonReference(palette.mode, state.meta, cell, caption, clip)
							count := 0
							for _, cmd := range want {
								if cmd.Type == ui.PaintText {
									count++
								}
							}
							Expect(count).To(Equal(runs), "reference text command count")
							clicks := 0
							button := widget.NewButton(parityButtonID, caption, widget.DefaultStyle(), func() { clicks++ })
							button.SetStyleClasses("button")
							theme, err := widget.LoadFileTheme(filepath.Join(testThemeDir, "base.css"),
								filepath.Join(testThemeDir, "light.css"), filepath.Join(testThemeDir, "dark.css"), button)
							Expect(err).NotTo(HaveOccurred())
							Expect(theme.SetDark(palette.mode == css.ThemeDark)).To(Succeed())
							button.SetStateMetadata(state.meta)
							// Run the comparison even before SetIcon exists so the red test
							// reports paint differences instead of a compilation failure.
							if setter, ok := any(button).(interface{ SetIcon(string, rune) }); ok {
								setter.SetIcon(icons.FontIdentifier, reloadGlyph)
							}
							box := ui.Size{Width: cell.Width, Height: cell.Height}
							Expect(button.Layout(&ui.LayoutContext{Measure: iconButtonMeasure}, ui.Constraints{Min: box, Max: box})).To(Equal(box))
							root := ui.NewPaintContext(ui.Point{})
							if clip != nil {
								root.SetClip(*clip)
							}
							ctx := root.Child(ui.Point{X: cell.X, Y: cell.Y})
							button.Paint(ctx)
							Expect(ctx.Commands()).To(Equal(want))
							Expect(button.HandleEvent(nil, ui.Event{Type: ui.EventKeyDown, Key: "Enter", Target: parityButtonID})).To(BeTrue())
							Expect(clicks).To(Equal(1))
						},
						Entry("icon only", float32(36), "", nil, 1),
						Entry("mixed", float32(90), "Reload", nil, 2),
						Entry("mixed when both runs are clipped", float32(90), "Reload", new(rect(26.625, 27.25, 45, 25)), 2),
						Entry("fixed inner width of 30", float32(40), "Reload", nil, 1),
						Entry("fixed inner width of 31", float32(41), "Reload", nil, 1),
						Entry("narrow icon only", float32(14), "", nil, 0),
					)
				})
			}
		})
	}
})

func iconButtonMeasure(text, font string, _ float32) (ui.Size, error) {
	if font == icons.FontIdentifier {
		return ui.Size{Width: 13, Height: 18}, nil
	}
	return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 19}, nil
}

func iconButtonReference(mode css.Theme, state ui.StateMetadata, cell ui.Rect, caption string, clip *ui.Rect) []ui.PaintCommand {
	GinkgoHelper()
	theme, err := newThemeStyles(testThemeDir, mode)
	Expect(err).NotTo(HaveOccurred())
	g := &gallery{}
	if state.Focus {
		g.focus, g.keyboard = parityButtonID, true
	}
	if state.Hover {
		g.hover = parityButtonID
	}
	p := &painter{
		styledFrame: theme.current(), ctx: ui.NewPaintContext(ui.Point{}), effectsClip: clip,
		layout: ui.LayoutContext{Measure: iconButtonMeasure}, measured: make(map[textKey]ui.Size),
	}
	if clip != nil {
		p.ctx.SetClip(*clip)
	}
	v := galleryView{g: g, painter: p}
	v.button(cell, parityButtonID, "button", caption, reloadGlyph, 0, nil)
	Expect(v.err).NotTo(HaveOccurred())
	return p.ctx.Commands()
}
