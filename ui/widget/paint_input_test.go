package widget

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func paintCommandsForWidget(element ui.Element) []ui.PaintCommand {
	_, err := element.Layout(nil, ui.Constraints{Max: ui.Size{Width: 1000, Height: 1000}})
	Expect(err).NotTo(HaveOccurred())
	context := ui.NewPaintContext(ui.Point{})
	element.Paint(context)
	return context.Commands()
}

func paintedText(commands []ui.PaintCommand) []string {
	var text []string
	for _, command := range commands {
		if command.Type == ui.PaintText {
			text = append(text, command.Text)
		}
	}
	return text
}

func countPaintCommands(commands []ui.PaintCommand, commandType ui.PaintCommandType) int {
	count := 0
	for _, command := range commands {
		if command.Type == commandType {
			count++
		}
	}
	return count
}

var _ = ginkgo.Describe("Visual widget paint paths", func() {
	ginkgo.It("uses rounded commands for input and checkbox rectangles", func() {
		style := DefaultStyle()
		style.BorderRadius = 8

		input := NewInputBox(ui.ID("input"), NewTextState(), style, nil)
		Expect(countPaintCommands(paintCommandsForWidget(input), ui.PaintRoundedRect)).To(Equal(2))

		checkbox := NewCheckbox(ui.ID("check"), "Enabled", NewCheckboxState(), style, nil)
		Expect(countPaintCommands(paintCommandsForWidget(checkbox), ui.PaintRoundedRect)).To(Equal(1))
	})

	ginkgo.It("restores the compiled input style after an explicit layout", func() {
		state := NewTextState()
		state.SetText("text")
		input := NewInputBox("field", state, DefaultStyle(), nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		paths := newFileThemePaths("", `input { font-size: 13px; }`, "")
		theme, err := paths.load(input)
		Expect(err).NotTo(HaveOccurred())
		style := Style{FontSize: 20, Padding: 4, TextColor: ui.Color{R: 220, A: 255}, SelectionColor: ui.Color{B: 220, A: 255}}
		Expect(input.LayoutResolved(nil, constraints, style)).Error().NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		input.Paint(paint)
		Expect(paint.Commands()).To(ContainElement(And(HaveField("Text", "text"), HaveField("FontSize", style.FontSize), HaveField("Color", style.TextColor))))
		Expect(paint.Commands()[0].Color).To(Equal(ui.Color{}))
		writeThemeCSS(paths.light, `input { font-size: bogus; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("font-size")))
		Expect(hostPaintCommands(input)).To(Equal(paint.Commands()))
		Expect(input.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		paint = ui.NewPaintContext(ui.Point{})
		input.Paint(paint)
		Expect(paint.Commands()).To(ContainElement(And(HaveField("Text", "text"), HaveField("FontSize", float32(13)), HaveField("Color", DefaultStyle().TextColor))))
		Expect(paint.Commands()[0].Color).To(Equal(DefaultStyle().SelectionColor))
		Expect(input.LayoutResolved(nil, constraints, Style{})).Error().To(MatchError(ContainSubstring("font size must be positive")))
		style.Padding = float32(math.NaN())
		Expect(input.LayoutResolved(nil, constraints, style)).Error().To(MatchError(ContainSubstring("dimensions must be finite")))
	})

	ginkgo.It("ignores a resolved nine-slice background with no path", func() {
		input := NewInputBox("field", NewTextState(), DefaultStyle(), nil)
		style := DefaultStyle()
		style.Background = new(ui.NineTile{Slice: ui.Edges{Left: 2}})
		style.Gradient = new(ui.Gradient{From: style.BackgroundColor, To: style.SelectionColor})
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		Expect(input.LayoutResolved(nil, constraints, style)).Error().NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		input.Paint(paint)
		Expect(paint.Commands()).NotTo(ContainElement(HaveField("Type", ui.PaintNineTile)))
		Expect(paint.Commands()).To(ContainElement(HaveField("Type", ui.PaintGradient)))
	})

	ginkgo.It("retains copies of the resolved nine-slice background, gradient, and shadow", func() {
		input := NewInputBox("field", NewTextState(), DefaultStyle(), nil)
		style := DefaultStyle()
		background := ui.NineTile{Path: "field.png", Slice: ui.Edges{Left: 2}}
		gradient := ui.Gradient{From: style.BackgroundColor, To: style.SelectionColor}
		shadow := ui.Shadow{Blur: 2}
		style.Background, style.Gradient, style.Shadow = new(background), new(gradient), new(shadow)
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		Expect(input.LayoutResolved(nil, constraints, style)).Error().NotTo(HaveOccurred())
		style.Background.Path = "other.png"
		style.Shadow.Blur = 10
		paint := ui.NewPaintContext(ui.Point{})
		input.Paint(paint)
		Expect(paint.Commands()).To(ContainElements(
			And(HaveField("Type", ui.PaintNineTile), HaveField("NineTile", Equal(new(background)))),
			And(HaveField("Type", ui.PaintShadow), HaveField("Shadow", shadow)),
		))

		// A nine-slice takes precedence over the gradient; remove it to exercise gradient paint.
		style.Background = nil
		Expect(input.LayoutResolved(nil, constraints, style)).Error().NotTo(HaveOccurred())
		style.Gradient.Direction = ui.GradientToRight
		paint = ui.NewPaintContext(ui.Point{})
		input.Paint(paint)
		Expect(paint.Commands()).To(ContainElement(And(HaveField("Type", ui.PaintGradient), HaveField("Gradient", gradient))))
	})

	ginkgo.It("updates typed text and IME geometry on the same focused input without committing preedit", func() {
		state := NewTextState()
		state.SetText("x")
		var changes []string
		input := NewInputBox("field", state, DefaultStyle(), func(text string) { changes = append(changes, text) })
		var router ui.Router
		Expect(router.Register(input)).To(Succeed())
		Expect(router.Focus(input.ID())).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "候補", EditStart: 1, EditLength: 1})).To(BeTrue())
		layout := &ui.LayoutContext{Measure: func(text, _ string, size float32) (ui.Size, error) {
			return ui.Size{Width: size * float32(utf8.RuneCountInString(text)), Height: size}, nil
		}}
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		selectionColor := ui.Color{G: 200, A: 255}
		for _, style := range []Style{
			{FontSize: 12, Padding: 3, TextColor: ui.Color{R: 200, A: 255}, SelectionColor: selectionColor},
			{FontSize: 20, Padding: 6, TextColor: ui.Color{B: 200, A: 255}, SelectionColor: selectionColor},
		} {
			size, err := input.LayoutResolved(layout, constraints, style)
			Expect(err).NotTo(HaveOccurred())
			Expect(size.Height).To(Equal(style.FontSize + 2*style.Padding))
			paint := ui.NewPaintContext(ui.Point{})
			input.Paint(paint)
			Expect(paint.Commands()).To(ContainElement(And(HaveField("Text", "x候補"), HaveField("FontSize", style.FontSize), HaveField("Color", style.TextColor))))
			Expect(paint.Commands()[2]).To(And(
				HaveField("Type", ui.PaintRect), HaveField("Color", selectionColor),
				HaveField("Rect", ui.Rect{X: style.Padding + 2*style.FontSize, Y: style.Padding, Width: style.FontSize, Height: style.FontSize}),
			))
			area, ok := paint.TextInputArea(input.ID())
			Expect(ok).To(BeTrue())
			Expect(area.Cursor).To(Equal(style.Padding + 2*style.FontSize))
		}
		Expect(state.Text()).To(Equal("x"))
		Expect(changes).To(BeEmpty())
		Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: "候"})).To(BeTrue())
		Expect(state.Text()).To(Equal("x候"))
		Expect(changes).To(Equal([]string{"x候"}))
	})

	ginkgo.DescribeTable("paints the preedit underline and only a known, non-empty selection", func(start, length int32, selection ui.Rect) {
		state := NewTextState()
		state.SetText("ab")
		textColor := ui.Color{R: 0x12, G: 0x34, B: 0x56, A: 255}
		selectionColor := ui.Color{R: 0x65, G: 0x43, B: 0x21, A: 255}
		style := DefaultStyle()
		style.Padding, style.TextColor, style.SelectionColor = 3, textColor, selectionColor
		input := NewInputBox("field", state, style, nil)
		var router ui.Router
		Expect(router.Register(input)).To(Succeed())
		Expect(router.Focus(input.ID())).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "日e\u0301🙂", EditStart: start, EditLength: length})).To(BeTrue())
		Expect(input.preedit).To(Equal(preedit{text: "日e\u0301🙂", start: start, length: length}))

		layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			Expect(utf8.ValidString(text)).To(BeTrue())
			return ui.Size{Width: float32(utf8.RuneCountInString(text)) * 10, Height: 20}, nil
		}}
		_, err := input.Layout(layout, ui.Constraints{Max: ui.Size{Width: 68, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		input.Paint(paint)
		commands := paint.Commands()[2:] // Skip the field border and background.
		if selection.Width > 0 {
			Expect(commands[0].Type).To(Equal(ui.PaintRect))
			Expect(commands[0].Rect).To(Equal(selection))
			Expect(commands[0].Color).To(Equal(selectionColor))
			commands = commands[1:]
		}
		Expect(commands).To(HaveLen(3))
		Expect(commands[0].Type).To(Equal(ui.PaintText))
		Expect(commands[0].Text).To(Equal("ab日e\u0301🙂"))
		Expect(commands[0].Clip).NotTo(BeNil())
		Expect(commands[0].Clip.Width).To(Equal(float32(62)))
		Expect(commands[1].Type).To(Equal(ui.PaintRect))
		Expect(commands[1].Rect).To(Equal(ui.Rect{X: 23, Y: 22, Width: 40, Height: 1}))
		Expect(commands[1].Color).To(Equal(textColor))
	},
		ginkgo.Entry("character offsets are rounded out to the touched grapheme", int32(2), int32(1), ui.Rect{X: 33, Y: 3, Width: 20, Height: 20}),
		ginkgo.Entry("unknown start", int32(-1), int32(1), ui.Rect{}),
		ginkgo.Entry("unknown length", int32(1), int32(-1), ui.Rect{}),
		ginkgo.Entry("zero length", int32(1), int32(0), ui.Rect{}),
		ginkgo.Entry("oversized length", int32(1), int32(2147483647), ui.Rect{X: 33, Y: 3, Width: 30, Height: 20}),
		ginkgo.Entry("start past end", int32(8), int32(1), ui.Rect{}),
	)

	ginkgo.DescribeTable("uses one shaped run for preedit decorations and reports the painted caret", func(start, length int32, caret, selectionWidth float32) {
		state := NewTextState()
		state.SetText("f")
		style := DefaultStyle()
		style.Padding = 3
		input := NewInputBox("field", state, style, nil)
		var router ui.Router
		Expect(router.Register(input)).To(Succeed())
		Expect(router.Focus(input.ID())).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "ié\u0301 ", EditStart: start, EditLength: length})).To(BeTrue())
		var measured, shaped []string
		layout := &ui.LayoutContext{
			Measure: func(text, _ string, _ float32) (ui.Size, error) {
				measured = append(measured, text)
				return ui.Size{Width: 9, Height: 20}, nil
			},
			Shape: func(text, _ string, _ float32) (ui.TextGeometry, error) {
				shaped = append(shaped, text)
				return ui.TextGeometry{
					Size: ui.Size{Width: 28, Height: 20},
					Clusters: []ui.TextCluster{
						{Start: 0, End: 2, Bounds: ui.Rect{X: 1, Y: 2, Height: 16}}, // fi spans the preedit seam.
						{Start: 2, End: 6, Bounds: ui.Rect{X: 10, Y: 2, Height: 16}},
						{Start: 6, End: 7, Bounds: ui.Rect{X: 22, Y: 2, Height: 16}},
					},
					EndCaret: ui.Rect{X: 25, Y: 2, Height: 16},
				}, nil
			},
		}
		_, err := input.Layout(layout, ui.Constraints{Max: ui.Size{Width: 38, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		Expect(shaped).To(Equal([]string{"fié\u0301 "}))
		Expect(measured).To(Equal([]string{"f"}), "the field keeps its committed layout without measuring preedit prefixes")

		root := ui.NewPaintContext(ui.Point{X: 10, Y: 20})
		child := root.Child(ui.Point{X: 12, Y: 8})
		child.SetClip(ui.Rect{X: 1, Y: 4, Width: 26, Height: 18})
		input.Paint(child)
		commands := child.Commands()[2:]
		if selectionWidth > 0 {
			Expect(commands[0].Rect).To(Equal(ui.Rect{X: 25 + caret, Y: 31, Width: selectionWidth, Height: 20}))
			commands = commands[1:]
		}
		Expect(commands).To(HaveLen(3))
		Expect(commands[0].Text).To(Equal("fié\u0301 "))
		Expect(commands[1].Rect).To(Equal(ui.Rect{X: 26, Y: 50, Width: 24, Height: 1}))
		Expect(commands[2].Rect).To(Equal(ui.Rect{X: 25 + caret, Y: 33, Width: 1, Height: 16}))
		area, ok := root.TextInputArea(input.ID())
		Expect(ok).To(BeTrue())
		Expect(area).To(Equal(ui.TextInputArea{Owner: "field", Bounds: ui.Rect{X: 23, Y: 32, Width: 26, Height: 18}, Cursor: min(49, 25+caret)}))
		Expect(state.Text()).To(Equal("f"))
	},
		ginkgo.Entry("selection intersects a cluster across the seam", int32(0), int32(2), float32(1), float32(21)),
		ginkgo.Entry("starts inside a combining cluster", int32(2), int32(1), float32(10), float32(12)),
		ginkgo.Entry("collapsed caret at the exact cluster boundary", int32(1), int32(0), float32(10), float32(0)),
		ginkgo.Entry("unknown caret uses endpoint instead of measured width", int32(-1), int32(-1), float32(25), float32(0)),
		ginkgo.Entry("caret beyond the composition clamps to the endpoint", int32(20), int32(1), float32(25), float32(0)),
	)

	ginkgo.DescribeTable("scrolls a bounded combined window without resizing the field", func(shape bool) {
		style := DefaultStyle()
		style.Padding = 3
		state := NewTextState()
		value := strings.Repeat("x", 400)
		state.SetText(value)
		input := NewInputBox("field", state, style, nil)
		input.SetStateMetadata(ui.StateMetadata{Focus: true})
		widthOf := func(text string) ui.Size {
			Expect(utf8.ValidString(text)).To(BeTrue())
			Expect(len(text)).To(BeNumerically("<=", inputWindowMaxBytes))
			return ui.Size{Width: float32(utf8.RuneCountInString(text) * 10), Height: 16}
		}
		layout := &ui.LayoutContext{
			Measure: func(text, _ string, _ float32) (ui.Size, error) { return widthOf(text), nil },
			Shape: func(text, _ string, _ float32) (ui.TextGeometry, error) {
				if !shape {
					return ui.TextGeometry{}, ui.ErrTextShapeUnsupported
				}
				geometry := ui.TextGeometry{Size: widthOf(text)}
				var x float32
				for offset, r := range text {
					geometry.Clusters = append(geometry.Clusters, ui.TextCluster{
						Start: offset, End: offset + utf8.RuneLen(r), Bounds: ui.Rect{X: x, Width: 10, Height: 16},
					})
					x += 10
				}
				geometry.EndCaret = ui.Rect{X: x, Height: 16}
				return geometry, nil
			},
		}
		constraints := ui.Constraints{Max: ui.Size{Width: 34, Height: 40}}
		before, err := input.Layout(layout, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(input.HandleEvent(nil, ui.Event{
			Target: input.ID(), Type: ui.EventTextEditing, Text: "éA🙂suffix", EditStart: 1, EditLength: 1,
		})).To(BeTrue())
		after, err := input.Layout(layout, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(after).To(Equal(before))
		paint := ui.NewPaintContext(ui.Point{X: 10, Y: 20})
		input.Paint(paint)
		commands := paint.Commands()[2:]
		Expect(commands).To(HaveLen(4))
		selection, text, underline, caret := commands[0], commands[1], commands[2], commands[3]
		Expect(text.Text).To(Equal(strings.Repeat("x", 253) + "éA"))
		Expect(text.Rect.X).To(BeNumerically("<", 13))
		Expect(*text.Clip).To(Equal(ui.Rect{X: 13, Y: 23, Width: 28, Height: 16}))
		Expect(selection.Rect).To(Equal(ui.Rect{X: 40, Y: 23, Width: 10, Height: 16}))
		Expect(underline.Rect).To(Equal(ui.Rect{X: 30, Y: 38, Width: 20, Height: 1}))
		Expect(caret.Rect).To(Equal(ui.Rect{X: 40, Y: 23, Width: 1, Height: 16}))
		area, ok := paint.TextInputArea(input.ID())
		Expect(ok).To(BeTrue())
		Expect(area).To(Equal(ui.TextInputArea{Owner: "field", Bounds: ui.Rect{X: 10, Y: 20, Width: 34, Height: 22}, Cursor: caret.Rect.X}))
		input.SetStateMetadata(ui.StateMetadata{})
		Expect(input.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		paint = ui.NewPaintContext(ui.Point{})
		input.Paint(paint)
		Expect(paintedText(paint.Commands())).To(Equal([]string{strings.Repeat("x", inputWindowMaxBytes)}))
		Expect(paint.Commands()[2].Rect.X).To(BeNumerically("<", 3))
		_, ok = paint.TextInputArea(input.ID())
		Expect(ok).To(BeFalse())
		Expect(state.Text()).To(Equal(value))
	},
		ginkgo.Entry("with shaped byte offsets", true),
		ginkgo.Entry("with bounded fallback prefix measurements", false),
	)

	ginkgo.DescribeTable("moves the committed caret and candidate cursor with trailing ASCII spaces", func(prefix string, endpoint, drawnWidth float32) {
		state := NewTextState()
		state.SetText(prefix)
		style := DefaultStyle()
		style.Padding = 3
		input := NewInputBox("field", state, style, nil)
		var router ui.Router
		Expect(router.Register(input)).To(Succeed())
		Expect(router.Focus(input.ID())).To(Succeed())
		var shaped []string
		layout := &ui.LayoutContext{Shape: func(text, _ string, _ float32) (ui.TextGeometry, error) {
			shaped = append(shaped, text)
			// SDL's endpoint omits the spaces, but the width includes them.
			spaceWidth := []float32{0, 5, 11, 17}
			return ui.TextGeometry{
				Size:     ui.Size{Width: drawnWidth + spaceWidth[len(text)-len(prefix)], Height: 20},
				EndCaret: ui.Rect{X: endpoint, Y: 2, Height: 16},
			}, nil
		}}
		constraints := ui.Constraints{Max: ui.Size{Width: 120, Height: 40}}
		for count, spaceWidth := range []float32{0, 5, 11, 17} {
			if count > 0 {
				Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: " "})).To(BeTrue())
			}
			want := prefix + strings.Repeat(" ", count)
			Expect(input.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			input.Paint(paint)
			cursor := style.Padding + endpoint
			if count > 0 {
				cursor = style.Padding + drawnWidth + spaceWidth
			}
			commands := paint.Commands()
			Expect(commands).To(HaveLen(4))
			Expect(commands[3].Type).To(Equal(ui.PaintRect))
			Expect(commands[3].Rect).To(Equal(ui.Rect{X: cursor, Y: 5, Width: 1, Height: 16}))
			area, ok := paint.TextInputArea(input.ID())
			Expect(ok).To(BeTrue())
			Expect(area.Cursor).To(Equal(cursor))
			Expect(state.Text()).To(Equal(want))
			Expect(shaped).To(HaveLen(count + 1))
			Expect(shaped[count]).To(Equal(want))
		}
	},
		ginkgo.Entry("after visible text", "A", float32(14), float32(14)),
		ginkgo.Entry("for spaces alone", "", float32(0), float32(0)),
		ginkgo.Entry("only after ASCII space is appended to a nonbreaking space", "A\u00a0", float32(14), float32(20)),
	)

	ginkgo.DescribeTable("scrolls trailing spaces inside the clipped bounded display", func(shaped bool) {
		state := NewTextState()
		value := "discarded" + strings.Repeat("A", inputWindowMaxBytes-3) + "   "
		state.SetText(value)
		style := DefaultStyle()
		style.Padding = 3
		input := NewInputBox("field", state, style, nil)
		input.SetStateMetadata(ui.StateMetadata{Focus: true})
		tail := value[len(value)-inputWindowMaxBytes:]
		width := float32((inputWindowMaxBytes-3)*14 + 17)
		layout := &ui.LayoutContext{
			Shape: func(text, _ string, _ float32) (ui.TextGeometry, error) {
				Expect(text).To(Equal(tail))
				if !shaped {
					return ui.TextGeometry{}, ui.ErrTextShapeUnsupported
				}
				return ui.TextGeometry{Size: ui.Size{Width: width, Height: 16}, EndCaret: ui.Rect{X: width - 17, Height: 16}}, nil
			},
			Measure: func(text, _ string, _ float32) (ui.Size, error) {
				Expect(shaped).To(BeFalse(), "the shaped path should not remeasure")
				Expect(text).NotTo(BeEmpty())
				Expect(tail).To(HavePrefix(text))
				letters := min(len(text), inputWindowMaxBytes-3)
				spaceWidth := []float32{0, 5, 11, 17}
				return ui.Size{Width: float32(letters*14) + spaceWidth[len(text)-letters], Height: 16}, nil
			},
		}
		Expect(input.Layout(layout, ui.Constraints{Max: ui.Size{Width: 34, Height: 40}})).Error().NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{X: 10, Y: 20})
		input.Paint(paint)
		commands := paint.Commands()[2:] // Skip the field border and background.
		Expect(commands).To(HaveLen(2))
		viewport := ui.Rect{X: 13, Y: 23, Width: 28, Height: 16}
		Expect(commands[0].Text).To(Equal(tail))
		Expect(commands[0].Rect).To(Equal(ui.Rect{X: 40 - width, Y: 23, Width: width, Height: 16}))
		Expect(commands[0].Clip).To(HaveValue(Equal(viewport)))
		Expect(commands[1].Rect).To(Equal(ui.Rect{X: 40, Y: 23, Width: 1, Height: 16}))
		Expect(commands[1].Clip).To(HaveValue(Equal(viewport)))
		area, ok := paint.TextInputArea(input.ID())
		Expect(ok).To(BeTrue())
		Expect(area).To(Equal(ui.TextInputArea{Owner: "field", Bounds: ui.Rect{X: 10, Y: 20, Width: 34, Height: 22}, Cursor: 40}))
		Expect(state.Text()).To(Equal(value))
	}, ginkgo.Entry("with shaped geometry", true), ginkgo.Entry("with unshaped fallback", false))

	ginkgo.It("keeps a long placeholder at the left edge without exposing it as editable text", func() {
		input := NewInputBox("field", NewTextState(), DefaultStyle(), nil)
		prefix := strings.Repeat("é", 127) + "  "
		input.SetPlaceholder(prefix + "not visible")
		var measured []string
		layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			measured = append(measured, text)
			return ui.Size{Width: 512, Height: 16}, nil
		}}
		for _, focus := range []bool{false, true} {
			input.SetStateMetadata(ui.StateMetadata{Focus: focus})
			Expect(input.Layout(layout, ui.Constraints{Max: ui.Size{Width: 40, Height: 40}})).Error().NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			input.Paint(paint)
			Expect(paintedText(paint.Commands())).To(Equal([]string{prefix}))
			Expect(paint.Commands()[2].Rect.X).To(Equal(input.style.Padding))
			area, ok := paint.TextInputArea(input.ID())
			Expect(ok).To(Equal(focus))
			if ok {
				Expect(area.Cursor).To(Equal(input.style.Padding))
			}
		}
		Expect(measured).To(Equal([]string{prefix, prefix}))
		Expect(input.state.Text()).To(BeEmpty())
	})

	ginkgo.It("falls back only for unsupported shaping and propagates other failures", func() {
		state := NewTextState()
		state.SetText("é")
		input := NewInputBox("field", state, DefaultStyle(), nil)
		input.SetStateMetadata(ui.StateMetadata{Focus: true})
		failure := errors.New("native shaping failed")
		calls := 0
		layout := &ui.LayoutContext{
			Measure: func(text, _ string, _ float32) (ui.Size, error) {
				calls++
				return ui.Size{Width: 8, Height: 16}, nil
			},
			Shape: func(string, string, float32) (ui.TextGeometry, error) {
				return ui.TextGeometry{}, failure
			},
		}
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		Expect(input.Layout(layout, constraints)).Error().To(MatchError(failure))
		Expect(calls).To(BeZero())
		failure = fmt.Errorf("unsupported sample: %w", ui.ErrTextShapeUnsupported)
		Expect(input.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(calls).To(Equal(1))
		paint := ui.NewPaintContext(ui.Point{})
		input.Paint(paint)
		area, ok := paint.TextInputArea(input.ID())
		Expect(ok).To(BeTrue())
		Expect(area.Cursor).To(Equal(input.style.Padding + 8))
	})

	ginkgo.DescribeTable("never sends password text or preedit to shaping, measurement, or paint", func(resolved bool) {
		state := NewTextState()
		state.SetText("secret")
		calls := 0
		style := DefaultStyle()
		password := NewPasswordBox(ui.ID("password"), state, style, func(string) { calls++ })
		layoutPassword := password.Layout
		if resolved {
			style.Padding = 3
			layoutPassword = func(context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, error) {
				return password.LayoutResolved(context, constraints, style)
			}
		} else {
			paths := newFileThemePaths(`password { padding: 3px; }`, "", "")
			Expect(paths.load(password)).Error().NotTo(HaveOccurred())
		}
		router := ui.Router{}
		Expect(router.Register(password)).To(Succeed())
		Expect(router.Focus(password.ID())).To(Succeed())

		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "変換", EditStart: 1})).To(BeFalse())
		Expect(state.Text()).To(Equal("secret"))
		Expect(calls).To(BeZero())

		Expect(password.preedit).To(BeZero())
		Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: "変換"})).To(BeTrue())
		Expect(state.Text()).To(Equal("secret変換"))
		Expect(calls).To(Equal(1))
		password.SetPlaceholder("Hint")
		var shaped, measured []string
		layout := &ui.LayoutContext{
			Measure: func(text, _ string, _ float32) (ui.Size, error) {
				measured = append(measured, text)
				return ui.Size{Width: 42, Height: 20}, nil
			},
			Shape: func(text, _ string, _ float32) (ui.TextGeometry, error) {
				shaped = append(shaped, text)
				return ui.TextGeometry{Size: ui.Size{Width: 50, Height: 20}, EndCaret: ui.Rect{X: 48, Height: 20}}, nil
			},
		}
		for _, trial := range []struct {
			value, display string
			caret          float32
		}{{state.Text() + "  ", "••••••••••", 48}, {"", "Hint", 0}} {
			state.SetText(trial.value)
			Expect(layoutPassword(layout, ui.Constraints{Max: ui.Size{Width: 200, Height: 100}})).Error().NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			password.Paint(paint)
			Expect(paintedText(paint.Commands())).To(Equal([]string{trial.display}))
			area, ok := paint.TextInputArea(password.ID())
			Expect(ok).To(BeTrue())
			Expect(area.Cursor).To(Equal(password.style.Padding + trial.caret))
		}
		longSecret := strings.Repeat("secret👩🏽‍💻", 300)
		mask := strings.Repeat("•", inputWindowMaxBytes/len("•"))
		state.SetText(longSecret)
		for _, focus := range []bool{true, false} {
			if !focus {
				router.Blur()
			}
			Expect(layoutPassword(layout, ui.Constraints{Max: ui.Size{Width: 24, Height: 100}})).Error().NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			password.Paint(paint)
			Expect(paintedText(paint.Commands())).To(Equal([]string{mask}))
			_, ok := paint.TextInputArea(password.ID())
			Expect(ok).To(Equal(focus))
		}
		Expect(state.Text()).To(Equal(longSecret))
		Expect(shaped).To(Equal([]string{"••••••••••", "", mask, mask}))
		Expect(measured).To(Equal([]string{"Hint"}))
	}, ginkgo.Entry("compiled file theme", false), ginkgo.Entry("resolved style", true))

	ginkgo.It("paints the nested search window while filtering on the full query", func() {
		tail := strings.Repeat("q", inputWindowMaxBytes)
		state := NewDropdownState()
		state.SetOpen(true)
		state.SetSearchText("x" + tail)
		dropdown := NewDropdown("search", []string{tail}, state, DefaultStyle(), nil, true)
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Register(dropdown.SearchInput())).To(Succeed())
		Expect(router.Focus(dropdown.SearchInput().ID())).To(Succeed())
		layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			Expect(len(text)).To(BeNumerically("<=", inputWindowMaxBytes))
			return ui.Size{Width: float32(len(text) * 10), Height: 16}, nil
		}}
		Expect(dropdown.Layout(layout, ui.Constraints{Max: ui.Size{Width: 48, Height: 200}})).Error().NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		dropdown.Paint(paint)
		Expect(paintedText(paint.Commands())).To(Equal([]string{"^", tail}))
		Expect(dropdown.filtered).To(BeEmpty())
		Expect(state.SearchText()).To(Equal("x" + tail))
		caret := paint.Commands()[len(paint.Commands())-1]
		area, ok := paint.TextInputArea(dropdown.ID())
		Expect(ok).To(BeTrue())
		Expect(area.Cursor).To(Equal(caret.Rect.X))
		Expect(area.Bounds.Width).To(Equal(dropdown.inputRect.Width))
		_, ok = paint.TextInputArea(dropdown.SearchInput().ID())
		Expect(ok).To(BeFalse())
	})

	ginkgo.It("keeps accepted paste bytes and notifies once before grapheme backspace", func() {
		state := NewTextState()
		state.SetText("start\xff")
		var changes []string
		input := NewInputBox("field", state, DefaultStyle(), func(text string) { changes = append(changes, text) })
		part := strings.Repeat("é\x80", 10000)
		Expect(input.HandleEvent(nil, ui.Event{
			Target: input.ID(), Type: ui.EventTextInput, Text: "\t" + part + "\x7f\n👩🏽‍💻",
		})).To(BeTrue())
		Expect(input.HandleEvent(nil, ui.Event{Target: input.ID(), Type: ui.EventKeyDown, Key: "Backspace"})).To(BeTrue())
		Expect(input.HandleEvent(nil, ui.Event{Target: input.ID(), Type: ui.EventTextInput, Text: "\n\x7f"})).To(BeTrue())
		want := "start\xff" + part
		Expect(state.Text()).To(Equal(want))
		Expect(changes).To(Equal([]string{want + "👩🏽‍💻", want}))
	})

	ginkgo.It("gives an owned nine-slice payload precedence over gradients and rounded fills", func() {
		style := DefaultStyle()
		style.BorderRadius = 4
		want := ui.NineTile{Path: "panel.png", Slice: ui.Edges{Left: 2}}
		style.Background = new(want)
		style.Gradient = &ui.Gradient{
			From: ui.Color{R: 1, A: 255}, To: ui.Color{B: 255, A: 255}, Direction: ui.GradientToRight,
		}
		context := ui.NewPaintContext(ui.Point{})
		style.paintBackground(context, ui.Rect{Width: 20, Height: 10})
		commands := context.Commands()
		Expect(commands).To(HaveLen(1))
		Expect(commands[0].Type).To(Equal(ui.PaintNineTile))
		Expect(commands[0].NineTile).To(HaveValue(Equal(want)))
		commands[0].NineTile.Path = "changed.png"
		commands[0].NineTile.Slice.Left = 10
		Expect(style.Background).To(HaveValue(Equal(want)))

		next := ui.NewPaintContext(ui.Point{})
		style.paintBackground(next, ui.Rect{Width: 20, Height: 10})
		Expect(next.Commands()[0].NineTile).To(HaveValue(Equal(want)))
	})

	ginkgo.It("emits shadow and gradient payloads with the border radius", func() {
		style := DefaultStyle()
		style.BorderRadius = 12
		style.Gradient = &ui.Gradient{
			From: ui.Color{R: 1, A: 255}, To: ui.Color{B: 255, A: 255}, Direction: ui.GradientToRight,
		}
		style.Shadow = &ui.Shadow{Offset: ui.Point{X: 1, Y: 2}, Blur: 3, Spread: 1}
		style.ShadowColor = ui.Color{R: 9, A: 255}
		context := ui.NewPaintContext(ui.Point{})
		style.paintRect(context, ui.Rect{Width: 20, Height: 10}, ui.Color{G: 255, A: 255})
		commands := context.Commands()
		Expect(commands).To(HaveLen(3))
		Expect(commands[0].Type).To(Equal(ui.PaintShadow))
		Expect(commands[0].Shadow.Radius).To(Equal(float32(12)))
		Expect(commands[1].Type).To(Equal(ui.PaintRoundedRect))
		Expect(commands[1].RoundedRect.Radius).To(Equal(float32(12)))
		Expect(commands[2].Type).To(Equal(ui.PaintGradient))
		Expect(commands[2].RoundedRect.Radius).To(Equal(float32(12)))
	})
})
