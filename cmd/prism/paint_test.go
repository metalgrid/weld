package main

import (
	"errors"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Prism label painting", func() {
	DescribeTable("preserves text commands and their logical window geometry", func(a align, font string, width float32, want []ui.PaintCommand) {
		root := ui.NewPaintContext(ui.Point{})
		root.SetClip(ui.Rect{X: 3.125, Y: 9.5, Width: 65, Height: 12})
		ctx := root.Child(ui.Point{X: .375, Y: .625})
		p := painter{ctx: ctx, measured: make(map[textKey]ui.Size)}
		var fullCalls int
		p.layout.Measure = func(text, fontID string, size float32) (ui.Size, error) {
			Expect(fontID).To(Equal(font))
			Expect(size).To(Equal(float32(17)))
			if text == "é猫🙂Z" {
				fullCalls++
			}
			return ui.Size{Width: float32(10 * utf8.RuneCountInString(text)), Height: 11}, nil
		}
		bounds := rect(2.375, 3.75, width, 28.5)
		color := ui.Color{R: 32, G: 65, A: 255}
		p.label(bounds, "é猫🙂Z", font, 17, color, a)
		Expect(p.err).NotTo(HaveOccurred())
		Expect(fullCalls).To(Equal(1))
		Expect(ctx.Commands()).To(Equal(want))
	},
		Entry("for a left-aligned custom font run", left, icons.FontIdentifier, float32(46.75), []ui.PaintCommand{{
			Type: ui.PaintText, Rect: ui.Rect{X: 2.375, Y: 13.625, Width: 40, Height: 11},
			Text: "é猫🙂Z", Color: ui.Color{R: 32, G: 65, A: 255}, FontPath: icons.FontIdentifier, FontSize: 17,
			Clip: new(ui.Rect{X: 3.125, Y: 9.5, Width: 46, Height: 12}),
		}}),
		Entry("for a centered ellipsized run", center, "", float32(35.75), []ui.PaintCommand{{
			Type: ui.PaintText, Rect: ui.Rect{X: 5.375, Y: 13.625, Width: 30, Height: 11},
			Text: "é猫…", Color: ui.Color{R: 32, G: 65, A: 255}, FontSize: 17,
			Clip: new(ui.Rect{X: 3.125, Y: 9.5, Width: 35, Height: 12}),
		}}),
		Entry("for a right-aligned ellipsized run", right, "", float32(35.75), []ui.PaintCommand{{
			Type: ui.PaintText, Rect: ui.Rect{X: 8.375, Y: 13.625, Width: 30, Height: 11},
			Text: "é猫…", Color: ui.Color{R: 32, G: 65, A: 255}, FontSize: 17,
			Clip: new(ui.Rect{X: 3.125, Y: 9.5, Width: 35, Height: 12}),
		}}),
		Entry("when no ellipsis fits", center, "", float32(9.75), []ui.PaintCommand(nil)),
		Entry("when a custom font is too wide", center, icons.FontIdentifier, float32(35.75), []ui.PaintCommand(nil)),
	)

	It("keeps the first measurement error and caches only successful runs", func() {
		first, next := errors.New("test: first measure failure"), errors.New("test: next measure failure")
		ctx := ui.NewPaintContext(ui.Point{})
		p := painter{ctx: ctx, measured: make(map[textKey]ui.Size)}
		var calls int
		p.layout.Measure = func(string, string, float32) (ui.Size, error) {
			calls++
			switch calls {
			case 1:
				return ui.Size{}, first
			case 2:
				return ui.Size{}, next
			default:
				return ui.Size{Width: 10, Height: 11}, nil
			}
		}
		for range 4 {
			p.label(rect(0, 0, 20, 20), "猫", "", 17, ui.Color{A: 255}, center)
		}
		Expect(p.err).To(MatchError(first))
		Expect(calls).To(Equal(3))
		want := ui.PaintCommand{Type: ui.PaintText, Rect: ui.Rect{X: 5, Y: 5, Width: 10, Height: 11},
			Text: "猫", Color: ui.Color{A: 255}, FontSize: 17, Clip: new(ui.Rect{Width: 20, Height: 20})}
		Expect(ctx.Commands()).To(Equal([]ui.PaintCommand{want, want}))
	})
})
