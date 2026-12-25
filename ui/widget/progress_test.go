package widget

import (
	"math"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("ProgressBar", func() {
	ginkgo.It("clamps every construction value without exposing mutable state", func() {
		cases := []struct {
			value float32
			want  float32
		}{
			{value: -1, want: 0},
			{value: 2, want: 1},
			{value: float32(math.NaN()), want: 0},
			{value: float32(math.Inf(-1)), want: 0},
			{value: float32(math.Inf(1)), want: 1},
			{value: 0.25, want: 0.25},
		}
		for _, testCase := range cases {
			progress := NewProgressBar(ui.ID("progress"), testCase.value, DefaultStyle())
			Expect(progress.Value()).To(Equal(testCase.want))
			Expect(progress.HandleEvent(nil, ui.Event{Type: ui.EventPointerUp})).To(BeFalse())
			Expect(progress.Value()).To(Equal(testCase.want))
		}
	})

	ginkgo.It("paints clipped fills at value boundaries", func() {
		style := DefaultStyle()
		style.Padding = 0
		style.IndicatorSize = 10
		constraints := ui.Constraints{
			Min: ui.Size{Width: 100, Height: 10},
			Max: ui.Size{Width: 100, Height: 10},
		}
		for _, testCase := range []struct {
			value        float32
			commandCount int
			fillWidth    float32
		}{
			{value: 0, commandCount: 1},
			{value: 0.25, commandCount: 2, fillWidth: 25},
			{value: 1, commandCount: 2, fillWidth: 100},
		} {
			progress := NewProgressBar(ui.ID("progress"), testCase.value, style)
			size, err := progress.Layout(nil, constraints)
			Expect(err).NotTo(HaveOccurred())
			Expect(size).To(Equal(ui.Size{Width: 100, Height: 10}))
			context := ui.NewPaintContext(ui.Point{})
			progress.Paint(context)
			commands := context.Commands()
			Expect(commands).To(HaveLen(testCase.commandCount))
			for _, command := range commands {
				Expect(command.Clip).NotTo(BeNil())
			}
			if testCase.commandCount == 2 {
				Expect(commands[1].Rect.Width).To(Equal(testCase.fillWidth))
				Expect(commands[1].Rect.Height).To(Equal(float32(10)))
			}
		}
	})

	ginkgo.It("paints the resolved track and inset fill without changing legacy styling", func() {
		defaults := DefaultStyle()
		progress := NewProgressBar("progress", 0.25, defaults)
		const invalidInline = "padding: bogus;"
		progress.SetInlineStyle(invalidInline)
		sheet, err := ui.ParseStyleSheet(`progress-bar { indicator-size: bogus; }`)
		Expect(err).NotTo(HaveOccurred())
		layout := &ui.LayoutContext{StyleSheet: sheet}
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		style := defaults
		style.Padding = 4
		style.IndicatorSize = 10
		style.Margin = ui.Edges{Left: 4, Top: 2}
		style.BackgroundColor = ui.Color{R: 30, A: 255}
		style.SelectionColor = ui.Color{G: 200, A: 255}
		Expect(progress.LayoutResolved(layout, constraints, style)).To(Equal(ui.Size{Width: 132, Height: 20}))
		paint := ui.NewPaintContext(ui.Point{})
		progress.Paint(paint)
		Expect(paint.Commands()).To(HaveLen(2))
		Expect(paint.Commands()[0].Rect).To(Equal(ui.Rect{X: 4, Y: 2, Width: 128, Height: 18}))
		Expect(paint.Commands()[0].Color).To(Equal(style.BackgroundColor))
		Expect(paint.Commands()[1].Rect).To(Equal(ui.Rect{X: 8, Y: 6, Width: 30, Height: 10}))
		Expect(paint.Commands()[1].Clip).To(Equal(new(ui.Rect{X: 8, Y: 6, Width: 120, Height: 10})))
		Expect(paint.Commands()[1].Color).To(Equal(style.SelectionColor))

		Expect(progress.InlineStyle()).To(Equal(invalidInline))
		Expect(progress.Layout(layout, constraints)).Error().To(MatchError(ContainSubstring("invalid stylesheet")))
		Expect(progress.Layout(nil, constraints)).Error().To(MatchError(ContainSubstring("invalid inline style")))
		progress.SetInlineStyle("")
		Expect(progress.Layout(nil, constraints)).To(Equal(ui.Size{Width: 136, Height: 32}))
		paint = ui.NewPaintContext(ui.Point{})
		progress.Paint(paint)
		Expect(paint.Commands()[0].Color).To(Equal(defaults.BackgroundColor))
		Expect(paint.Commands()[1].Color).To(Equal(defaults.SelectionColor))
	})

	ginkgo.It("validates resolved dimensions and preserves progress-specific constraints", func() {
		style := DefaultStyle()
		progress := NewProgressBar("progress", 0.5, style)
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 100}}
		badBounds := constraints
		badBounds.Max.Width = float32(math.Inf(1))
		Expect(progress.LayoutResolved(nil, badBounds, style)).Error().To(MatchError(ContainSubstring("progress bar maximum width must be finite")))
		style.IndicatorSize = float32(math.Inf(1))
		Expect(progress.LayoutResolved(nil, constraints, style)).Error().To(MatchError(ContainSubstring("dimensions must be finite")))
	})

	ginkgo.It("rejects invalid layout dimensions", func() {
		cases := []ui.Constraints{
			{Max: ui.Size{Width: -1, Height: 10}},
			{Min: ui.Size{Width: float32(math.NaN())}, Max: ui.Size{Width: 10, Height: 10}},
			{Min: ui.Size{Width: 20, Height: 10}, Max: ui.Size{Width: 10, Height: 10}},
			{Max: ui.Size{Width: float32(math.Inf(1)), Height: 10}},
		}
		for _, constraints := range cases {
			progress := NewProgressBar(ui.ID("progress"), 0.5, DefaultStyle())
			_, err := progress.Layout(nil, constraints)
			Expect(err).To(HaveOccurred())
		}
	})
})
