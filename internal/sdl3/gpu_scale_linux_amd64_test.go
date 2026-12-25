package sdl3

import (
	"image"
	"math"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("GPU paint scaling", func() {
	DescribeTable("converts a copy without changing the original commands or clip",
		func(x, y float32, wantClip ui.Rect, wantOrigin ui.Point, wantSize float32) {
			scale, err := newGPUPaintScale(ui.Size{Width: 100, Height: 80}, image.Pt(int(100*x), int(80*y)))
			Expect(err).NotTo(HaveOccurred())
			clip := ui.Rect{X: 1.25, Y: 2.25, Width: 3.25, Height: 2.5}
			originalClip := clip
			rect := ui.Rect{X: 0.75, Y: -2.25, Width: 10.5, Height: 6.25}
			commands := []ui.PaintCommand{
				{Type: ui.PaintRoundedRect, Rect: rect, RoundedRect: ui.RoundedRect{Radius: 2}, Clip: &clip},
				{Type: ui.PaintText, Rect: ui.Rect{X: 1.25, Y: -1.25}, FontSize: 13, Text: "Weld", FontPath: "regular", Clip: &clip},
			}
			original := append([]ui.PaintCommand(nil), commands...)
			got, err := scale.commands(commands)
			Expect(err).NotTo(HaveOccurred())
			Expect(got[0].Rect).To(Equal(ui.Rect{X: rect.X * x, Y: rect.Y * y, Width: rect.Width * x, Height: rect.Height * y}))
			Expect(got[0].RoundedRect.Radius).To(Equal(float32(2) * min(x, y)))
			Expect(got[1].Rect).To(Equal(ui.Rect{X: wantOrigin.X, Y: wantOrigin.Y}))
			Expect(got[1].FontSize).To(Equal(wantSize))
			Expect(got[1].Text).To(Equal(commands[1].Text))
			Expect(got[1].FontPath).To(Equal(commands[1].FontPath))
			for _, c := range got {
				Expect(c.Clip).NotTo(BeIdenticalTo(&clip))
				Expect(c.Clip).To(HaveValue(Equal(wantClip)))
			}
			Expect(commands).To(Equal(original))
			Expect(clip).To(Equal(originalClip))
		},
		Entry("1×", float32(1), float32(1), ui.Rect{X: 1, Y: 2, Width: 4, Height: 3}, ui.Point{X: 1, Y: -1}, float32(13)),
		Entry("1.25×", float32(1.25), float32(1.25), ui.Rect{X: 1, Y: 2, Width: 5, Height: 4}, ui.Point{X: 2, Y: -2}, float32(16.25)),
		Entry("1.5×", float32(1.5), float32(1.5), ui.Rect{X: 1, Y: 3, Width: 6, Height: 5}, ui.Point{X: 2, Y: -2}, float32(19.5)),
		Entry("2× with half-pixel ties", float32(2), float32(2), ui.Rect{X: 2, Y: 4, Width: 7, Height: 6}, ui.Point{X: 3, Y: -3}, float32(26)),
		Entry("independent axes", float32(2), float32(1.25), ui.Rect{X: 2, Y: 2, Width: 7, Height: 4}, ui.Point{X: 3, Y: -2}, float32(16.25)),
	)

	DescribeTable("prepares sized text and rounded geometry at a fractional drawable extent",
		func(extent image.Point, wantKeys [2]uint16, wantRadius float32, wantLogical ui.Size) {
			scale, err := newGPUPaintScale(ui.Size{Width: 100, Height: 80}, extent)
			Expect(err).NotTo(HaveOccurred())
			ink := ui.Color{A: 255}
			commands := []ui.PaintCommand{
				{Type: ui.PaintText, Text: "Ag", FontSize: 17.625, Color: ink},
				{Type: ui.PaintRoundedRect, Rect: ui.Rect{X: 10, Width: 120, Height: 118}, RoundedRect: ui.RoundedRect{Radius: 60}, Color: ink},
				{Type: ui.PaintText, Text: string(icons.IconSearch), FontPath: icons.FontIdentifier, FontSize: 21.375, Color: ink},
			}
			draws, err := prepareGPUPaint(commands, uint32(extent.X), uint32(extent.Y), &scale)
			Expect(err).NotTo(HaveOccurred())
			Expect(draws).To(HaveLen(3))
			Expect(draws[0].font).To(Equal(gpuFontKey{face: gpuAtlasRegular, size64: wantKeys[0]}))
			Expect(draws[1].rect.uniform.shape[0]).To(Equal(wantRadius))
			Expect(draws[1].rect.scissor.X + draws[1].rect.scissor.W).To(Equal(int32(extent.X)))
			Expect(draws[1].rect.scissor.H).To(Equal(int32(extent.Y)))
			Expect(draws[2].font).To(Equal(gpuFontKey{face: gpuAtlasIcons, size64: wantKeys[1]}))
			Expect(scale.toLogicalSize(ui.Size{Width: 30, Height: 15})).To(Equal(wantLogical))
		},
		Entry("1.25×", image.Pt(125, 100), [2]uint16{1410, 1710}, float32(73.75), ui.Size{Width: 24, Height: 12}),
		Entry("1.5×", image.Pt(150, 120), [2]uint16{1692, 2052}, float32(88.5), ui.Size{Width: 20, Height: 10}),
		Entry("1.25× X and 1.5× Y", image.Pt(125, 120), [2]uint16{1692, 2052}, float32(75), ui.Size{Width: 24, Height: 10}),
	)

	DescribeTable("rejects invalid conversions including commands hidden by clipping",
		func(command ui.PaintCommand, diagnostic string) {
			scale, err := newGPUPaintScale(ui.Size{Width: 20, Height: 20}, image.Pt(40, 40))
			Expect(err).NotTo(HaveOccurred())
			got, err := scale.commands([]ui.PaintCommand{{Type: ui.PaintRect}, command})
			Expect(got).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring("command 1: " + diagnostic)))
		},
		Entry("unsupported type", ui.PaintCommand{Type: ui.PaintGradient}, "unsupported paint type"),
		Entry("scaled overflow", ui.PaintCommand{Rect: ui.Rect{Width: math.MaxFloat32}}, "rectangle bounds"),
		Entry("non-finite origin", ui.PaintCommand{Rect: ui.Rect{X: float32(math.NaN())}}, "rectangle bounds"),
		Entry("invalid rounded radius", ui.PaintCommand{Type: ui.PaintRoundedRect, RoundedRect: ui.RoundedRect{Radius: 65}}, "ui: rounded rectangle radius"),
		Entry("non-finite clip", ui.PaintCommand{Clip: new(ui.Rect{Height: float32(math.Inf(1))})}, "non-finite clip"),
		Entry("out-of-range text origin", ui.PaintCommand{Type: ui.PaintText, Rect: ui.Rect{X: math.MaxInt32}, Clip: new(ui.Rect{}), FontSize: 10}, "scaled text origin"),
		Entry("missing font size", ui.PaintCommand{Type: ui.PaintText}, "font size"),
		Entry("font size overflow", ui.PaintCommand{Type: ui.PaintText, FontSize: math.MaxFloat32}, "font size"),
	)

	It("rejects pixel integers that the renderer's float32 fields would silently change", func() {
		scale, err := newGPUPaintScale(ui.Size{Width: 1 << 24, Height: 10}, image.Pt(1<<25+2, 20))
		Expect(err).NotTo(HaveOccurred())
		_, err = scale.commands([]ui.PaintCommand{{Type: ui.PaintText, Rect: ui.Rect{X: 1 << 23}, FontSize: 10}})
		Expect(err).To(MatchError(ContainSubstring("scaled text origin")))
		_, err = scale.commands([]ui.PaintCommand{{Clip: new(ui.Rect{X: 1 << 23, Width: 4, Height: 1})}})
		Expect(err).To(MatchError(ContainSubstring("pixel clip cannot be represented exactly")))
	})

	It("rejects invalid viewports and preserves an empty clip as an explicit clip", func() {
		_, err := newGPUPaintScale(ui.Size{Width: float32(math.Inf(1)), Height: 10}, image.Pt(20, 20))
		Expect(err).To(MatchError(ContainSubstring("logical viewport")))
		_, err = newGPUPaintScale(ui.Size{Width: 10, Height: 10}, image.Pt(20, 0))
		Expect(err).To(MatchError(ContainSubstring("physical viewport")))
		scale, err := newGPUPaintScale(ui.Size{Width: 10, Height: 10}, image.Pt(20, 20))
		Expect(err).NotTo(HaveOccurred())
		got, err := scale.commands([]ui.PaintCommand{{Clip: new(ui.Rect{X: -9, Width: 1, Height: 1})}})
		Expect(err).NotTo(HaveOccurred())
		Expect(got[0].Clip).To(HaveValue(Equal(ui.Rect{})))
	})
})
