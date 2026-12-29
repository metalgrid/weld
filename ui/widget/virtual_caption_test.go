package widget

import (
	"errors"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/textcell"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Virtual caption fitting", func() {
	const fontSize = 12
	color := ui.Color{A: 255}
	metrics := func(text, _ string, _ float32) (ui.Size, error) {
		return ui.Size{Width: float32(utf8.RuneCountInString(text)) * 8, Height: 10}, nil
	}
	paint := func(caption textcell.Caption) []ui.PaintCommand {
		context := ui.NewPaintContext(ui.Point{X: 0.5, Y: 0.5})
		caption.Paint(context, textcell.SnapWindow)
		return context.Commands()
	}

	ginkgo.It("caps long Unicode before measurement and fits in bounded probes", func() {
		for _, n := range []int{100, 1 << 20} {
			run := textcell.Run{Text: strings.Repeat("🙂", n), FontSize: fontSize, Color: color}
			for _, tc := range []struct {
				width float32
				want  string
			}{
				{width: 1024, want: strings.Repeat("🙂", 63) + "…"},
				{width: 32, want: "🙂🙂🙂…"},
			} {
				calls := 0
				measure := func(text, font string, size float32) (ui.Size, error) {
					calls++
					Expect(len(text)).To(BeNumerically("<=", 256))
					Expect(utf8.ValidString(text)).To(BeTrue())
					return metrics(text, font, size)
				}
				caption, err := virtualCaption(measure, textcell.CaptionStyle{}, ui.Rect{Width: tc.width, Height: 14}, run)
				Expect(err).NotTo(HaveOccurred())
				Expect(calls).To(BeNumerically("<=", 10))
				Expect(paint(caption)).To(ConsistOf(HaveField("Text", tc.want)))
			}
		}
	})

	ginkgo.It("preserves a full 256-byte run when it fits without retaining its backing buffer", func() {
		model := strings.Repeat("a", 1<<20)
		run := textcell.Run{Text: model[:256], Color: color, FontSize: fontSize}
		measure := func(text, font string, size float32) (ui.Size, error) {
			Expect(text).To(Equal(run.Text))
			Expect(unsafe.StringData(text) == unsafe.StringData(model)).To(BeFalse())
			return metrics(text, font, size)
		}
		caption, err := virtualCaption(measure, textcell.CaptionStyle{}, ui.Rect{Width: 2048, Height: 12}, run)
		Expect(err).NotTo(HaveOccurred())
		commands := paint(caption)
		Expect(commands).To(ConsistOf(HaveField("Text", run.Text)))
		Expect(unsafe.StringData(commands[0].Text) == unsafe.StringData(model)).To(BeFalse())
	})

	ginkgo.It("fits and paints ellipsis with the registered face inside the padded cell", func() {
		const face = "registered-body"
		style := textcell.NewCaptionStyle(presentation.Slots{}, ui.Edges{Left: 2, Right: 4}, textcell.Right)
		run := textcell.Run{Text: "abcdef", Font: face, FontSize: fontSize, Color: color}
		measure := func(text, font string, size float32) (ui.Size, error) {
			Expect(font).To(Equal(face))
			Expect(size).To(BeEquivalentTo(fontSize))
			return metrics(text, font, size)
		}
		caption, err := virtualCaption(measure, style, ui.Rect{X: 0.25, Y: 0.25, Width: 41, Height: 15}, run)
		Expect(err).NotTo(HaveOccurred())
		Expect(paint(caption)).To(ConsistOf(Equal(ui.PaintCommand{
			Type: ui.PaintText, Text: "abc…", FontPath: face, FontSize: fontSize, Color: color,
			Rect: ui.Rect{X: 6, Y: 3, Width: 32, Height: 10},
			Clip: new(ui.Rect{X: 2.75, Y: 0.75, Width: 35, Height: 15}),
		})))
	})

	ginkgo.It("makes room for the marker when a byte-limit run nearly fits", func() {
		run := textcell.Run{Text: strings.Repeat("a", 256), FontSize: fontSize, Color: color}
		measure := func(text, font string, size float32) (ui.Size, error) {
			Expect(len(text)).To(BeNumerically("<=", 256))
			return metrics(text, font, size)
		}
		caption, err := virtualCaption(measure, textcell.CaptionStyle{}, ui.Rect{Width: 2040, Height: 14}, run)
		Expect(err).NotTo(HaveOccurred())
		Expect(paint(caption)).To(ConsistOf(HaveField("Text", strings.Repeat("a", 253)+"…")))
	})

	ginkgo.It("paints nothing when even ellipsis cannot fit", func() {
		run := textcell.Run{Text: strings.Repeat("a", 256), FontSize: fontSize, Color: color}
		calls := 0
		measure := func(text, font string, size float32) (ui.Size, error) {
			calls++
			Expect(len(text)).To(BeNumerically("<=", 256))
			return metrics(text, font, size)
		}
		caption, err := virtualCaption(measure, textcell.CaptionStyle{}, ui.Rect{Width: 7, Height: 14}, run)
		Expect(err).NotTo(HaveOccurred())
		Expect(calls).To(BeNumerically("<=", 10))
		Expect(paint(caption)).To(BeEmpty())
	})

	ginkgo.It("does not measure an empty or invisible caption", func() {
		for _, run := range []textcell.Run{{Color: color}, {Text: "invisible"}} {
			caption, err := virtualCaption(nil, textcell.CaptionStyle{}, ui.Rect{Width: 20, Height: 14}, run)
			Expect(err).NotTo(HaveOccurred())
			Expect(paint(caption)).To(BeEmpty())
		}
	})

	ginkgo.It("rejects malformed or multiline display text without measuring it", func() {
		for _, text := range []string{"a\nb", "a\rb", "a\x00b", "a\xffb"} {
			caption, err := virtualCaption(nil, textcell.CaptionStyle{}, ui.Rect{Width: 32, Height: 14}, textcell.Run{Text: text, Color: color})
			Expect(err).To(MatchError(ContainSubstring("single-line UTF-8")))
			Expect(paint(caption)).To(BeEmpty())
		}
	})

	ginkgo.It("returns full-text and ellipsis measurement errors without a paintable caption", func() {
		failure := errors.New("test font measurement failed")
		bounds := ui.Rect{Width: 32, Height: 14}
		run := textcell.Run{Text: "abcdefgh", Font: "registered-body", FontSize: fontSize, Color: color}
		for _, candidate := range []string{run.Text, "abcd…"} {
			measure := func(text, font string, size float32) (ui.Size, error) {
				if text == candidate {
					return ui.Size{}, failure
				}
				return metrics(text, font, size)
			}
			caption, err := virtualCaption(measure, textcell.CaptionStyle{}, bounds, run)
			Expect(errors.Is(err, failure)).To(BeTrue(), "failed measurement for %q", candidate)
			Expect(paint(caption)).To(BeEmpty())
		}
	})
})
