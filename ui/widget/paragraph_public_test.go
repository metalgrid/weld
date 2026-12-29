package widget_test

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Public Paragraph", func() {
	const clusterWord = "e\u0301👩‍💻🇯🇵"
	const explicit = "Uno\r\nDos\rTres\nCuatro\u0085Cinco\u2028Seis\u2029\nSiete\n"
	const customFont = "paragraph-test-face"
	var ctx *ui.LayoutContext
	var style widget.Style

	// The fake service has deterministic logical metrics and needs no installed fonts.
	metrics := func(advance float32) *ui.LayoutContext {
		return &ui.LayoutContext{Measure: func(text, _ string, px float32) (ui.Size, error) {
			return ui.Size{Width: float32(utf8.RuneCountInString(text)) * px * advance, Height: px}, nil
		}}
	}

	ginkgo.BeforeEach(func() {
		style = widget.DefaultStyle()
		style.Padding = 0
		style.FontSize = 16
		ctx = metrics(.5)
	})

	render := func(element ui.Element, context *ui.LayoutContext, constraints ui.Constraints) (ui.Size, []ui.PaintCommand) {
		ginkgo.GinkgoHelper()
		size, err := element.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		element.Paint(paint)
		return size, paint.Commands()
	}
	textRuns := func(commands []ui.PaintCommand) []ui.PaintCommand {
		var runs []ui.PaintCommand
		for _, cmd := range commands {
			if cmd.Type == ui.PaintText && cmd.Text != "" {
				runs = append(runs, cmd)
			}
		}
		return runs
	}
	lines := func(commands []ui.PaintCommand) []string {
		var values []string
		for _, run := range textRuns(commands) {
			values = append(values, run.Text)
		}
		return values
	}
	visible := func(cmd ui.PaintCommand) bool {
		if cmd.Clip == nil {
			return cmd.Rect.Width > 0 && cmd.Rect.Height > 0
		}
		r, c := cmd.Rect, *cmd.Clip
		return max(r.X, c.X) < min(r.X+r.Width, c.X+c.Width) &&
			max(r.Y, c.Y) < min(r.Y+r.Height, c.Y+c.Height)
	}

	ginkgo.It("lays out three 258×214 cards with localized wrapping, explicit breaks and a line cap", func() {
		frame := ui.Size{Width: 258, Height: 214}
		french := widget.NewParagraph("french", "Demain nous visiterons la bibliothèque puis nous déjeunerons près du marché.", style)
		spanish := widget.NewParagraph("spanish", explicit, style)
		german := widget.NewParagraph("german", "Donaudampfschifffahrtsgesellschaft "+strings.Repeat(clusterWord, 12), style)
		german.SetMaxLines(2)

		paintCard := func(id ui.ID, paragraph *widget.Paragraph) []ui.PaintCommand {
			ginkgo.GinkgoHelper()
			card := ui.NewColumn(id, paragraph)
			size, commands := render(card, ctx, ui.Constraints{Min: frame, Max: frame})
			Expect(size).To(Equal(frame))
			for _, run := range textRuns(commands) {
				Expect(visible(run)).To(BeTrue(), "card %s: %q", id, run.Text)
				Expect(run.Clip).NotTo(BeNil())
				Expect(run.Clip.X + run.Clip.Width).To(BeNumerically("<=", frame.Width))
				Expect(run.Clip.Y + run.Clip.Height).To(BeNumerically("<=", frame.Height))
			}
			return commands
		}

		frenchLines := lines(paintCard("card-fr", french))
		Expect(len(frenchLines)).To(BeNumerically(">", 1))
		Expect(strings.Join(frenchLines, " ")).To(Equal("Demain nous visiterons la bibliothèque puis nous déjeunerons près du marché."))
		Expect(lines(paintCard("card-es", spanish))).To(Equal([]string{"Uno", "Dos", "Tres", "Cuatro", "Cinco", "Seis", "Siete"}))
		germanLines := lines(paintCard("card-de", german))
		Expect(germanLines).To(HaveLen(2))
		Expect(germanLines[0]).To(HavePrefix("Donaudampf"))
		Expect(germanLines[1]).To(HaveSuffix("…"))
	})

	ginkgo.It("greedily wraps complete words and reflows after live text and width changes", func() {
		paragraph := widget.NewParagraph("live", "un deux trois quatre", style)
		narrow := ui.Constraints{Max: ui.Size{Width: 83, Height: 300}}
		wide := ui.Constraints{Max: ui.Size{Width: 800, Height: 300}}
		narrowSize, commands := render(paragraph, ctx, narrow)
		Expect(narrowSize.Width).To(Equal(narrow.Max.Width))
		Expect(lines(commands)).To(Equal([]string{"un deux", "trois", "quatre"}))
		wideSize, commands := render(paragraph, ctx, wide)
		Expect(wideSize.Width).To(Equal(wide.Max.Width))
		Expect(wideSize.Height).To(BeNumerically("<", narrowSize.Height))
		Expect(lines(commands)).To(Equal([]string{"un deux trois quatre"}))

		paragraph.SetMaxLines(1)
		_, commands = render(paragraph, ctx, narrow)
		Expect(lines(commands)).To(ConsistOf(HaveSuffix("…")))
		paragraph.SetText("Neu\nété")
		paragraph.SetMaxLines(0)
		_, commands = render(paragraph, ctx, narrow)
		Expect(lines(commands)).To(Equal([]string{"Neu", "été"}))

		paragraph.SetMaxLines(2)
		_, commands = render(paragraph, ctx, narrow)
		Expect(lines(commands)).To(Equal([]string{"Neu", "été"}), "a positive cap that fits must not add an ellipsis")
	})

	ginkgo.It("leaves an existing Label single-line at the same narrow width", func() {
		const text = "un deux trois quatre"
		constraints := ui.Constraints{Max: ui.Size{Width: 83, Height: 300}}
		label := widget.NewLabel("single-line", text, style)
		_, commands := render(label, ctx, constraints)
		Expect(lines(commands)).To(Equal([]string{text}))
	})

	ginkgo.It("keeps combining marks, emoji joiners and flags together at a tiny width", func() {
		paragraph := widget.NewParagraph("graphemes", strings.Repeat(clusterWord, 2), style)
		// With the fake metrics, each cluster fits but no two clusters fit together.
		_, commands := render(paragraph, ctx, ui.Constraints{Max: ui.Size{Width: 26, Height: 200}})
		Expect(lines(commands)).To(Equal([]string{"e\u0301", "👩‍💻", "🇯🇵", "e\u0301", "👩‍💻", "🇯🇵"}))

		_, commands = render(paragraph, ctx, ui.Constraints{Max: ui.Size{Width: 1, Height: 200}})
		for _, run := range textRuns(commands) {
			if visible(run) {
				Expect(run.Clip).NotTo(BeNil(), "an overwide grapheme must not escape the tiny allocation")
				Expect(run.Clip.X + run.Clip.Width).To(BeNumerically("<=", 1))
			}
		}
	})

	ginkgo.It("bounds measured and painted runs in UTF-8 bytes even at a very large width", func() {
		ordinary := strings.Repeat("界", 190)
		oversized := "e" + strings.Repeat("\u0301", 140)
		paragraph := widget.NewParagraph("budget", ordinary, style)
		baseMeasure := ctx.Measure
		ctx.Measure = func(text, font string, px float32) (ui.Size, error) {
			Expect(utf8.ValidString(text)).To(BeTrue())
			Expect(len(text)).To(BeNumerically("<=", 256), "measurement run exceeds the byte limit")
			return baseMeasure(text, font, px)
		}
		constraints := ui.Constraints{Max: ui.Size{Width: 10000, Height: 400}}
		join := func(commands []ui.PaintCommand) string {
			ginkgo.GinkgoHelper()
			var displayed strings.Builder
			for _, run := range textRuns(commands) {
				Expect(utf8.ValidString(run.Text)).To(BeTrue())
				Expect(len(run.Text)).To(BeNumerically("<=", 256), "paint run exceeds the byte limit")
				displayed.WriteString(run.Text)
			}
			return displayed.String()
		}
		_, commands := render(paragraph, ctx, constraints)
		Expect(join(commands)).To(Equal(ordinary), "ordinary graphemes must not be dropped or replaced")

		paragraph.SetText("A" + oversized + "Z")
		_, commands = render(paragraph, ctx, constraints)
		Expect(join(commands)).To(And(HavePrefix("A"), HaveSuffix("Z"), Not(Equal("AZ")), Not(ContainSubstring("\u0301"))))
	})

	ginkgo.It("reserves blank and trailing lines and increases spacing with a line gap", func() {
		paragraph := widget.NewParagraph("breaks", explicit, style)
		constraints := ui.Constraints{Max: ui.Size{Width: 258, Height: 400}}
		size, commands := render(paragraph, ctx, constraints)
		runs := textRuns(commands)
		Expect(lines(commands)).To(Equal([]string{"Uno", "Dos", "Tres", "Cuatro", "Cinco", "Seis", "Siete"}))
		step := runs[1].Rect.Y - runs[0].Rect.Y
		Expect(step).To(BeNumerically(">", 0))
		for i := 1; i < len(runs)-1; i++ {
			Expect(runs[i].Rect.Y - runs[i-1].Rect.Y).To(BeNumerically("~", step, .01))
		}
		Expect(runs[6].Rect.Y - runs[5].Rect.Y).To(BeNumerically(">", step))

		paragraph.SetText(strings.TrimSuffix(explicit, "\n"))
		withoutTrailing, _ := render(paragraph, ctx, constraints)
		Expect(withoutTrailing.Height).To(BeNumerically("<", size.Height))
		paragraph.SetLineGap(5)
		withGap, commands := render(paragraph, ctx, constraints)
		Expect(withGap.Height).To(BeNumerically(">", withoutTrailing.Height))
		spaced := textRuns(commands)
		Expect(spaced[1].Rect.Y - spaced[0].Rect.Y).To(BeNumerically(">", step))
	})

	ginkgo.It("clips at the allocated height without treating clipping as a line cap", func() {
		paragraph := widget.NewParagraph("height", "First\nSecond\nThird", style)
		constraints := ui.Constraints{Max: ui.Size{Width: 258, Height: 400}}
		natural, commands := render(paragraph, ctx, constraints)
		Expect(lines(commands)).To(Equal([]string{"First", "Second", "Third"}))
		runs := textRuns(commands)
		constraints.Max.Height = runs[1].Rect.Y + runs[1].Rect.Height/2
		Expect(natural.Height).To(BeNumerically(">", constraints.Max.Height))
		clipped, commands := render(paragraph, ctx, constraints)
		Expect(clipped.Height).To(BeNumerically("<=", constraints.Max.Height))
		Expect(strings.Join(lines(commands), "")).NotTo(ContainSubstring("…"))
		var shown []string
		for _, run := range textRuns(commands) {
			if visible(run) {
				shown = append(shown, run.Text)
				if run.Rect.Y+run.Rect.Height > clipped.Height {
					Expect(run.Clip).NotTo(BeNil())
					Expect(run.Clip.Y + run.Clip.Height).To(BeNumerically("<=", clipped.Height))
				}
			}
		}
		Expect(shown).To(ContainElement("First"))
		Expect(shown).NotTo(ContainElement("Third"))
	})

	ginkgo.It("remeasures the custom face when the logical text context changes scale", func() {
		style.FontPath = customFont
		paragraph := widget.NewParagraph("scale", "eins zwei drei vier", style)
		constraints := ui.Constraints{Max: ui.Size{Width: 130, Height: 214}}
		first, commands := render(paragraph, ctx, constraints)
		Expect(lines(commands)).To(HaveLen(2))
		for _, run := range textRuns(commands) {
			Expect(run.FontPath).To(Equal(customFont))
		}

		// Simulate different effective glyph advances without changing the box or font.
		scaled := metrics(1)
		measure := scaled.Measure
		scaled.Measure = func(text, font string, px float32) (ui.Size, error) {
			Expect(font).To(Equal(customFont))
			return measure(text, font, px)
		}
		second, commands := render(paragraph, scaled, constraints)
		Expect(second.Height).To(BeNumerically(">", first.Height))
		Expect(len(lines(commands))).To(BeNumerically(">", 2))
		Expect(strings.Join(lines(commands), " ")).To(Equal("eins zwei drei vier"))
		for _, run := range textRuns(commands) {
			Expect(run.FontPath).To(Equal(customFont))
		}
		back, commands := render(paragraph, ctx, constraints)
		Expect(back.Height).To(Equal(first.Height))
		Expect(lines(commands)).To(HaveLen(2))
	})

	ginkgo.It("honors the paragraph host color, typography, background and box properties", func() {
		paragraph := widget.NewParagraph("themed", "Note", style)
		constraints := ui.Constraints{Max: ui.Size{Width: 258, Height: 214}}
		natural, _ := render(paragraph, ctx, constraints)
		dir := ginkgo.GinkgoT().TempDir()
		base := filepath.Join(dir, "base.css")
		light := filepath.Join(dir, "light.css")
		dark := filepath.Join(dir, "dark.css")
		Expect(os.WriteFile(base, []byte(`paragraph#themed {
			color: #123; font-size: 19px; background-color: #def;
			width: 108px; height: 68px; padding: 4px 9px 5px 13px;
			margin: 6px 7px 8px 11px;
		}`), 0o600)).To(Succeed())
		Expect(os.WriteFile(light, nil, 0o600)).To(Succeed())
		Expect(os.WriteFile(dark, nil, 0o600)).To(Succeed())
		_, err := widget.LoadFileTheme(base, light, dark, paragraph)
		Expect(err).NotTo(HaveOccurred())

		size, commands := render(paragraph, ctx, constraints)
		Expect(size.Width).To(BeNumerically("<", natural.Width))
		Expect(size.Height).To(BeNumerically(">", natural.Height))
		Expect(size.Height).To(BeNumerically("<", constraints.Max.Height))
		ink := ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}
		fillColor := ui.Color{R: 0xdd, G: 0xee, B: 0xff, A: 255}
		Expect(commands).To(ContainElement(And(HaveField("Type", ui.PaintRect), HaveField("Color", fillColor))))
		runs := textRuns(commands)
		Expect(runs).To(HaveLen(1))
		Expect(runs[0]).To(And(HaveField("Text", "Note"), HaveField("Color", ink), HaveField("FontSize", float32(19))))
		for _, cmd := range commands {
			if cmd.Type == ui.PaintRect && cmd.Color == fillColor {
				Expect(cmd.Rect.X).To(BeNumerically(">", 0), "the left margin precedes the fill")
				Expect(cmd.Rect.Y).To(BeNumerically(">", 0), "the top margin precedes the fill")
				Expect(runs[0].Rect.X).To(BeNumerically(">", cmd.Rect.X), "the left padding precedes the text")
				Expect(runs[0].Rect.Y).To(BeNumerically(">", cmd.Rect.Y), "the top padding precedes the text")
			}
		}
	})

	ginkgo.DescribeTable("rejects invalid paragraph settings at layout time", func(gap float32, count int) {
		paragraph := widget.NewParagraph("invalid", "text", style)
		paragraph.SetLineGap(gap)
		paragraph.SetMaxLines(count)
		constraints := ui.Constraints{Max: ui.Size{Width: 258, Height: 214}}
		_, err := paragraph.Layout(ctx, constraints)
		Expect(err).To(HaveOccurred())

		paragraph.SetLineGap(0)
		paragraph.SetMaxLines(0)
		_, err = paragraph.Layout(ctx, constraints)
		Expect(err).NotTo(HaveOccurred())
	},
		ginkgo.Entry("a negative gap", float32(-1), 0),
		ginkgo.Entry("a NaN gap", float32(math.NaN()), 0),
		ginkgo.Entry("a positive infinite gap", float32(math.Inf(1)), 0),
		ginkgo.Entry("a negative infinite gap", float32(math.Inf(-1)), 0),
		ginkgo.Entry("a negative line cap", float32(0), -1),
	)
})
