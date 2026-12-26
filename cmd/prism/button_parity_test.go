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
				{"focus and hover", ui.StateMetadata{Focus: true, Hover: true}, []string{"primary", "button"}},
				{"focus and active", ui.StateMetadata{Focus: true, Hover: true, Active: true}, []string{"primary", "button"}},
				{"disabled", ui.StateMetadata{Disabled: true}, []string{"primary", "button"}},
			} {
				for _, class := range state.classes {
					Context("."+class+" "+state.name, (buttonParityCase{theme: theme.mode, class: class, state: state.meta}).defineSpecs)
				}
			}
			Context(".button latched and focused", (buttonParityCase{
				theme: theme.mode, class: "button", state: ui.StateMetadata{Focus: true}, latched: true,
			}).defineSpecs)
		})
	}
})

type buttonParityCase struct {
	theme   css.Theme
	class   string
	state   ui.StateMetadata
	latched bool
}

func (c buttonParityCase) defineSpecs() {
	origin := ui.Point{X: 12.375, Y: 20.75}
	width, text, textX, clipWidth, visibleWidth, count := float32(120.5), parityButtonLabel, float32(38), float32(109.25), float32(112.5), 1
	if c.state.Hover || c.state.Disabled {
		width, text, textX, clipWidth, visibleWidth, count = 45.75, "Pr…", 20, 34.5, 39.5, 4
	}
	bounds := rect(origin.X, origin.Y, width, 38)
	labelBox := rect(17.375, 20.75, width-10, 38)
	type viewportCase struct {
		name      string
		clip      *ui.Rect
		labelClip ui.Rect
		visible   ui.Rect
		emitsGlow bool
	}
	viewports := []viewportCase{
		{"partially clipped", new(rect(18.625, 28.25, 112.5, 25)), rect(18.625, 28.25, clipWidth, 25), rect(18.625, 28.25, visibleWidth, 25), false},
	}
	if c.state.Focus {
		viewports = append(viewports,
			viewportCase{"fully clipped", new(rect(150, 28.25, 112.5, 25)), rect(150, 28.25, 0, 25), ui.Rect{}, false},
			viewportCase{"only the glow crosses the viewport edge", new(rect(10, 0, 150, 80)), labelBox, bounds, false},
			viewportCase{"inside a wide viewport", new(rect(0, 0, 160, 80)), labelBox, bounds, true},
			viewportCase{"without a clip", nil, labelBox, bounds, true},
		)
	}
	for _, viewport := range viewports {
		It("matches the independent gallery reference when "+viewport.name, func() {
			want, wantMeasurements, _ := c.paintGallery(bounds, viewport.clip, false)
			kinds := []ui.PaintCommandType{ui.PaintRoundedRect, ui.PaintGradient, ui.PaintRoundedRect, ui.PaintText}
			borderWidth := float32(1)
			if c.state.Focus {
				borderWidth = 2
			}
			if viewport.emitsGlow {
				kinds = append([]ui.PaintCommandType{ui.PaintShadow}, kinds...)
			}
			actualKinds := make([]ui.PaintCommandType, 0, len(want))
			for _, command := range want {
				actualKinds = append(actualKinds, command.Type)
			}
			Expect(actualKinds).To(Equal(kinds))
			if viewport.emitsGlow {
				Expect(want[0].Shadow.Blur).To(Equal(float32(4)))
				Expect(want[0].Bounds()).To(Equal(rect(8.375, 16.75, width+8, 46)))
				Expect(want[0].Clip).To(Equal(viewport.clip))
				Expect(want[0].RenderClip()).To(Equal(viewport.clip))
			}
			border, surface, highlight, label := want[len(want)-4], want[len(want)-3], want[len(want)-2], want[len(want)-1]
			Expect(border.Rect).To(Equal(bounds))
			for _, command := range []ui.PaintCommand{border, surface, highlight} {
				Expect(command.Clip).To(Equal(viewport.clip))
			}
			Expect(surface.Rect).To(Equal(inset(bounds, borderWidth, borderWidth)))
			Expect(label.Text).To(Equal(text))
			Expect(label.Rect).To(Equal(rect(textX, 29, 10*float32(utf8.RuneCountInString(text)), 21)))
			Expect(label.Clip).To(Equal(new(viewport.labelClip)))
			Expect(wantMeasurements).To(Equal(buttonParityMeasurements{total: count, full: 1}))

			action, actionMeasurements, actionVisible := c.paintGallery(bounds, viewport.clip, true)
			Expect(action).To(Equal(want), "Prism actionButton paint commands")
			Expect(actionMeasurements).To(Equal(wantMeasurements))
			Expect(actionVisible).To(Equal(viewport.visible), "bounds reported by Button.Paint")
			if c.latched {
				// Public FileTheme does not supply a latch state for Button.
				return
			}

			button := newParityButton(c.class, c.theme, c.state)
			box := ui.Size{Width: bounds.Width, Height: bounds.Height}
			var measurements buttonParityMeasurements
			size, err := button.Layout(&ui.LayoutContext{Measure: measurements.measure}, ui.Constraints{Min: box, Max: box})
			Expect(err).NotTo(HaveOccurred())
			Expect(size).To(Equal(box))

			root := ui.NewPaintContext(ui.Point{})
			root.EnableAccessibilityBounds()
			if viewport.clip != nil {
				root.SetClip(*viewport.clip)
			}
			ctx := root.Child(origin)
			button.Paint(ctx)
			root.Append(ctx.Commands())
			visible, ok := root.AccessibilityBounds(button.ID())
			Expect(ok).To(Equal(viewport.visible != (ui.Rect{})))
			Expect(visible).To(Equal(viewport.visible))
			Expect(root.Commands()).To(Equal(want), "ordered Button paint commands, including their exact clips")
			Expect(measurements).To(Equal(wantMeasurements))
		})
	}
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

func (c buttonParityCase) paintGallery(bounds ui.Rect, clip *ui.Rect, action bool) ([]ui.PaintCommand, buttonParityMeasurements, ui.Rect) {
	theme, err := newThemeStyles(testThemeDir, c.theme)
	Expect(err).NotTo(HaveOccurred())
	g := &gallery{latched: c.latched}
	id := parityButtonID
	if c.latched {
		id = "latched"
	}
	if c.state.Focus {
		g.focus, g.keyboard = id, true
	}
	if c.state.Hover {
		g.hover = id
	}
	if c.state.Active {
		g.press = id
	}
	base := on(c.latched)
	if c.state.Disabled {
		base = disabled
	}
	var measurements buttonParityMeasurements
	root := ui.NewPaintContext(ui.Point{})
	root.EnableAccessibilityBounds()
	ctx := root.Child(ui.Point{})
	if clip != nil {
		ctx.SetClip(*clip)
	}
	v := galleryView{g: g, painter: &painter{
		styledFrame: theme.current(), ctx: ctx, measured: make(map[textKey]ui.Size),
		layout: ui.LayoutContext{Measure: measurements.measure}, effectsClip: clip,
	}}
	if action {
		button := newActionButton(id, c.class, parityButtonLabel, nil)
		button.SetStateMetadata(ui.StateMetadata{Disabled: c.state.Disabled})
		v.actionButton(bounds, button, c.latched)
	} else {
		v.referenceButton(bounds, id, c.class, parityButtonLabel, 0, base, nil)
	}
	Expect(v.err).NotTo(HaveOccurred())
	root.Append(ctx.Commands())
	visible, _ := root.AccessibilityBounds(id)
	return root.Commands(), measurements, visible
}
