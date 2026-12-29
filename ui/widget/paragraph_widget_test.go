package widget

import (
	"errors"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Paragraph", func() {
	var paragraph *Paragraph
	var context *ui.LayoutContext
	var constraints ui.Constraints
	var measurements int

	textCommands := func(paint *ui.PaintContext) []ui.PaintCommand {
		paragraph.Paint(paint)
		var text []ui.PaintCommand
		for _, command := range paint.Commands() {
			if command.Type == ui.PaintText {
				text = append(text, command)
			}
		}
		return text
	}
	paintedText := func() string {
		var text strings.Builder
		for _, command := range textCommands(ui.NewPaintContext(ui.Point{})) {
			text.WriteString(command.Text)
		}
		return text.String()
	}

	ginkgo.BeforeEach(func() {
		style := DefaultStyle()
		style.Padding = 0
		paragraph = NewParagraph("copy", "", style)
		constraints = ui.Constraints{Max: ui.Size{Width: 100, Height: 100}}
		measurements = 0
		context = &ui.LayoutContext{Measure: func(text, _ string, size float32) (ui.Size, error) {
			measurements++
			Expect(utf8.ValidString(text)).To(BeTrue())
			Expect(len(text)).To(BeNumerically("<=", 256))
			return ui.Size{Width: float32(utf8.RuneCountInString(text)) * 5, Height: 10}, nil
		}}
	})

	ginkgo.It("culls clipped runs before submitting to the GPU", func() {
		paragraph.SetText(strings.Repeat("x\n", 1100))
		constraints.Max.Height = 12000
		_, err := paragraph.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		paint.SetClip(ui.Rect{Y: 7995, Width: 100, Height: 10})
		commands := textCommands(paint)
		Expect(commands).To(HaveLen(2))
		Expect(commands[0].Rect.Y).To(Equal(float32(7990)))
	})
	ginkgo.It("stops measuring after a tall line covers the full height", func() {
		paragraph.SetText("tall\nhidden")
		constraints.Max.Height = 20
		context.Measure = func(text, _ string, _ float32) (ui.Size, error) {
			if text == "hidden" {
				return ui.Size{}, errors.New("measured hidden line")
			}
			if text == "tall" {
				return ui.Size{Width: 20, Height: 22}, nil
			}
			return ui.Size{Width: 5, Height: 10}, nil
		}
		Expect(paragraph.Layout(context, constraints)).To(Equal(ui.Size{Width: 100, Height: 20}))
		Expect(paintedText()).To(Equal("tall"))
	})
	ginkgo.It("wraps at word boundaries to the allocated width and uses the tallest run on each line", func() {
		paragraph.SetText("ab cd e")
		paragraph.SetLineGap(2)
		constraints.Max.Width = 19
		measure := context.Measure
		context.Measure = func(text, font string, size float32) (ui.Size, error) {
			metrics, err := measure(text, font, size)
			if text == "ab" {
				metrics.Height = 14
			}
			return metrics, err
		}
		Expect(paragraph.Layout(context, constraints)).To(Equal(ui.Size{Width: 19, Height: 38}))
		commands := textCommands(ui.NewPaintContext(ui.Point{}))
		Expect(commands).To(HaveLen(3))
		Expect(commands[0]).To(And(HaveField("Text", "ab"), HaveField("Rect.Y", float32(0))))
		Expect(commands[1]).To(And(HaveField("Text", "cd"), HaveField("Rect.Y", float32(16))))
		Expect(commands[2]).To(And(HaveField("Text", "e"), HaveField("Rect.Y", float32(28))))
	})

	ginkgo.It("keeps blank lines and trailing breaks across the explicit Unicode break forms", func() {
		constraints.Max.Height = 150
		paragraph.SetText("a\r\n\rb\nc\u0085d\u2028e\u2029")
		paragraph.SetLineGap(1)
		Expect(paragraph.Layout(context, constraints)).To(Equal(ui.Size{Width: 100, Height: 76}))
		commands := textCommands(ui.NewPaintContext(ui.Point{}))
		Expect(commands).To(HaveLen(5))
		for i, y := range []float32{0, 22, 33, 44, 55} {
			Expect(commands[i].Rect.Y).To(Equal(y))
		}
		Expect(paintedText()).To(Equal("abcde"))
		paragraph.SetText("")
		Expect(paragraph.Layout(context, constraints)).To(Equal(ui.Size{Width: 100, Height: 10}))
		Expect(paintedText()).To(BeEmpty())
	})

	ginkgo.It("splits long words by grapheme and bounds both measured and painted runs", func() {
		paragraph.SetText("e\u0301e\u0301")
		constraints.Max.Width = 10
		Expect(paragraph.Layout(context, constraints)).To(Equal(ui.Size{Width: 10, Height: 20}))
		commands := textCommands(ui.NewPaintContext(ui.Point{}))
		Expect(commands).To(HaveLen(2))
		Expect(commands[0].Text).To(Equal("e\u0301"))
		Expect(commands[1].Text).To(Equal("e\u0301"))

		constraints.Max.Width = 2500
		longWord := strings.Repeat("q", 300)
		paragraph.SetText(longWord + "\na" + strings.Repeat("\u0301", 140))
		Expect(paragraph.Layout(context, constraints)).To(Equal(ui.Size{Width: 2500, Height: 20}))
		for _, command := range textCommands(ui.NewPaintContext(ui.Point{})) {
			Expect(len(command.Text)).To(BeNumerically("<=", 256))
			Expect(utf8.ValidString(command.Text)).To(BeTrue())
		}
		Expect(paintedText()).To(Equal(longWord + "\uFFFD"))
	})

	ginkgo.It("ellipsizes a real line cap but only clips a short height", func() {
		paragraph.SetText("aa\nbb\ncc")
		paragraph.SetMaxLines(2)
		Expect(paragraph.Layout(context, constraints)).To(Equal(ui.Size{Width: 100, Height: 20}))
		Expect(paintedText()).To(Equal("aabb…"))

		paragraph.SetMaxLines(0)
		constraints.Max.Height = 15
		Expect(paragraph.Layout(context, constraints)).To(Equal(ui.Size{Width: 100, Height: 15}))
		paint := ui.NewPaintContext(ui.Point{X: 2, Y: 3})
		paint.SetClip(ui.Rect{X: 1, Y: 1, Width: 99, Height: 20})
		commands := textCommands(paint)
		Expect(commands).To(HaveLen(2))
		Expect(commands[1].Text).To(Equal("bb"))
		Expect(commands[1].Rect.Y).To(Equal(float32(13)))
		Expect(commands[1].Clip).To(Equal(new(ui.Rect{X: 3, Y: 4, Width: 99, Height: 14})))
	})

	ginkgo.It("does bounded measurement and preserves the clipped portion of a gap", func() {
		paragraph.SetText(strings.Repeat("ab\n", 10000))
		paragraph.SetLineGap(10)
		constraints.Max.Height = 15
		Expect(paragraph.Layout(context, constraints)).To(Equal(ui.Size{Width: 100, Height: 15}))
		Expect(measurements).To(BeNumerically("<", 20))
		Expect(paintedText()).To(Equal("ab"))
	})

	ginkgo.DescribeTable("rejects invalid line settings during layout",
		func(gap float32, count int, message string) {
			paragraph.SetLineGap(gap)
			paragraph.SetMaxLines(count)
			Expect(paragraph.Layout(context, constraints)).Error().To(MatchError(ContainSubstring(message)))
			Expect(measurements).To(BeZero())
		},
		ginkgo.Entry("negative gap", float32(-1), 0, "line gap"),
		ginkgo.Entry("NaN gap", float32(math.NaN()), 0, "line gap"),
		ginkgo.Entry("infinite gap", float32(math.Inf(1)), 0, "line gap"),
		ginkgo.Entry("negative count", float32(0), -1, "max lines"),
	)

	ginkgo.It("paints only the last successful layout and remeasures with the next context", func() {
		paragraph.SetText("old")
		Expect(paragraph.Layout(context, constraints)).To(Equal(ui.Size{Width: 100, Height: 10}))
		count := measurements
		paragraph.SetText("new")
		Expect(paintedText()).To(Equal("old"))
		Expect(measurements).To(Equal(count))

		failed := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			if text == "Mg" {
				return ui.Size{Width: 10, Height: 10}, nil
			}
			return ui.Size{}, errors.New("test: measurement unavailable")
		}}
		Expect(paragraph.Layout(failed, constraints)).Error().To(MatchError(ContainSubstring("measurement unavailable")))
		Expect(paintedText()).To(Equal("old"))

		next := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: float32(len(text)), Height: 17}, nil
		}}
		Expect(paragraph.Layout(next, constraints)).To(Equal(ui.Size{Width: 100, Height: 17}))
		Expect(paintedText()).To(Equal("new"))
	})

	ginkgo.It("applies file theme host dimensions, padding, margin and colors until bypassed", func() {
		paragraph.SetText("ab cd")
		paths := newFileThemePaths(`paragraph#copy {
			width: 27px; height: 23px; padding: 2px 3px 4px 5px;
			margin: 1px 2px 3px 4px; background-color: #123; color: #456; font-size: 13px;
		}`, "", "")
		theme, err := paths.load(paragraph)
		Expect(err).NotTo(HaveOccurred())
		Expect(theme.HostStyle(paragraph)).To(HaveField("FontSize", float32(13)))
		Expect(paragraph.Layout(context, constraints)).To(Equal(ui.Size{Width: 33, Height: 27}))
		paint := ui.NewPaintContext(ui.Point{})
		commands := textCommands(paint)
		Expect(commands).To(HaveLen(2))
		Expect(commands[0]).To(And(
			HaveField("Text", "ab"), HaveField("FontSize", float32(13)),
			HaveField("Color", ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}),
			HaveField("Rect", ui.Rect{X: 9, Y: 3, Width: 10, Height: 10}),
			HaveField("Clip", Equal(new(ui.Rect{X: 9, Y: 3, Width: 19, Height: 17}))),
		))
		Expect(paint.Commands()).To(ContainElement(And(
			HaveField("Type", ui.PaintRect), HaveField("Rect", ui.Rect{X: 4, Y: 1, Width: 27, Height: 23}),
			HaveField("Color", ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}),
		)))

		style := DefaultStyle()
		style.Padding = 0
		Expect(paragraph.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 100, Height: 10}))
		Expect(paintedText()).To(Equal("ab cd"))
		Expect(paragraph.Layout(context, constraints)).To(Equal(ui.Size{Width: 33, Height: 27}))
	})
})
