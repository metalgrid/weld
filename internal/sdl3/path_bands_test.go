package sdl3

import (
	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Path edge bands", func() {
	It("charges arc samples that round to the same point", func() {
		ctx := ui.NewPaintContext(ui.Point{})
		var path ui.Path
		for range 2 {
			path.Arc(ui.Point{X: 1, Y: 1}, 1e-20, 0, 6.283185307)
		}
		Expect(ctx.DrawPath(&path, ui.Stroke{Width: 2e6, Color: ui.Color{A: 255}})).To(Succeed())
		var frame pathFrame
		_, err := frame.prepare(ctx.Commands()[0], 64, 64, 1, 1)
		Expect(err).To(MatchError(ContainSubstring("flattened point limit")))
		frame = pathFrame{flattened: 1<<20 - 100}
		ctx = ui.NewPaintContext(ui.Point{})
		Expect(ctx.DrawArc(ui.Point{X: 1, Y: 1}, 1e-20, 0, 6.283185307, ui.Stroke{Width: 2e6, Color: ui.Color{A: 255}})).To(Succeed())
		_, err = frame.prepare(ctx.Commands()[0], 64, 64, 1, 1)
		Expect(err).To(MatchError(ContainSubstring("frame flattening")))
	})
	It("strokes a cubic with a cusp at one third", func() {
		ctx := ui.NewPaintContext(ui.Point{X: 20, Y: 20})
		var path ui.Path
		path.MoveTo(ui.Point{X: 1, Y: -1})
		path.CubicTo(ui.Point{X: -1, Y: 2}, ui.Point{Y: -4}, ui.Point{X: 4, Y: 8})
		Expect(ctx.DrawPath(&path, ui.Stroke{Width: 2, Color: ui.Color{A: 255}})).To(Succeed())
		var frame pathFrame
		draw, err := frame.prepare(ctx.Commands()[0], 64, 64, 1, 1)
		Expect(err).NotTo(HaveOccurred())
		Expect(draw).NotTo(BeNil())
		counts := make([]byte, 64)
		draw.coverage(0, 20, counts, nil)
		Expect(counts[20]).To(Equal(byte(64)))
	})
	It("keeps a small child translation under large miter padding", func() {
		ctx := ui.NewPaintContext(ui.Point{X: 20, Y: 20})
		Expect(ctx.DrawPolyline([]ui.Point{{}, {X: 8}, {X: 8, Y: 8}}, ui.Stroke{Width: 2, MiterLimit: 1 << 30, Color: ui.Color{A: 255}})).To(Succeed())
		var f pathFrame
		draw, err := f.prepare(ctx.Commands()[0], 64, 64, 1, 1)
		Expect(err).NotTo(HaveOccurred())
		Expect(draw).NotTo(BeNil())
		counts := make([]byte, 64)
		draw.coverage(0, 20, counts, nil)
		Expect(counts[23]).To(Equal(byte(64)))
	})
	It("limits flattening across paths even when narrow strokes disappear", func() {
		ctx := ui.NewPaintContext(ui.Point{})
		var p ui.Path
		p.MoveTo(ui.Point{X: 10, Y: 10})
		for range 2047 {
			p.CubicTo(ui.Point{X: 11, Y: 11}, ui.Point{X: 9, Y: 11}, ui.Point{X: 10, Y: 10})
		}
		Expect(ctx.DrawPath(&p, ui.Stroke{Width: 1e-30, Color: ui.Color{A: 255}})).To(Succeed())
		cmd := ctx.Commands()[0]
		var f pathFrame
		var err error
		for range 40 {
			if _, err = f.prepare(cmd, 64, 64, 1, 1); err != nil {
				break
			}
		}
		Expect(err).To(MatchError(ContainSubstring("flatten")))
	})
	It("does not resurrect disjoint geometry and clip in the same pixel", func() {
		ctx := ui.NewPaintContext(ui.Point{})
		ctx.SetClip(ui.Rect{X: 0.5, Width: 0.5, Height: 1})
		Expect(ctx.FillCircle(ui.Point{X: .25, Y: .25}, .125, ui.Fill{Color: ui.Color{A: 255}})).To(Succeed())
		var frame pathFrame
		draw, err := frame.prepare(ctx.Commands()[0], 10, 10, 1, 1)
		Expect(err).NotTo(HaveOccurred())
		Expect(draw).To(BeNil())
	})
	It("charges the entire scissor even when most bands are empty", func() {
		frame := pathFrame{work: maxPathWork - 1000}
		_, err := frame.bin(sdl.Rect{W: 4096, H: 4096}, [][4]float32{{0, 0, 1, 1}, {4095, 4095, 4096, 4096}})
		Expect(err).To(HaveOccurred())
	})
	It("does not give a closed circle polygonal miter corners", func() {
		ctx := ui.NewPaintContext(ui.Point{})
		Expect(ctx.DrawCircle(ui.Point{X: 16, Y: 16}, .01, ui.Stroke{Width: 20, Color: ui.Color{A: 255}})).To(Succeed())
		var frame pathFrame
		draw, err := frame.prepare(ctx.Commands()[0], 32, 32, 1, 1)
		Expect(err).NotTo(HaveOccurred())
		counts := make([]byte, 32)
		draw.coverage(0, 20, counts, nil)
		Expect(counts[25]).To(BeNumerically("<", 30))
	})
	It("keeps winding contributions from edges outside the horizontal clip", func() {
		var frame pathFrame
		draw, err := frame.bin(sdl.Rect{X: 3, Y: 7, W: 4, H: 13}, [][4]float32{{0, 20, 0, 0}, {10, 0, 10, 20}})
		Expect(err).NotTo(HaveOccurred())
		Expect(draw).NotTo(BeNil())
		Expect(frame.data).To(HaveLen(6))
		Expect(frame.data[0]).To(Equal([4]float32{2, 2, 3, 7}))
		Expect(frame.data[1]).To(Equal([4]float32{4, 2, 3, 7}))
	})
	It("counts subpixel coverage only once for overlapping contours", func() {
		var f pathFrame
		edges := [][4]float32{{0.25, 8, 0.25, 0}, {2.5, 0, 2.5, 8}, {1.25, 8, 1.25, 0}, {3.5, 0, 3.5, 8}}
		d, err := f.bin(sdl.Rect{W: 4, H: 8}, edges)
		Expect(err).NotTo(HaveOccurred())
		counts := make([]byte, 4)
		d.coverage(0, 0, counts, nil)
		Expect(counts).To(Equal([]byte{48, 64, 64, 32}))
		d.evenOdd = true
		d.coverage(0, 0, counts, nil)
		Expect(counts).To(Equal([]byte{48, 16, 32, 32}))
	})
	It("rejects excessive edge duplication before allocating edge records", func() {
		var frame pathFrame
		edges := make([][4]float32, 1025)
		for i := range edges {
			edges[i] = [4]float32{0, 0, 3, 8192}
		}
		_, err := frame.bin(sdl.Rect{W: 10, H: 8192}, edges)
		Expect(err).To(HaveOccurred())
		Expect(frame.data).To(BeEmpty())
	})
})
