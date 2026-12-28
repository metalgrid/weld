package ui

import (
	"math"

	"github.com/metalgrid/weld/internal/pathdata"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Path painting", func() {
	It("keeps local verbs and style separate from translated bounds and clipping", func() {
		root := NewPaintContext(Point{X: 10, Y: 20})
		root.SetClip(Rect{Width: 30, Height: 20})
		ctx := root.Child(Point{X: 3, Y: 4})
		ctx.SetClip(Rect{X: 2, Y: 2, Width: 50, Height: 50})
		color := Color{R: 10, A: 255}
		var path Path
		path.MoveTo(Point{X: 1, Y: 2})
		path.LineTo(Point{X: 8, Y: 1})
		path.QuadTo(Point{X: 12, Y: 0}, Point{X: 14, Y: 4})
		path.CubicTo(Point{X: 18, Y: 2}, Point{X: 20, Y: 6}, Point{X: 16, Y: 8})
		path.Close()
		Expect(ctx.FillPath(&path, Fill{Color: color, Rule: FillEvenOdd})).To(Succeed())
		path.MoveTo(Point{X: -50})
		path.LineTo(Point{Y: 10})
		Expect(ctx.DrawPath(&path, Stroke{Color: color, Width: 2, Cap: CapSquare})).To(Succeed())
		// Check that the retained snapshot does not share the builder's storage.
		path.verbs[1].P1 = pathdata.Point{}

		commands := ctx.Commands()
		Expect(commands).To(HaveLen(2))
		cmd := commands[0]
		Expect(PaintPath).To(Equal(PaintImage + 1))
		Expect(cmd.Type).To(Equal(PaintPath))
		Expect(cmd.Color).To(Equal(color))
		Expect(cmd.Rect).To(Equal(Rect{X: 14, Y: 24, Width: 19, Height: 8}))
		Expect(cmd.Clip).To(Equal(&Rect{X: 15, Y: 26, Width: 25, Height: 14}))
		data := pathdata.Resolve(cmd.Path)
		Expect(data).NotTo(BeNil())
		Expect(data.Bounds).To(Equal(pathdata.Rect{X: 1, Width: 19, Height: 8}))
		Expect(data.Style).To(Equal(pathdata.Style{FillRule: pathdata.FillEvenOdd}))
		Expect(data.Verbs).To(Equal([]pathdata.Verb{
			{Kind: pathdata.MoveTo, P1: pathdata.Point{X: 1, Y: 2}},
			{Kind: pathdata.LineTo, P1: pathdata.Point{X: 8, Y: 1}},
			{Kind: pathdata.QuadTo, P1: pathdata.Point{X: 12}, P2: pathdata.Point{X: 14, Y: 4}},
			{Kind: pathdata.CubicTo, P1: pathdata.Point{X: 18, Y: 2}, P2: pathdata.Point{X: 20, Y: 6}, P3: pathdata.Point{X: 16, Y: 8}},
			{Kind: pathdata.Close},
		}))
		stroke := pathdata.Resolve(commands[1].Path)
		Expect(stroke.Verbs).To(HaveLen(7))
		Expect(stroke.Style).To(Equal(pathdata.Style{Stroke: true, Width: 2, Cap: pathdata.CapSquare, MiterLimit: 4}))
		Expect(stroke.Bounds).To(Equal(pathdata.Rect{X: -54, Y: -4, Width: 78, Height: 18}))
		Expect(pathdata.Resolve((*PathDraw)(nil))).To(BeNil())
		Expect(pathdata.Resolve(&PathDraw{})).To(BeNil())
	})

	It("records open lines and arcs and closed circles via the same path commands", func() {
		ctx := NewPaintContext(Point{})
		stroke := Stroke{Width: 2, Cap: CapRound, Join: JoinBevel}
		pts := []Point{{}, {X: 6, Y: 8}, {X: 2, Y: 4}}
		Expect(ctx.DrawLine(pts[0], pts[1], stroke)).To(Succeed())
		Expect(ctx.DrawPolyline(pts, stroke)).To(Succeed())
		Expect(ctx.DrawCircle(Point{X: 10, Y: 20}, 3, stroke)).To(Succeed())
		Expect(ctx.FillCircle(Point{X: 10, Y: 20}, 3, Fill{})).To(Succeed())
		Expect(ctx.DrawArc(Point{}, 8, 0, -math.Pi/2, stroke)).To(Succeed())
		pts[1] = Point{X: 999}
		cmds := ctx.Commands()
		Expect(cmds).To(HaveLen(5))
		for _, cmd := range cmds {
			Expect(cmd.Type).To(Equal(PaintPath))
		}
		Expect(cmds[0].Rect).To(Equal(Rect{X: -1, Y: -1, Width: 8, Height: 10}))
		polyline := pathdata.Resolve(cmds[1].Path)
		Expect(polyline.Verbs).To(HaveLen(3))
		Expect(polyline.Verbs[1].P1).To(Equal(pathdata.Point{X: 6, Y: 8}))
		for _, cmd := range cmds[2:4] {
			Expect(pathdata.Resolve(cmd.Path).Verbs).To(Equal([]pathdata.Verb{
				{Kind: pathdata.Arc, P1: pathdata.Point{X: 10, Y: 20}, Radius: 3, Sweep: 2 * math.Pi},
				{Kind: pathdata.Close},
			}))
		}
		Expect(cmds[2].Rect).To(Equal(Rect{X: 6, Y: 16, Width: 8, Height: 8}))
		Expect(cmds[3].Rect).To(Equal(Rect{X: 7, Y: 17, Width: 6, Height: 6}))
		arc := pathdata.Resolve(cmds[4].Path)
		Expect(arc.Verbs).To(Equal([]pathdata.Verb{{Kind: pathdata.Arc, Radius: 8, Sweep: -math.Pi / 2}}))
		Expect(arc.Bounds.X).To(BeNumerically("~", -1, 0.00001))
		Expect(arc.Bounds.Y).To(Equal(float32(-9)))
		Expect(arc.Bounds.Height).To(Equal(float32(10)))
	})

	It("reserves for rotated square caps and rejects stroke bounds beyond float32", func() {
		ctx := NewPaintContext(Point{})
		stroke := Stroke{Width: 2, Cap: CapSquare}
		Expect(ctx.DrawLine(Point{}, Point{X: 4, Y: 4}, stroke)).To(Succeed())
		bounds := ctx.Commands()[0].Rect
		Expect(bounds.X).To(BeNumerically("<=", -math.Sqrt2))
		Expect(bounds.Y).To(BeNumerically("<=", -math.Sqrt2))
		Expect(bounds.X + bounds.Width).To(BeNumerically(">=", 4+math.Sqrt2))
		Expect(bounds.Y + bounds.Height).To(BeNumerically(">=", 4+math.Sqrt2))
		Expect(ctx.DrawLine(Point{X: math.MaxFloat32}, Point{X: math.MaxFloat32, Y: 5}, stroke)).To(MatchError(ContainSubstring("bounds")))
		Expect(ctx.FillCircle(Point{Y: math.MaxFloat32}, 1, Fill{})).To(MatchError(ContainSubstring("bounds")))
		Expect(ctx.Commands()).To(HaveLen(1))
	})

	It("allows exactly 4096 verbs and rejects all further growth", func() {
		var path Path
		path.MoveTo(Point{})
		for i := range 4095 {
			path.LineTo(Point{X: float32(i)})
		}
		ctx := NewPaintContext(Point{})
		stroke := Stroke{Width: 1}
		Expect(ctx.DrawPath(&path, stroke)).To(Succeed())
		for range 8192 {
			path.LineTo(Point{})
		}
		Expect(path.verbs).To(HaveLen(4096))
		Expect(cap(path.verbs)).To(BeNumerically("<=", 4096))
		Expect(ctx.DrawPath(&path, stroke)).To(MatchError(ContainSubstring("4096")))
		Expect(ctx.DrawPolyline(make([]Point, 4097), stroke)).To(MatchError(ContainSubstring("4096")))
		Expect(ctx.Commands()).To(HaveLen(1))
		Expect(pathdata.Resolve(ctx.Commands()[0].Path).Verbs).To(HaveLen(4096))
	})

	It("rejects invalid geometry and styles without adding paint", func() {
		ctx := NewPaintContext(Point{})
		stroke := Stroke{Width: 1}
		p, q := Point{}, Point{X: 3, Y: 4}
		nan, inf := float32(math.NaN()), float32(math.Inf(1))
		valid := &Path{}
		valid.MoveTo(p)
		valid.LineTo(q)
		Expect(ctx.DrawPath(nil, stroke)).To(MatchError(ContainSubstring("path")))
		Expect(ctx.FillPath(&Path{}, Fill{})).To(MatchError(ContainSubstring("drawable")))
		Expect(ctx.DrawPolyline([]Point{p}, stroke)).To(MatchError(ContainSubstring("two points")))
		Expect(ctx.DrawLine(p, Point{X: nan}, stroke)).To(MatchError(ContainSubstring("finite")))
		Expect(ctx.DrawCircle(p, 0, stroke)).To(MatchError(ContainSubstring("radius")))
		Expect(ctx.FillCircle(p, inf, Fill{})).To(MatchError(ContainSubstring("radius")))
		Expect(ctx.DrawArc(p, 3, inf, 1, stroke)).To(MatchError(ContainSubstring("start")))
		for _, sweep := range []float32{0, 7, -7, nan} {
			Expect(ctx.DrawArc(p, 3, 0, sweep, stroke)).To(MatchError(ContainSubstring("sweep")))
		}
		for _, invalid := range []Stroke{{Width: 0}, {Width: inf}, {Width: 1, Cap: 99}, {Width: 1, Join: 99}, {Width: 1, MiterLimit: 0.5}} {
			Expect(ctx.DrawLine(p, q, invalid)).NotTo(Succeed())
		}
		Expect(ctx.FillPath(valid, Fill{Rule: 99})).To(MatchError(ContainSubstring("fill rule")))
		for _, build := range []func(*Path){
			func(path *Path) { path.LineTo(q) },
			func(path *Path) { path.Close() },
			func(path *Path) { path.MoveTo(p); path.QuadTo(Point{Y: nan}, q) },
			func(path *Path) { path.MoveTo(p); path.CubicTo(q, Point{X: inf}, p) },
		} {
			var path Path
			build(&path)
			Expect(ctx.DrawPath(&path, stroke)).NotTo(Succeed())
		}
		Expect(ctx.DrawLine(Point{X: -math.MaxFloat32}, Point{X: math.MaxFloat32}, stroke)).To(MatchError(ContainSubstring("bounds")))
		far := NewPaintContext(Point{X: math.MaxFloat32})
		Expect(far.DrawCircle(q, 4, stroke)).To(MatchError(ContainSubstring("bounds")))
		Expect(ctx.Commands()).To(BeEmpty())
		Expect(far.Commands()).To(BeEmpty())
	})
})
