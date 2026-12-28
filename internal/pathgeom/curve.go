package pathgeom

import (
	"errors"
	"math"
)

const maxCurvePoints = 32768

// Curve flattens logical segments to a physical error tolerance supplied by
// the caller. All subpaths share one point budget, even after a flush.
type Curve struct {
	Points            []Point
	Tolerance, Radius float64
	tangents          []edgeTangents
	used              int
}

// Begin starts another path. Do not retain large buffers after a complex draw.
func (c *Curve) Begin(tolerance, radius float64) {
	if cap(c.Points) > 2048 {
		c.Points = nil
	}
	if cap(c.tangents) > 2048 {
		c.tangents = nil
	}
	c.Reset()
	c.Tolerance, c.Radius, c.used = tolerance, radius, 0
}

func (c *Curve) Reset() {
	c.Points = c.Points[:0]
	c.tangents = c.tangents[:0]
}

func (c *Curve) Used() int { return c.used }

func (c *Curve) Add(p Point) error { return c.add(p, edgeTangents{}) }

func (c *Curve) add(p Point, edge edgeTangents) error {
	// Coincident samples still cost subdivision work.
	if c.used >= maxCurvePoints {
		return errors.New("path: flattened point limit exceeded")
	}
	c.used++
	if len(c.Points) > 0 && c.Points[len(c.Points)-1] == p {
		return nil
	}
	c.Points = append(c.Points, p)
	if c.Radius > 0 {
		c.tangents = append(c.tangents, edge)
	}
	return nil
}

// Only the first segment of a curve can join a preceding verb. The
// remaining subdivision vertices use the curve's own outline tangents.
func (c *Curve) emitter() func(Point, edgeTangents) error {
	first := len(c.Points)
	return func(p Point, e edgeTangents) error {
		e.smooth = len(c.Points) > first
		return c.add(p, e)
	}
}

func (c *Curve) Stroke(s Stroke, closed bool, emit func([]Point) error) error {
	if err := s.validate(c.Tolerance, emit); err != nil {
		return err
	}
	return s.expand(c.Points, c.tangents, closed, c.Tolerance, emit)
}

func halfway(a, b Point) Point { return Point{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2} }

// Test against the finite segment so collinear control points that turn
// back outside the chord still cause subdivision.
func nearSegment(p, a, b Point, tolerance float64) bool {
	dx, dy := b.X-a.X, b.Y-a.Y
	t := 0.0
	if length := dx*dx + dy*dy; length > 0 {
		t = min(1, max(0, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/length))
	}
	return math.Hypot(p.X-a.X-t*dx, p.Y-a.Y-t*dy) <= tolerance
}

// Cubic appends flattened points after a, the current contour endpoint.
func (c *Curve) Cubic(a, b, d, e Point, depth int) error {
	segment := cubicSegment{a, b, d, e}
	if c.Radius > 0 {
		if t := segment.cusp(); t > 0 {
			interpolate := func(a, b Point) Point { return a.add(b.sub(a).scale(t)) }
			ab, bd, de := interpolate(a, b), interpolate(b, d), interpolate(d, e)
			l, r := interpolate(ab, bd), interpolate(bd, de)
			p := interpolate(l, r)
			// At the stationary point both adjacent controls coincide with p.
			left, right := cubicSegment{a, ab, p, p}, cubicSegment{p, p, de, e}
			if err := left.flatten(c.Tolerance, c.Radius, depth, c.emitter()); err != nil {
				return err
			}
			return right.flatten(c.Tolerance, c.Radius, depth, c.emitter())
		}
	}
	return segment.flatten(c.Tolerance, c.Radius, depth, c.emitter())
}

type cubicSegment struct{ a, b, d, e Point }

// cusp finds a common root of both derivative components. Taking the
// cross product with the quadratic coefficient removes the squared term.
// Collinear reversals already share a cross-section in stroke expansion.
func (s cubicSegment) cusp() float64 {
	u, v, w := s.b.sub(s.a), s.d.sub(s.b), s.e.sub(s.d)
	a, b := u.sub(v.scale(2)).add(w), v.sub(u).scale(2)
	denom := a.cross(b)
	if denom == 0 {
		return 0
	}
	t := -a.cross(u) / denom
	if !(t > 0 && t < 1) {
		return 0
	}
	residual := a.scale(t * t).add(b.scale(t)).add(u)
	scale := func(p Point) float64 { return max(math.Abs(p.X), math.Abs(p.Y)) }
	if scale(residual) > 1e-14*max(scale(u), scale(b)*t, scale(a)*t*t) {
		return 0
	}
	return t
}

func (s cubicSegment) tangents() edgeTangents {
	var edge edgeTangents
	// At a stationary endpoint the first nonzero difference gives the
	// limiting tangent, even if more than one control equals the endpoint.
	for _, p := range [...]Point{s.b, s.d, s.e} {
		if p != s.a {
			edge.start = p.sub(s.a).unit()
			break
		}
	}
	for _, p := range [...]Point{s.d, s.b, s.a} {
		if p != s.e {
			edge.end = s.e.sub(p).unit()
			break
		}
	}
	return edge
}

func (s cubicSegment) split() (cubicSegment, cubicSegment) {
	ab, bd, de := halfway(s.a, s.b), halfway(s.b, s.d), halfway(s.d, s.e)
	left, right := halfway(ab, bd), halfway(bd, de)
	middle := halfway(left, right)
	return cubicSegment{s.a, ab, left, middle}, cubicSegment{middle, right, de, s.e}
}

func (s cubicSegment) flatten(tolerance, radius float64, depth int, emit func(Point, edgeTangents) error) error {
	var edge edgeTangents
	if radius > 0 {
		edge = s.tangents()
	}
	return s.flattenBetween(tolerance, radius, depth, edge, emit)
}

func (s cubicSegment) flattenBetween(tolerance, radius float64, depth int, edge edgeTangents, emit func(Point, edgeTangents) error) error {
	if radius == 0 && nearSegment(s.b, s.a, s.e, tolerance) && nearSegment(s.d, s.a, s.e, tolerance) {
		return emit(s.e, edge)
	}
	left, right := s.split()
	if radius > 0 && nearSegment(s.b, s.a, s.e, tolerance/2) && nearSegment(s.d, s.a, s.e, tolerance/2) &&
		s.offsetFlat(left, right, edge, tolerance, radius) {
		return emit(s.e, edge)
	}
	if depth >= 20 {
		return errors.New("path: curve subdivision limit exceeded")
	}
	var le, re edgeTangents
	if radius > 0 {
		le.start, re.end = edge.start, edge.end
		// Use one tangent on both sides of a regular split. At a stationary
		// point use the respective one-sided limits instead.
		if d := right.b.sub(left.d); d != (Point{}) {
			le.end = d.unit()
			re.start = le.end
		} else {
			le.end, re.start = left.tangents().end, right.tangents().start
		}
	}
	if err := left.flattenBetween(tolerance, radius, depth+1, le, emit); err != nil {
		return err
	}
	return right.flattenBetween(tolerance, radius, depth+1, re, emit)
}

func (s cubicSegment) offsetFlat(left, right cubicSegment, edge edgeTangents, tolerance, radius float64) bool {
	if edge.start == (Point{}) {
		return true
	}
	// The derivative is a convex combination of the control edges. Bound
	// their directions so a small centerline feature cannot hide a large
	// change in stroke normals. Collinear reversals use the same normals.
	maxCross := math.Sin(chordStep(tolerance/2, radius) / 2)
	for _, d := range [...]Point{s.d.sub(s.b), s.e.sub(s.d)} {
		if d == (Point{}) {
			continue
		}
		u := d.unit()
		cross := math.Abs(edge.start.cross(u))
		if cross > maxCross || (cross != 0 && edge.start.dot(u) <= 0) {
			return false
		}
	}
	if edge.start.cross(edge.end) == 0 && edge.start.dot(edge.end) < 0 {
		return true
	}
	// Normal rotation and centerline motion can cancel on the inside of a
	// bend. Check both offset outlines, not just the centerline and angle.
	ll, _ := left.split()
	rl, _ := right.split()
	for _, sample := range [...]cubicSegment{ll, left, rl} {
		p, direction := sample.e, sample.tangents().end
		for _, r := range [...]float64{-radius, radius} {
			if !nearSegment(p.add(direction.left().scale(r)), s.a.add(edge.start.left().scale(r)),
				s.e.add(edge.end.left().scale(r)), tolerance) {
				return false
			}
		}
	}
	return true
}

func (c *Curve) Arc(center Point, radius, start, sweep float64) error {
	full := math.Abs(sweep) == float64(float32(2*math.Pi))
	if full {
		sweep = math.Copysign(2*math.Pi, sweep)
	}
	arc := arcSegment{center, radius, start, sweep, full}
	if err := c.Add(arc.point(start)); err != nil {
		return err
	}
	return arc.flatten(c.Tolerance, c.Radius, c.emitter())
}

type arcSegment struct {
	center               Point
	radius, start, sweep float64
	full                 bool
}

func (arc arcSegment) point(angle float64) Point {
	sin, cos := math.Sincos(angle)
	return arc.center.add(Point{cos, sin}.scale(arc.radius))
}

func (arc arcSegment) flatten(tolerance, radius float64, emit func(Point, edgeTangents) error) error {
	// The outside outline, not the centerline, determines the chord error.
	step := chordStep(tolerance, arc.radius+radius)
	segments := math.Ceil(math.Abs(arc.sweep) / step)
	if !(segments >= 1 && segments <= maxCurvePoints) {
		return errors.New("path: arc subdivision limit exceeded")
	}
	sign := math.Copysign(1, arc.sweep)
	var previous Point
	for i := range int(segments) + 1 {
		angle := arc.start + arc.sweep*float64(i)/segments
		if i == int(segments) && arc.full {
			angle = arc.start
		}
		sin, cos := math.Sincos(angle)
		normal := Point{cos, sin}
		direction := normal.left().scale(sign)
		if err := emit(arc.center.add(normal.scale(arc.radius)), edgeTangents{start: previous, end: direction}); err != nil {
			return err
		}
		previous = direction
	}
	return nil
}
