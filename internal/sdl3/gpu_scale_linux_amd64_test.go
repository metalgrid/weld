package sdl3

import (
	"image"
	"math"
	"slices"

	"github.com/metalgrid/weld/internal/icons"
	"github.com/metalgrid/weld/internal/paintclip"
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
			got := slices.Clone(commands)
			for i := range got {
				Expect(scale.command(&got[i])).To(Succeed())
			}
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

	DescribeTable("prepares large logical text at its physical font size",
		func(logicalSize float32, extent image.Point, wantPixels uint16) {
			scale, err := newGPUPaintScale(ui.Size{Width: 100, Height: 80}, extent)
			Expect(err).NotTo(HaveOccurred())
			commands := []ui.PaintCommand{{
				Type: ui.PaintText, Text: "12:34", FontPath: GoMonoFontIdentifier,
				FontSize: logicalSize, Color: ui.Color{A: 255},
			}}
			draws, err := prepareGPUPaint(commands, uint32(extent.X), uint32(extent.Y), &scale)
			Expect(err).NotTo(HaveOccurred())
			Expect(draws).To(HaveLen(1))
			Expect(draws[0].font).To(Equal(gpuFontKey{face: GoMonoFontIdentifier, size64: wantPixels * 64}))
			Expect(commands[0].FontSize).To(Equal(logicalSize))
		},
		Entry("100 at 1.5×", float32(100), image.Pt(150, 120), uint16(150)),
		Entry("100 at 2×", float32(100), image.Pt(200, 160), uint16(200)),
		Entry("100 at 4×", float32(100), image.Pt(400, 320), uint16(400)),
		Entry("128 at 4× reaches 512 physical pixels", float32(128), image.Pt(400, 320), uint16(512)),
	)

	It("rejects scaled sizes above the ceiling before float32 rounding", func() {
		scale, err := newGPUPaintScale(ui.Size{Width: 100, Height: 80}, image.Pt(300, 240))
		Expect(err).NotTo(HaveOccurred())
		size := float32(512.0 / 3)
		Expect(float64(size) * 3).To(BeNumerically(">", 512))
		Expect(scale.fontPixels(size)).Error().To(MatchError(ContainSubstring("want 6–512 px")))
	})
	It("rejects a valid logical size whose scaled size exceeds the physical limit", func() {
		scale, err := newGPUPaintScale(ui.Size{Width: 100, Height: 80}, image.Pt(400, 320))
		Expect(err).NotTo(HaveOccurred())
		draws, err := prepareGPUPaint([]ui.PaintCommand{{
			Type: ui.PaintText, Text: "12:34", FontSize: math.Nextafter32(128, 129), Color: ui.Color{A: 255},
		}}, 400, 320, &scale)
		Expect(draws).To(BeNil())
		Expect(err).To(MatchError(ContainSubstring("want 6–512 px")))
	})

	It("scales shadow geometry by axis but preserves the logical layer count and circular radius", func() {
		scale, err := newGPUPaintScale(ui.Size{Width: 200, Height: 200}, image.Pt(400, 250))
		Expect(err).NotTo(HaveOccurred())
		clip := ui.Rect{X: 20, Y: 20, Width: 2, Height: 2}
		rect := ui.Rect{X: 10, Y: 10, Width: 130, Height: 150}
		draws, err := prepareGPUPaint([]ui.PaintCommand{
			{Type: ui.PaintShadow, Rect: rect, Clip: &clip, Color: ui.Color{A: 127},
				Shadow: ui.Shadow{Offset: ui.Point{X: 2, Y: -3}, Blur: 1.5, Spread: 4, Radius: 63}},
			{Type: ui.PaintGradient, Rect: rect, RoundedRect: ui.RoundedRect{Radius: 63}},
		}, 400, 250, &scale)
		Expect(err).NotTo(HaveOccurred())
		Expect(draws).To(HaveLen(4))
		Expect(draws[0].rect.uniform.bounds).To(Equal(gpuRectBounds{13, 1.875, 295, 203.125}))
		Expect(draws[0].rect.scissor.W).To(Equal(int32(282)))
		Expect(draws[2].rect.uniform.bounds).To(Equal(gpuRectBounds{16, 3.75, 292, 201.25}))
		for _, draw := range draws[:3] {
			Expect(draw.rect.uniform.shape[0]).To(Equal(float32(80)))
			Expect(draw.rect.uniform.rgba[3]).To(Equal(float32(42.0 / 255)))
		}
		Expect(draws[3].rect.uniform.shape[0]).To(Equal(float32(78.75)))
		Expect(clip).To(Equal(ui.Rect{X: 20, Y: 20, Width: 2, Height: 2}))
	})

	It("scales a sealed shadow clip once and discards fully outside shadow layers", func() {
		scale, err := newGPUPaintScale(ui.Size{Width: 100, Height: 80}, image.Pt(200, 100))
		Expect(err).NotTo(HaveOccurred())
		viewport := ui.NewPaintContext(ui.Point{X: 10, Y: 8})
		viewport.SetClip(ui.Rect{Width: 10, Height: 12})
		paintclip.Seal(viewport)
		shadow := ui.PaintCommand{
			Type: ui.PaintShadow, Rect: ui.Rect{X: 8, Y: 2, Width: 6, Height: 6},
			Shadow: ui.Shadow{Blur: 2}, Color: ui.Color{A: 255},
		}
		viewport.Add(shadow)
		shadow.Rect.X = 20
		viewport.Add(shadow)

		draws, err := prepareGPUPaint(viewport.Commands(), 200, 100, &scale)
		Expect(err).NotTo(HaveOccurred())
		Expect(draws).To(HaveLen(3))
		Expect(draws[0].rect.scissor.X).To(Equal(int32(32)))
		for _, draw := range draws {
			Expect(draw.index).To(BeZero())
			Expect(draw.rect.scissor.X + draw.rect.scissor.W).To(Equal(int32(40)))
		}
	})

	DescribeTable("rejects invalid conversions including commands hidden by clipping",
		func(command ui.PaintCommand, diagnostic string) {
			scale, err := newGPUPaintScale(ui.Size{Width: 20, Height: 20}, image.Pt(40, 40))
			Expect(err).NotTo(HaveOccurred())
			got, err := prepareGPUPaint([]ui.PaintCommand{{Type: ui.PaintRect}, command}, 40, 40, &scale)
			Expect(got).To(BeNil())
			Expect(err).To(MatchError(ContainSubstring("command 1: " + diagnostic)))
		},
		Entry("unsupported type", ui.PaintCommand{Type: ui.PaintNineTile}, "unsupported paint type"),
		Entry("hidden invalid gradient direction", ui.PaintCommand{Type: ui.PaintGradient, Gradient: ui.Gradient{Direction: 9}, Clip: new(ui.Rect{})}, "ui: unknown gradient direction"),
		Entry("hidden invalid gradient radius before scaling or clamping", ui.PaintCommand{Type: ui.PaintGradient, RoundedRect: ui.RoundedRect{Radius: 65}, Clip: new(ui.Rect{})}, "ui: rounded rectangle radius"),
		Entry("hidden invalid shadow blur", ui.PaintCommand{Type: ui.PaintShadow, Rect: ui.Rect{X: 100, Y: 100, Width: 12, Height: 12}, Shadow: ui.Shadow{Blur: 65}, Clip: new(ui.Rect{})}, "ui: shadow blur"),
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
		err = scale.command(new(ui.PaintCommand{Type: ui.PaintText, Rect: ui.Rect{X: 1 << 23}, FontSize: 10}))
		Expect(err).To(MatchError(ContainSubstring("scaled text origin")))
		err = scale.command(new(ui.PaintCommand{Clip: new(ui.Rect{X: 1 << 23, Width: 4, Height: 1})}))
		Expect(err).To(MatchError(ContainSubstring("pixel clip cannot be represented exactly")))
	})

	It("rejects invalid viewports and preserves an empty clip as an explicit clip", func() {
		_, err := newGPUPaintScale(ui.Size{Width: float32(math.Inf(1)), Height: 10}, image.Pt(20, 20))
		Expect(err).To(MatchError(ContainSubstring("logical viewport")))
		_, err = newGPUPaintScale(ui.Size{Width: 10, Height: 10}, image.Pt(20, 0))
		Expect(err).To(MatchError(ContainSubstring("physical viewport")))
		scale, err := newGPUPaintScale(ui.Size{Width: 10, Height: 10}, image.Pt(20, 20))
		Expect(err).NotTo(HaveOccurred())
		command := ui.PaintCommand{Clip: new(ui.Rect{X: -9, Width: 1, Height: 1})}
		Expect(scale.command(&command)).To(Succeed())
		Expect(command.Clip).To(HaveValue(Equal(ui.Rect{})))
	})
})
