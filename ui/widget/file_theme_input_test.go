package widget

import (
	"errors"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File themes on text boxes", func() {
	constraints := ui.Constraints{Max: ui.Size{Width: 250, Height: 100}}
	measure := func(text, _ string, _ float32) (ui.Size, error) {
		return ui.Size{Width: 8 * float32(utf8.RuneCountInString(text)), Height: 14}, nil
	}

	ginkgo.It("switches and rolls back CSS without losing preedit or the last successful layout", func() {
		state := NewTextState()
		state.SetText("ab")
		box := NewInputBox("field", state, DefaultStyle(), nil)
		paths := newFileThemePaths(`
			input { width: 96px; height: 34px; padding: 3px 4px 5px 6px; border-width: 1px; border-color: #123; }
			input:focus::part(mark) { background-color: var(--mark); }
		`, `:root { --mark: #456; }`, `:root { --mark: #789; } input:focus { width: 104px; padding-left: 9px; }`)
		theme, err := paths.load(box)
		Expect(err).NotTo(HaveOccurred())
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(box.HandleEvent(nil, ui.Event{
			Type: ui.EventTextEditing, Target: box.ID(), Text: "漢字", EditStart: 1, EditLength: 1,
		})).To(BeTrue())

		layout := &ui.LayoutContext{Measure: measure}
		Expect(box.Layout(layout, constraints)).To(Equal(ui.Size{Width: 96, Height: 34}))
		light := hostPaintCommands(box)
		Expect(light).To(ContainElements(
			And(HaveField("Text", "ab漢字"), HaveField("Rect.X", float32(6))),
			And(HaveField("Color", ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}), HaveField("Rect", ui.Rect{X: 30, Y: 3, Width: 8, Height: 14})),
		))
		Expect(theme.SetDark(true)).To(Succeed())
		measureErr := errors.New("preedit prefix could not be measured")
		broken := &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
			if text == "ab漢" {
				return ui.Size{}, measureErr
			}
			return measure(text, font, size)
		}}
		_, err = box.Layout(broken, constraints)
		Expect(err).To(MatchError(measureErr))
		Expect(hostPaintCommands(box)).To(Equal(light))

		Expect(box.Layout(layout, constraints)).To(Equal(ui.Size{Width: 104, Height: 34}))
		dark := hostPaintCommands(box)
		Expect(dark).To(ContainElements(
			And(HaveField("Text", "ab漢字"), HaveField("Rect.X", float32(9))),
			And(HaveField("Color", ui.Color{R: 0x77, G: 0x88, B: 0x99, A: 255}), HaveField("Rect", ui.Rect{X: 33, Y: 3, Width: 8, Height: 14})),
		))

		writeThemeCSS(paths.light, `:root { --mark: #456; } input:focus { font-size: 0px; }`)
		writeThemeCSS(paths.dark, `input:focus { width: 160px; } :root { --mark: transparent; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("font size must be positive")))
		Expect(box.Layout(layout, constraints)).To(Equal(ui.Size{Width: 104, Height: 34}))
		Expect(hostPaintCommands(box)).To(Equal(dark))
		Expect(theme.SetDark(false)).To(Succeed())
		Expect(box.Layout(layout, constraints)).To(Equal(ui.Size{Width: 96, Height: 34}))
		Expect(hostPaintCommands(box)).To(Equal(light))
		Expect(state.Text()).To(Equal("ab"))
	})

	ginkgo.It("distinguishes zero CSS dimensions from automatic intrinsic dimensions", func() {
		state := NewTextState()
		state.SetText("ab")
		box := NewInputBox("field", state, DefaultStyle(), nil)
		paths := newFileThemePaths(`input { width: 0; height: 0; }`, "", "")
		theme, err := paths.load(box)
		Expect(err).NotTo(HaveOccurred())
		layout := &ui.LayoutContext{Measure: measure}

		Expect(box.Layout(layout, constraints)).To(Equal(ui.Size{}))
		writeThemeCSS(paths.base, `input { width: auto; height: auto; }`)
		Expect(theme.Reload()).To(Succeed())
		Expect(box.Layout(layout, constraints)).To(Equal(ui.Size{Width: 120, Height: 30}))
	})

	ginkgo.It("honors distinct edges and clipped bounds without measuring or painting passwords in clear text", func() {
		state := NewTextState()
		state.SetText("s👨‍👩‍👧‍👦é")
		box := NewPasswordBox("secret", state, DefaultStyle(), nil)
		box.SetAccessibleName("Account password")
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(box.HandleEvent(nil, ui.Event{Type: ui.EventTextEditing, Target: box.ID(), Text: "private preedit"})).To(BeFalse())
		theme, err := newFileThemePaths(`
			password { width: 60px; height: 28px; padding: 2px 9px 5px 7px; margin: 3px 4px; }
			password:focus { border-width: 1px; border-color: #123; }
		`, "", "").load(box)
		Expect(err).NotTo(HaveOccurred())
		style, err := theme.HostStyle(box)
		Expect(err).NotTo(HaveOccurred())
		Expect(style.Padding).To(Equal(DefaultStyle().Padding))
		layout := &ui.LayoutContext{Measure: func(text, path string, size float32) (ui.Size, error) {
			Expect(text).To(BeElementOf("•", "••", "•••"))
			return measure(text, path, size)
		}}
		Expect(box.Layout(layout, constraints)).To(Equal(ui.Size{Width: 68, Height: 34}))
		paint := ui.NewPaintContext(ui.Point{})
		paint.EnableAccessibilityBounds()
		paint.SetClip(ui.Rect{X: 8, Y: 4, Width: 55, Height: 26})
		box.Paint(paint)
		Expect(paint.Commands()).To(ContainElement(And(
			HaveField("Text", "•••"), HaveField("Rect", ui.Rect{X: 11, Y: 5, Width: 24, Height: 14}),
			HaveField("Clip", new(ui.Rect{X: 11, Y: 5, Width: 44, Height: 21})),
		)))
		bounds, ok := paint.AccessibilityBounds(box.ID())
		Expect(ok).To(BeTrue())
		Expect(bounds).To(Equal(ui.Rect{X: 8, Y: 4, Width: 55, Height: 26}))
		area, ok := paint.TextInputArea(box.ID())
		Expect(ok).To(BeTrue())
		Expect(area).To(Equal(ui.TextInputArea{Owner: box.ID(), Bounds: bounds, Cursor: 35}))
		Expect(box.Accessibility()).To(Equal(ui.Accessibility{Role: ui.RolePasswordField, Name: "Account password", Focusable: true}))
		Expect(box.TextInputIntent(nil).Mode).To(Equal(ui.TextInputPassword))
	})

	ginkgo.It("restores CSS after typed layout and respects a transparent mark and tiny clips", func() {
		state := NewTextState()
		state.SetText("ab")
		defaults := DefaultStyle()
		box := NewInputBox("field", state, defaults, nil)
		_, err := newFileThemePaths(`
			input { width: 44px; height: 22px; padding: 1px 3px 2px 4px; border-width: 1px; border-color: #123; }
			input:focus::part(glow) { background-color: #abc; height: 2px; }
			input::part(mark) { background-color: transparent; }
		`, "", "").load(box)
		Expect(err).NotTo(HaveOccurred())
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(box.HandleEvent(nil, ui.Event{
			Type: ui.EventTextEditing, Target: box.ID(), Text: "字", EditStart: 0, EditLength: 1,
		})).To(BeTrue())
		layout := &ui.LayoutContext{Measure: measure}
		Expect(box.Layout(layout, constraints)).To(Equal(ui.Size{Width: 44, Height: 22}))
		css := hostPaintCommands(box)
		selection := ui.Rect{X: 20, Y: 1, Width: 8, Height: 14}
		Expect(css).NotTo(ContainElement(And(HaveField("Rect", selection), HaveField("Color.A", BeNumerically(">", 0)))))
		Expect(css).To(ContainElement(HaveField("Type", ui.PaintShadow)))

		Expect(box.LayoutResolved(layout, constraints, defaults)).To(Equal(ui.Size{Width: 120, Height: 30}))
		typed := hostPaintCommands(box)
		selection.X, selection.Y = 24, 8
		Expect(typed).To(ContainElement(And(HaveField("Rect", selection), HaveField("Color", defaults.SelectionColor))))
		Expect(typed).NotTo(ContainElement(HaveField("Type", ui.PaintShadow)))
		Expect(box.Layout(layout, constraints)).To(Equal(ui.Size{Width: 44, Height: 22}))
		Expect(hostPaintCommands(box)).To(Equal(css))

		tiny := ui.Rect{X: 39, Y: 3, Width: 0.5, Height: 0.25}
		paint := ui.NewPaintContext(ui.Point{})
		paint.SetClip(tiny)
		box.Paint(paint)
		Expect(paint.Commands()).NotTo(ContainElement(HaveField("Type", ui.PaintShadow)))
		Expect(paint.Commands()).To(ContainElement(And(HaveField("Text", "ab字"), HaveField("Clip", new(tiny)))))
		area, ok := paint.TextInputArea(box.ID())
		Expect(ok).To(BeTrue())
		Expect(area).To(Equal(ui.TextInputArea{Owner: box.ID(), Bounds: tiny, Cursor: tiny.X}))

		Expect(box.Layout(layout, ui.Constraints{Max: ui.Size{Width: 0.5, Height: 0.25}})).To(Equal(ui.Size{Width: 0.5, Height: 0.25}))
		paint = ui.NewPaintContext(ui.Point{})
		box.Paint(paint)
		Expect(paint.Commands()).To(ContainElement(And(HaveField("Text", "ab字"), HaveField("Clip", new(ui.Rect{X: 0.5, Y: 0.25})))))
		area, ok = paint.TextInputArea(box.ID())
		Expect(ok).To(BeTrue())
		Expect(area.Cursor).To(Equal(float32(0.5)))
	})
})
