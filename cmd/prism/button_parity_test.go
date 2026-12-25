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
	parityButtonID    ui.ID = "parity-button"
	parityButtonLabel       = "Primary"
)

var _ = Describe("Prism file-themed button", func() {
	for _, theme := range []struct {
		name string
		mode css.Theme
	}{{"light", css.ThemeLight}, {"dark", css.ThemeDark}} {
		Context(theme.name, func() {
			for _, class := range []string{"primary", "button"} {
				It("uses the ."+class+" CSS height under loose constraints", func() {
					button := newParityButton(class, theme.mode, ui.StateMetadata{})
					var measurements buttonParityMeasurements
					size, err := button.Layout(&ui.LayoutContext{Measure: measurements.measure}, ui.Constraints{
						Max: ui.Size{Width: 200, Height: 100},
					})
					Expect(err).NotTo(HaveOccurred())
					Expect(size.Height).To(Equal(float32(38)))
					Expect(measurements).To(Equal(buttonParityMeasurements{total: 1, full: 1}))
				})
			}

			for _, state := range []struct {
				name    string
				meta    ui.StateMetadata
				classes []string
			}{
				{"enabled", ui.StateMetadata{}, []string{"primary", "button"}},
				{"hover", ui.StateMetadata{Hover: true}, []string{"primary", "button"}},
				{"focus", ui.StateMetadata{Focus: true}, []string{"primary", "button"}},
				{"active", ui.StateMetadata{Hover: true, Active: true}, []string{"primary", "button"}},
				// Only the secondary class has a disabled variant in the gallery painter's bindings.
				{"disabled", ui.StateMetadata{Disabled: true}, []string{"button"}},
			} {
				for _, class := range state.classes {
					Context("."+class+" "+state.name, (buttonParityCase{theme.mode, class, state.meta}).defineSpecs)
				}
			}
		})
	}
})

type buttonParityCase struct {
	theme css.Theme
	class string
	state ui.StateMetadata
}

func (c buttonParityCase) defineSpecs() {
	origin := ui.Point{X: 12.375, Y: 20.75}
	viewport := rect(18.625, 28.25, 112.5, 25)
	width, text, textX, clipWidth, count := float32(120.5), parityButtonLabel, float32(38), float32(109.25), 1
	if c.state.Hover || c.state.Disabled {
		width, text, textX, clipWidth, count = 45.75, "Pr…", 20, 34.5, 4
	}
	bounds := rect(origin.X, origin.Y, width, 38)

	It("renders the independent gallery reference", func() {
		commands, measurements := c.paintReference(bounds, viewport)
		kinds := []ui.PaintCommandType{ui.PaintRoundedRect, ui.PaintGradient, ui.PaintRoundedRect, ui.PaintText}
		borderWidth := float32(1)
		if c.state.Focus {
			// The unchanged sheets only color the focus glow, not the normal shadow.
			kinds = append([]ui.PaintCommandType{ui.PaintShadow}, kinds...)
			borderWidth = 2
		}
		actualKinds := make([]ui.PaintCommandType, 0, len(commands))
		for _, command := range commands {
			actualKinds = append(actualKinds, command.Type)
		}
		Expect(actualKinds).To(Equal(kinds))
		if c.state.Focus {
			Expect(commands[0].Shadow.Blur).To(Equal(float32(4)))
			Expect(commands[0].Clip).To(Equal(new(rect(8.375, 16.75, 128.5, 46))))
		}
		border, surface, label := commands[len(commands)-4], commands[len(commands)-3], commands[len(commands)-1]
		Expect(border.Rect).To(Equal(bounds))
		Expect(border.Clip).To(Equal(&viewport))
		Expect(surface.Rect).To(Equal(inset(bounds, borderWidth, borderWidth)))
		Expect(label.Text).To(Equal(text))
		Expect(label.Rect).To(Equal(rect(textX, 29, 10*float32(utf8.RuneCountInString(text)), 21)))
		Expect(label.Clip).To(Equal(new(rect(viewport.X, viewport.Y, clipWidth, viewport.Height))))
		Expect(measurements).To(Equal(buttonParityMeasurements{total: count, full: 1}))
	})

	It("matches the gallery with real widget layout and paint", func() {
		want, wantMeasurements := c.paintReference(bounds, viewport)
		button := newParityButton(c.class, c.theme, c.state)
		box := ui.Size{Width: bounds.Width, Height: bounds.Height}
		var measurements buttonParityMeasurements
		size, err := button.Layout(&ui.LayoutContext{Measure: measurements.measure}, ui.Constraints{Min: box, Max: box})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(box))

		root := ui.NewPaintContext(ui.Point{})
		root.EnableAccessibilityBounds()
		root.SetClip(viewport)
		ctx := root.Child(origin)
		button.Paint(ctx)
		visible, ok := root.AccessibilityBounds(button.ID())
		Expect(ok).To(BeTrue())
		Expect(visible).To(Equal(rect(viewport.X, viewport.Y,
			min(viewport.Width, bounds.X+bounds.Width-viewport.X), viewport.Height)))
		Expect(ctx.Commands()).To(Equal(want), "ordered paint commands, including their exact clips")
		Expect(measurements).To(Equal(wantMeasurements))
	})
}

func newParityButton(class string, theme css.Theme, state ui.StateMetadata) *widget.Button {
	button := widget.NewButton(parityButtonID, parityButtonLabel, widget.DefaultStyle(), nil)
	button.SetStyleClasses(class)
	t, err := widget.LoadFileTheme(filepath.Join(testThemeDir, "base.css"),
		filepath.Join(testThemeDir, "light.css"), filepath.Join(testThemeDir, "dark.css"), button)
	Expect(err).NotTo(HaveOccurred())
	Expect(t.SetDark(theme == css.ThemeDark)).To(Succeed())
	button.SetStateMetadata(state)
	return button
}

type buttonParityMeasurements struct{ total, full int }

func (m *buttonParityMeasurements) measure(text, _ string, _ float32) (ui.Size, error) {
	m.total++
	if text == parityButtonLabel {
		m.full++
	}
	return ui.Size{Width: 10 * float32(utf8.RuneCountInString(text)), Height: 21}, nil
}

func (c buttonParityCase) paintReference(bounds, clip ui.Rect) ([]ui.PaintCommand, buttonParityMeasurements) {
	theme, err := newThemeStyles(testThemeDir, c.theme)
	Expect(err).NotTo(HaveOccurred())
	g := &gallery{}
	if c.state.Focus {
		g.focus, g.keyboard = parityButtonID, true
	}
	if c.state.Hover {
		g.hover = parityButtonID
	}
	if c.state.Active {
		g.press = parityButtonID
	}
	var base visualState
	if c.state.Disabled {
		base = disabled
	}
	var measurements buttonParityMeasurements
	ctx := ui.NewPaintContext(ui.Point{})
	ctx.SetClip(clip)
	v := galleryView{g: g, painter: &painter{
		styledFrame: theme.current(), ctx: ctx, measured: make(map[textKey]ui.Size),
		layout: ui.LayoutContext{Measure: measurements.measure},
	}}
	v.button(bounds, parityButtonID, c.class, parityButtonLabel, 0, base, nil)
	Expect(v.err).NotTo(HaveOccurred())
	return ctx.Commands(), measurements
}
