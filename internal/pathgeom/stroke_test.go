package pathgeom

import (
	"errors"
	"math"
	"slices"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestStroke(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Stroke expansion")
}

type contours [][]Point

func (c *contours) expand(s Stroke, points []Point, closed bool, tolerance float64) {
	Expect(s.Expand(points, closed, tolerance, func(p []Point) error {
		*c = append(*c, slices.Clone(p))
		return nil
	})).To(Succeed())
	for _, p := range *c {
		Expect(len(p)).To(BeNumerically(">=", 3))
		Expect(p[0]).NotTo(Equal(p[len(p)-1]))
		var twiceArea float64
		for i, a := range p {
			b := p[(i+1)%len(p)]
			twiceArea += a.X*b.Y - a.Y*b.X
		}
		Expect(twiceArea).To(BeNumerically(">", 0), "each primitive must wind in the same direction")
	}
}

func (c contours) winding(p Point) int {
	var winding int
	for _, contour := range c {
		for i, a := range contour {
			b := contour[(i+1)%len(contour)]
			side := (b.X-a.X)*(p.Y-a.Y) - (b.Y-a.Y)*(p.X-a.X)
			if a.Y <= p.Y && b.Y > p.Y && side > 0 {
				winding++
			}
			if a.Y > p.Y && b.Y <= p.Y && side < 0 {
				winding--
			}
		}
	}
	return winding
}

func (c *contours) strokeCurve(curve *Curve, s Stroke, closed bool) {
	emit := func(p []Point) error {
		*c = append(*c, slices.Clone(p))
		return nil
	}
	Expect(curve.Stroke(s, closed, emit)).To(Succeed())
}

var _ = Describe("Curve stroke tangents", func() {
	It("places a wide arc's butt caps on the exact endpoint normals", func() {
		curve := Curve{Radius: 50, Tolerance: 1. / 128}
		Expect(curve.Arc(Point{100, 100}, 1, 0, .2)).To(Succeed())
		var c contours
		c.strokeCurve(&curve, Stroke{Width: 100}, false)
		Expect(c.winding(Point{149.0625, 101.0625})).To(BeNumerically(">", 0))
		Expect(c.winding(Point{149.0625, 99.9375})).To(BeZero())
		Expect(c.winding(Point{52, 99})).To(BeNumerically(">", 0))
		Expect(c.winding(Point{52, 101})).To(BeZero())
	})

	It("refines the wide outline of a tiny circle without miter spikes", func() {
		curve := Curve{Radius: 10, Tolerance: .01}
		Expect(curve.Arc(Point{}, .01, 0, float64(float32(2*math.Pi)))).To(Succeed())
		var c contours
		c.strokeCurve(&curve, Stroke{Width: 20}, true)
		for _, polygon := range c {
			for _, p := range polygon {
				Expect(math.Hypot(p.X, p.Y)).To(BeNumerically("<=", 10.01+1e-12))
			}
		}
		for i := range 256 {
			sin, cos := math.Sincos(2 * math.Pi * (float64(i) + .5) / 256)
			Expect(c.winding(Point{9.999 * cos, 9.999 * sin})).To(BeNumerically(">", 0))
		}
	})

	It("uses the limiting Bézier tangents, even when endpoint controls coincide", func() {
		curve := Curve{Radius: 2, Tolerance: .05}
		Expect(curve.Add(Point{})).To(Succeed())
		Expect(curve.Cubic(Point{}, Point{}, Point{0, 1}, Point{1, 1}, 0)).To(Succeed())
		var c contours
		c.strokeCurve(&curve, Stroke{Width: 4}, false)
		Expect(c.winding(Point{-1.8, .01})).To(BeNumerically(">", 0))
		Expect(c.winding(Point{-1.8, -.01})).To(BeZero())
		Expect(c.winding(Point{.99, 2.8})).To(BeNumerically(">", 0))
		Expect(c.winding(Point{1.01, 2.8})).To(BeZero())
	})

	It("joins a Bézier to a line using the actual endpoint tangent", func() {
		curve := Curve{Radius: 1, Tolerance: .05}
		Expect(curve.Add(Point{})).To(Succeed())
		Expect(curve.Cubic(Point{}, Point{0, 1}, Point{0, 1}, Point{1, 1}, 0)).To(Succeed())
		Expect(curve.Add(Point{1, 5})).To(Succeed())
		var miter, bevel contours
		miter.strokeCurve(&curve, Stroke{Width: 2, Join: joinMiter}, false)
		bevel.strokeCurve(&curve, Stroke{Width: 2, Join: joinBevel}, false)
		Expect(miter.winding(Point{1.95, .05})).To(BeNumerically(">", 0))
		Expect(bevel.winding(Point{1.95, .05})).To(BeZero())
	})

	It("resets the contour without refunding the shared point budget", func() {
		curve := Curve{Radius: 10, Tolerance: .01}
		Expect(curve.Arc(Point{}, .01, 0, float64(float32(2*math.Pi)))).To(Succeed())
		flat := curve.Used()
		var c contours
		style := Stroke{Width: 20}
		c.strokeCurve(&curve, style, true)
		refined := curve.Used()
		Expect(refined).To(Equal(flat))
		Expect(refined).To(BeNumerically(">", 4))
		c.strokeCurve(&curve, style, true)
		Expect(curve.Used()).To(Equal(refined))
		curve.Reset()
		Expect(curve.Points).To(BeEmpty())
		Expect(curve.Used()).To(Equal(refined))
		Expect(curve.Add(Point{42, 42})).To(Succeed())
		Expect(curve.Add(Point{42, 42})).To(Succeed())
		Expect(curve.Add(Point{45, 42})).To(Succeed())
		var line contours
		line.strokeCurve(&curve, style, false)
		Expect(line).To(HaveLen(1))
		Expect(line.winding(Point{43, 42})).To(BeNumerically(">", 0))
		Expect(curve.Used()).To(Equal(refined + 3))
		for i := range maxCurvePoints - curve.Used() {
			Expect(curve.Add(Point{float64(i), 0})).To(Succeed())
		}
		curve.Reset()
		Expect(curve.Add(Point{})).To(MatchError(ContainSubstring("flattened point limit")))
	})

	It("snaps only exact float32 full turns to their starting point", func() {
		full := float64(float32(2 * math.Pi))
		for _, sign := range []float64{-1, 1} {
			for _, sweep := range []float64{float64(float32(6.283185)), 2 * math.Pi, full} {
				curve := Curve{Tolerance: .01}
				Expect(curve.Arc(Point{}, 1, 0, sign*sweep)).To(Succeed())
				Expect(curve.Points[0] == curve.Points[len(curve.Points)-1]).To(Equal(sweep == full))
			}
		}
	})
})

var _ = Describe("Stroke.Expand", func() {
	DescribeTable("extends open endpoints according to the cap",
		func(cap uint8, axial, diagonal bool) {
			var c contours
			c.expand(Stroke{Width: 2, Cap: cap}, []Point{{0, 0}, {8, 0}}, false, .01)
			Expect(c.winding(Point{4, .9})).To(BeNumerically(">", 0))
			Expect(c.winding(Point{4, 1.1})).To(BeZero())
			for _, x := range []float64{-.8, 8.8} {
				Expect(c.winding(Point{x, .1}) > 0).To(Equal(axial))
				Expect(c.winding(Point{x, .8}) > 0).To(Equal(diagonal))
			}
		},
		Entry("butt", uint8(0), false, false),
		Entry("round", uint8(1), true, false),
		Entry("square", uint8(2), true, true),
	)

	DescribeTable("fills the exterior corner in either traversal direction",
		func(join uint8, limit float64, nearRoundArc, nearMiterTip bool) {
			for _, points := range [][]Point{
				{{0, 0}, {10, 0}, {10, 10}},
				{{10, 10}, {10, 0}, {0, 0}},
			} {
				var c contours
				c.expand(Stroke{Width: 2, Join: join, MiterLimit: limit}, points, false, .01)
				Expect(c.winding(Point{10.3, -.3})).To(BeNumerically(">", 0))
				Expect(c.winding(Point{10.65, -.65}) > 0).To(Equal(nearRoundArc))
				Expect(c.winding(Point{10.8, -.8}) > 0).To(Equal(nearMiterTip))
			}
		},
		Entry("miter", uint8(0), 2., true, true),
		Entry("default miter limit", uint8(0), 0., true, true),
		Entry("over-limit miter falls back to bevel", uint8(0), 1.4, false, false),
		Entry("round", uint8(1), 0., true, false),
		Entry("bevel", uint8(2), 0., false, false),
	)

	It("closes the seam with a join, not caps, and preserves the hole", func() {
		var c contours
		c.expand(Stroke{Width: 2, Cap: 2, Join: 2}, []Point{{0, 0}, {8, 0}, {8, 8}, {0, 8}}, true, .01)
		Expect(c.winding(Point{-.3, -.3})).To(BeNumerically(">", 0))
		Expect(c.winding(Point{-.8, -.8})).To(BeZero())
		Expect(c.winding(Point{.5, 4})).To(BeNumerically(">", 0))
		Expect(c.winding(Point{4, 4})).To(BeZero())
	})

	DescribeTable("does not cancel retraced segments and handles an exact reversal",
		func(join uint8, round bool) {
			var c contours
			c.expand(Stroke{Width: 2, Join: join}, []Point{{0, 0}, {0, 0}, {8, 0}, {8, 0}, {0, 0}}, false, .01)
			Expect(c.winding(Point{4, .5})).To(Equal(2))
			Expect(c.winding(Point{8.8, .1}) > 0).To(Equal(round))
			Expect(c.winding(Point{-.2, .1})).To(BeZero())
		},
		Entry("miter", uint8(0), false),
		Entry("round", uint8(1), true),
		Entry("bevel", uint8(2), false),
	)

	It("does not extend an almost-reversed miter past its limit", func() {
		var c contours
		c.expand(Stroke{Width: 2, MiterLimit: 4}, []Point{{0, 0}, {8, 0}, {0, .001}}, false, .01)
		Expect(c.winding(Point{4, .5})).To(Equal(2))
		for _, contour := range c {
			for _, p := range contour {
				Expect(p.X).To(BeNumerically("<", 8.001))
			}
		}
	})

	It("rounds both reversals of a closed two-point subpath", func() {
		var c contours
		c.expand(Stroke{Width: 2, Join: 1}, []Point{{0, 0}, {0, 0}, {8, 0}}, true, .01)
		Expect(c.winding(Point{-.8, .1})).To(BeNumerically(">", 0))
		Expect(c.winding(Point{8.8, .1})).To(BeNumerically(">", 0))
	})

	DescribeTable("handles a collapsed subpath using only an open cap",
		func(closed bool, cap uint8, axial, diagonal bool) {
			var c contours
			c.expand(Stroke{Width: 2, Cap: cap}, []Point{{3, 5}, {3, 5}}, closed, .01)
			Expect(c.winding(Point{3.8, 5.1}) > 0).To(Equal(axial))
			Expect(c.winding(Point{3.8, 5.8}) > 0).To(Equal(diagonal))
		},
		Entry("open butt", false, uint8(0), false, false),
		Entry("open round", false, uint8(1), true, false),
		Entry("open square", false, uint8(2), true, true),
		Entry("closed round", true, uint8(1), false, false),
	)

	It("keeps round chords within tolerance until the subdivision bound", func() {
		var c, tiny contours
		c.expand(Stroke{Width: 20, Cap: 1}, []Point{{0, 0}}, false, .02)
		Expect(c).To(HaveLen(1))
		for i, a := range c[0] {
			b := c[0][(i+1)%len(c[0])]
			sagitta := 10 - math.Hypot((a.X+b.X)/2, (a.Y+b.Y)/2)
			Expect(sagitta).To(BeNumerically("<=", .02))
		}

		tiny.expand(Stroke{Width: 20, Cap: 1}, []Point{{0, 0}}, false, math.SmallestNonzeroFloat64)
		Expect(tiny).To(HaveLen(1))
		Expect(len(tiny[0])).To(BeNumerically(">", len(c[0])))
		Expect(len(tiny[0])).To(BeNumerically("<=", 256))
	})

	It("returns the emit error without calling emit again", func() {
		stop := errors.New("stop")
		calls := 0
		err := (Stroke{Width: 2, Cap: 1, Join: 1}).Expand(
			[]Point{{0, 0}, {8, 0}, {8, 8}}, false, .01, func([]Point) error {
				calls++
				return stop
			})
		Expect(err).To(MatchError(stop))
		Expect(calls).To(Equal(1))
	})

	It("does not emit for empty paths or zero-width strokes", func() {
		var c contours
		c.expand(Stroke{Width: 2, Cap: 1}, nil, false, .01)
		c.expand(Stroke{Cap: 1}, []Point{{0, 0}, {8, 0}}, false, .01)
		Expect(c).To(BeEmpty())
	})

	It("rejects non-finite geometry and invalid style values", func() {
		emit := func([]Point) error {
			Fail("invalid input must not emit a contour")
			return nil
		}
		Expect((Stroke{Width: -2}).Expand([]Point{{0, 0}}, false, .01, emit)).To(MatchError(ContainSubstring("width")))
		Expect((Stroke{Width: 2}).Expand([]Point{{0, math.NaN()}}, false, .01, emit)).To(MatchError(ContainSubstring("point")))
		Expect((Stroke{Width: 2}).Expand([]Point{{0, 0}}, false, 0, emit)).To(MatchError(ContainSubstring("tolerance")))
		Expect((Stroke{Width: 2, Cap: 3}).Expand([]Point{{0, 0}}, false, .01, emit)).To(MatchError(ContainSubstring("cap")))
		Expect((Stroke{Width: 2, Join: 3}).Expand([]Point{{0, 0}}, false, .01, emit)).To(MatchError(ContainSubstring("join")))
		Expect((Stroke{Width: 2, MiterLimit: -1}).Expand([]Point{{0, 0}}, false, .01, emit)).To(MatchError(ContainSubstring("miter limit")))
		Expect((Stroke{Width: 2}).Expand([]Point{{0, 0}}, false, .01, nil)).To(MatchError(ContainSubstring("emit callback")))
	})
})
