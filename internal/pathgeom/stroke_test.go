package pathgeom

import (
	"errors"
	"math"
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
		*c = append(*c, p)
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
