package widget_test

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Button icon and caption", func() {
	const iconFont = "test-icons"
	var button *widget.Button
	var style widget.Style
	var context *ui.LayoutContext
	var constraints ui.Constraints
	ginkgo.BeforeEach(func() {
		style = widget.DefaultStyle()
		style.Padding = 2
		style.FontPath = "test-caption"
		button = widget.NewButton("action", "Save", style, nil)
		constraints = ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		context = &ui.LayoutContext{Measure: func(text, font string, size float32) (ui.Size, error) {
			return ui.Size{Width: 4 * float32(utf8.RuneCountInString(text)), Height: size}, nil
		}}
	})

	for _, path := range []struct {
		name, css string
		fileTheme bool
	}{
		{name: "typed"},
		{name: "plain file theme", css: `button { padding: 2px; }`, fileTheme: true},
		{name: "fitted file theme", css: `button::part(label) { padding: 2px; }`, fileTheme: true},
	} {
		ginkgo.Context(path.name+" with an empty caption", func() {
			ginkgo.BeforeEach(func() {
				button = widget.NewButton("action", "", style, nil)
				if path.fileTheme {
					newFileThemeButtonFiles(path.css, "", "").load(button)
				}
			})

			ginkgo.It("keeps the fallback line height without an icon", func() {
				fontSize := style.FontSize
				Expect(button.Layout(nil, constraints)).To(Equal(ui.Size{Width: 4, Height: fontSize*1.2 + 4}))
				if path.name == "fitted file theme" {
					Expect(buttonRuns(button)).To(BeEmpty())
				} else {
					Expect(buttonRuns(button)).To(ConsistOf(And(HaveField("Text", ""),
						HaveField("Rect", ui.Rect{X: 2, Y: 2, Height: fontSize * 1.2}))))
				}
			})

			ginkgo.It("resumes measuring and painting the empty caption after clearing the icon", func() {
				var measured []string
				context.Measure = func(text, font string, _ float32) (ui.Size, error) {
					measured = append(measured, text)
					if font == iconFont {
						return ui.Size{Width: 5, Height: 10}, nil
					}
					return ui.Size{Width: 6, Height: 12}, nil
				}
				button.SetIcon(iconFont, '★')
				Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: 9, Height: 14}))
				Expect(measured).To(Equal([]string{"★"}))
				Expect(buttonRuns(button)).To(ConsistOf(HaveField("Text", "★")))

				button.SetIcon("", 0)
				Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: 10, Height: 16}))
				Expect(measured).To(Equal([]string{"★", ""}))
				if path.name == "fitted file theme" {
					Expect(buttonRuns(button)).To(BeEmpty())
				} else {
					Expect(buttonRuns(button)).To(ConsistOf(And(HaveField("Text", ""),
						HaveField("Rect", ui.Rect{X: 2, Y: 2, Width: 6, Height: 12}))))
				}
			})

			ginkgo.It("reports an empty-caption measurement error after clearing the icon without losing the last frame", func() {
				button.SetIcon(iconFont, '★')
				Expect(button.Layout(context, constraints)).Error().NotTo(HaveOccurred())
				previous := fileThemeButtonPaint(button)
				button.SetIcon("", 0)
				failure := errors.New("test empty caption failure")
				context.Measure = func(text, font string, size float32) (ui.Size, error) {
					Expect(text).To(BeEmpty())
					Expect(font).To(Equal(style.FontPath))
					Expect(size).To(Equal(style.FontSize))
					return ui.Size{}, failure
				}
				Expect(button.Layout(context, constraints)).Error().To(MatchError(failure))
				Expect(fileThemeButtonPaint(button)).To(Equal(previous))
			})
		})
	}

	ginkgo.It("lays out distinct typed runs and applies edits on the next successful layout", func() {
		button.SetIcon(iconFont, '★')
		Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: 24, Height: style.FontSize + 4}))
		runs := buttonRuns(button)
		Expect(runs).To(HaveLen(2))
		Expect(runs[0]).To(And(HaveField("Text", "★"), HaveField("FontPath", iconFont),
			HaveField("Rect.X", float32(2)), HaveField("Clip.Width", float32(4))))
		Expect(runs[1]).To(And(HaveField("Text", "Save"), HaveField("FontPath", style.FontPath),
			HaveField("Rect.X", float32(6)), HaveField("Clip.Width", float32(16))))
		Expect(button.Accessibility().Name).To(Equal("Save"))

		button.SetText("")
		Expect(button.Accessibility().Name).To(BeEmpty())
		Expect(buttonRuns(button)).To(Equal(runs))
		Expect(button.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 8, Height: style.FontSize + 4}))
		Expect(buttonRuns(button)).To(ConsistOf(And(HaveField("Text", "★"), HaveField("Rect.X", float32(2)))))

		button.SetAccessibleName("Explicit")
		button.SetText("Open")
		button.SetIcon("ignored", 0)
		Expect(button.Accessibility().Name).To(Equal("Explicit"))
		Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: 20, Height: style.FontSize + 4}))
		Expect(buttonRuns(button)).To(ConsistOf(And(HaveField("Text", "Open"), HaveField("FontPath", style.FontPath))))
	})

	ginkgo.It("keeps the previous plain caption and dimensions when measuring a replacement fails", func() {
		Expect(button.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		previous := fileThemeButtonPaint(button)
		button.SetText("Replacement")
		errMeasure := errors.New("test caption failure")
		context.Measure = func(string, string, float32) (ui.Size, error) { return ui.Size{}, errMeasure }
		Expect(button.Layout(context, ui.Constraints{Max: ui.Size{Width: 10, Height: 10}})).Error().To(MatchError(errMeasure))
		Expect(fileThemeButtonPaint(button)).To(Equal(previous))
	})

	ginkgo.It("keeps both old runs, clip boxes and surface when glyph or fitting measurements fail", func() {
		const base = `button { width: 100px; height: 36px; }
			button::part(icon) { width: 9px; padding: 0 2px; gap: 1px; color: #abc; }`
		style.FontPath = "" // The default caption font can use ellipsis.
		button = widget.NewButton("action", "Save", style, nil)
		button.SetIcon(iconFont, '★')
		newFileThemeButtonFiles(base, "", "").load(button)
		Expect(button.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		previous := fileThemeButtonPaint(button)
		Expect(buttonRuns(button)).To(HaveLen(2))

		button.SetText("Different caption")
		button.SetIcon("replacement-font", '✓')
		originalMeasure := context.Measure
		errIcon := errors.New("test glyph failure")
		context.Measure = func(text, font string, size float32) (ui.Size, error) {
			if text == "✓" && font == "replacement-font" {
				return ui.Size{}, errIcon
			}
			return originalMeasure(text, font, size)
		}
		Expect(button.Layout(context, constraints)).Error().To(MatchError(errIcon))
		Expect(fileThemeButtonPaint(button)).To(Equal(previous))

		errFit := errors.New("test fitting failure")
		context.Measure = func(text, font string, size float32) (ui.Size, error) {
			if strings.HasSuffix(text, "…") {
				return ui.Size{}, errFit
			}
			return originalMeasure(text, font, size)
		}
		constraints.Max.Width = 40
		Expect(button.Layout(context, constraints)).Error().To(MatchError(errFit))
		Expect(fileThemeButtonPaint(button)).To(Equal(previous))
		context.Measure = originalMeasure
		Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: 40, Height: 36}))
		Expect(buttonRuns(button)).To(HaveLen(2))
		Expect(buttonRuns(button)[0].Text).To(Equal("✓"))
	})

	ginkgo.It("uses the scoped icon size for measurement and paint without changing an ordinary layout", func() {
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{Key: "action", Type: "button", Parts: []string{"icon"}}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload([]css.Source{{Name: "icon size", Text: `button { color: #123; } button::part(icon) { font-size: 80px; }`}}, nil, nil)).To(Succeed())
		frame, ok := bindings.Snapshot()
		Expect(ok).To(BeTrue())
		binding, ok := frame.Lookup("action", 0)
		Expect(ok).To(BeTrue())
		button.SetIcon(iconFont, '★')
		var measured []float32
		context.Measure = func(text, font string, size float32) (ui.Size, error) {
			if font == iconFont {
				measured = append(measured, size)
			}
			return ui.Size{Width: 4 * float32(utf8.RuneCountInString(text)), Height: size}, nil
		}
		Expect(presentation.LayoutBound(button, context, constraints, presentation.LayoutStyle{
			Binding: binding, FontSize: 18,
			SizeIconFont: func(font string, size float32) float32 {
				Expect(font).To(Equal(iconFont))
				Expect(size).To(Equal(float32(80)))
				return 24
			},
		})).Error().NotTo(HaveOccurred())
		Expect(buttonRuns(button)).To(ConsistOf(
			And(HaveField("Text", "★"), HaveField("FontSize", float32(24)), HaveField("Rect.Height", float32(24))),
			And(HaveField("Text", "Save"), HaveField("FontSize", float32(18)))))
		Expect(button.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(measured).To(Equal([]float32{24, style.FontSize}))
		Expect(buttonRuns(button)).To(ConsistOf(
			And(HaveField("Text", "★"), HaveField("FontSize", style.FontSize)),
			And(HaveField("Text", "Save"), HaveField("FontSize", style.FontSize))))
	})

	ginkgo.It("uses host padding for a scoped icon-only cell without losing the caption inset", func() {
		const base = `button { padding: 0 2px; color: #123; }
			button::part(icon) { width: 8px; gap: 2px; }
			button::part(label) { padding: 0 14px 0 4px; }`
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{Key: "action", Type: "button", Parts: []string{"icon", "label"}}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload([]css.Source{{Name: "caption inset", Text: base}}, nil, nil)).To(Succeed())
		frame, ok := bindings.Snapshot()
		Expect(ok).To(BeTrue())
		binding, ok := frame.Lookup("action", 0)
		Expect(ok).To(BeTrue())
		button.SetIcon(iconFont, '★')
		box := ui.Size{Width: 48, Height: 32}
		paint := func(hostPadding bool) []ui.PaintCommand {
			ginkgo.GinkgoHelper()
			Expect(presentation.LayoutBound(button, context, ui.Constraints{Min: box, Max: box}, presentation.LayoutStyle{
				Binding: binding, IconOnlyUsesHostPadding: hostPadding,
			})).To(Equal(box))
			return buttonRuns(button)
		}
		Expect(paint(true)).To(ConsistOf(
			And(HaveField("Text", "★"), HaveField("Clip", new(ui.Rect{X: 4, Width: 8, Height: 32}))),
			And(HaveField("Text", "Save"), HaveField("Clip", new(ui.Rect{X: 14, Width: 20, Height: 32}))),
		))
		button.SetText("")
		Expect(paint(true)).To(ConsistOf(And(HaveField("Text", "★"), HaveField("Rect.X", float32(22)),
			HaveField("Clip", new(ui.Rect{X: 2, Width: 44, Height: 32})))))
		Expect(paint(false)).To(ConsistOf(And(HaveField("Text", "★"), HaveField("Rect.X", float32(17)),
			HaveField("Clip", new(ui.Rect{X: 4, Width: 30, Height: 32})))))
	})

	ginkgo.It("paints fitted runs with unrounded clips and window-rounded origins", func() {
		const base = `button { width: 75.5px; height: 32.5px; font-size: 17px; color: #123; }
			button::part(label) { padding: 3.25px 4.25px 2.25px 2.375px; }
			button::part(icon) { width: 9.5px; padding: 0 2.25px 0 1.25px; gap: 3.5px; font-size: 15px; color: #abc; }`
		style.FontPath = ""
		button = widget.NewButton("action", "é猫🙂Z", style, nil)
		button.SetIcon(iconFont, '★')
		theme := newFileThemeButtonFiles(base, "", `button { color: #456; } button::part(icon) { color: #def; }`).load(button)
		type key struct {
			text, font string
			size       float32
		}
		var keys []key
		iconWidth := float32(7)
		var fitError error
		context.Measure = func(text, font string, size float32) (ui.Size, error) {
			keys = append(keys, key{text, font, size})
			if font == iconFont {
				return ui.Size{Width: iconWidth, Height: 9}, nil
			}
			if strings.HasSuffix(text, "…") && fitError != nil {
				return ui.Size{}, fitError
			}
			return ui.Size{Width: 14 * float32(utf8.RuneCountInString(text)), Height: 11}, nil
		}
		paint := func() []ui.PaintCommand {
			root := ui.NewPaintContext(ui.Point{})
			root.SetClip(ui.Rect{X: 16, Y: 24, Width: 48, Height: 22})
			child := root.Child(ui.Point{X: 12.375, Y: 20.625})
			button.Paint(child)
			return slices.DeleteFunc(child.Commands(), func(cmd ui.PaintCommand) bool { return cmd.Type != ui.PaintText })
		}
		wantKeys := []key{{"é猫🙂Z", "", 17}, {"★", iconFont, 15}, {"é猫…", "", 17}, {"é猫🙂…", "", 17}}
		want := []ui.PaintCommand{{
			Type: ui.PaintText, Rect: ui.Rect{X: 17, Y: 33, Width: 7, Height: 9},
			Text: "★", Color: ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 0xff}, FontPath: iconFont, FontSize: 15,
			Clip: new(ui.Rect{X: 16, Y: 24, Width: 9.5, Height: 22}),
		}, {
			Type: ui.PaintText, Rect: ui.Rect{X: 31, Y: 32, Width: 42, Height: 11},
			Text: "é猫…", Color: ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 0xff}, FontSize: 17,
			Clip: new(ui.Rect{X: 31.25, Y: 24, Width: 32.75, Height: 22}),
		}}
		Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: 75.5, Height: 32.5}))
		Expect(paint()).To(Equal(want))
		Expect(keys).To(Equal(wantKeys), "measure each fitted run only during layout")

		Expect(theme.SetDark(true)).To(Succeed())
		keys = nil
		Expect(button.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		want[0].Color = ui.Color{R: 0xdd, G: 0xee, B: 0xff, A: 0xff}
		want[1].Color = ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 0xff}
		Expect(paint()).To(Equal(want))
		Expect(keys).To(Equal(wantKeys))

		iconWidth = 10
		Expect(button.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(paint()).To(Equal(want[1:]), "omit the oversized icon but keep the caption slot")

		fitError = errors.New("test: ellipsis probe failed")
		Expect(button.Layout(context, constraints)).Error().To(MatchError(fitError))
		Expect(paint()).To(Equal(want[1:]), "keep the last successful paint after a failed layout")
	})

	ginkgo.It("uses edited optional icon slots after reload and restores unstyled defaults when reset", func() {
		const base = `button { width: 80px; height: 32px; }`
		files := newFileThemeButtonFiles(base, "", "")
		theme := files.load(button)
		button.SetIcon(iconFont, '★') // The part can be targeted later without reattachment.
		Expect(button.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		plain := fileThemeButtonPaint(button)

		files.write(base, `button:focus::part(icon) { width: 12px; font-size: 15px; padding: 0 3px; gap: 4px; color: #abc; }`,
			`button:focus::part(icon) { color: transparent; }`)
		Expect(theme.Reload()).To(Succeed())
		button.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(fileThemeButtonPaint(button)).To(Equal(plain), "reload does not replace the last layout")
		Expect(button.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(buttonRuns(button)).To(ConsistOf(
			And(HaveField("Text", "★"), HaveField("FontSize", float32(15)), HaveField("Clip", new(ui.Rect{X: 5, Y: 2, Width: 12, Height: 28})),
				HaveField("Color", ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 0xff})),
			And(HaveField("Text", "Save"), HaveField("Rect.X", float32(24)))))

		Expect(theme.SetDark(true)).To(Succeed())
		Expect(button.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(buttonRuns(button)).To(ConsistOf(And(HaveField("Text", "Save"), HaveField("Rect.X", float32(32)))))

		files.write(base, "", "")
		Expect(theme.Reload()).To(Succeed())
		Expect(button.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(fileThemeButtonPaint(button)).To(Equal(plain))
	})

	ginkgo.DescribeTable("honors explicit zero icon geometry without measuring or painting the glyph",
		func(rule string) {
			button.SetIcon(iconFont, '★')
			newFileThemeButtonFiles(`button::part(icon) {`+rule+`}`, "", "").load(button)
			originalMeasure := context.Measure
			context.Measure = func(text, font string, size float32) (ui.Size, error) {
				Expect(font).NotTo(Equal(iconFont))
				return originalMeasure(text, font, size)
			}
			Expect(button.Layout(context, constraints)).To(Equal(ui.Size{Width: 20, Height: style.FontSize + 4}))
			Expect(buttonRuns(button)).To(ConsistOf(And(HaveField("Text", "Save"),
				HaveField("Clip", new(ui.Rect{X: 2, Y: 2, Width: 16, Height: style.FontSize})))))
		},
		ginkgo.Entry("width", "width: 0"),
		ginkgo.Entry("font size", "font-size: 0"),
	)
})

func buttonRuns(button *widget.Button) []ui.PaintCommand {
	var runs []ui.PaintCommand
	for _, cmd := range fileThemeButtonPaint(button) {
		if cmd.Type == ui.PaintText {
			runs = append(runs, cmd)
		}
	}
	return runs
}
