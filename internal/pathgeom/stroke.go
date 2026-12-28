// Package pathgeom expands paths in logical coordinates, independent of rendering and transforms.
package pathgeom

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// Point is a point in logical coordinates.
type Point struct{ X, Y float64 }

const (
	capButt uint8 = iota
	capRound
	capSquare
)

const (
	joinMiter uint8 = iota
	joinRound
	joinBevel
)

const (
	defaultMiterLimit = 4
	maxArcSegments    = 256
)

// Stroke describes the width, open caps, and joins of a flattened path.
type Stroke struct {
	Width      float64 // Full width in logical coordinates. Zero emits nothing.
	MiterLimit float64 // Maximum ratio of miter length to half-width. Zero defaults to 4.
	Cap        uint8   // 0: butt, 1: round, 2: square.
	Join       uint8   // 0: miter, 1: round, 2: bevel.
}

// Expand emits implicitly closed contours with positive signed area for nonzero
// filling. Contours can overlap. The slice is valid only during emit. A closed
// path joins its last point to its first; consecutive duplicate points are ignored.
// An open path collapsed to one point gets a disk for a round cap, an axis-aligned
// square for a square cap, and no contour for a butt cap. A collapsed closed path
// emits nothing.
//
// Tolerance is the positive chord error in logical coordinates, relaxed if
// necessary to stay within 256 chords per arc. The first emit error is returned
// unchanged. On any error, the caller should discard previously emitted contours.
func (s Stroke) Expand(points []Point, closed bool, tolerance float64, emit func([]Point) error) error {
	if err := s.validate(tolerance, emit); err != nil {
		return err
	}
	return s.expand(points, nil, closed, tolerance, emit)
}

// edgeTangents describes the edge ending at the corresponding point. Zero
// tangents use the straight chord; smooth means the edge continues a curve.
type edgeTangents struct {
	start, end Point
	smooth     bool
}

func (s Stroke) expand(points []Point, tangents []edgeTangents, closed bool, tolerance float64, emit func([]Point) error) error {
	radius := s.Width / 2
	if len(points) == 0 || radius == 0 {
		return nil
	}
	if s.MiterLimit == 0 {
		s.MiterLimit = defaultMiterLimit
	}
	x := strokeExpansion{Stroke: s, radius: radius, emit: emit, scratch: new([4]Point)}
	if s.Cap == capRound || s.Join == joinRound {
		x.arcStep = chordStep(tolerance, radius)
	}

	first := points[0]
	if !first.finite() {
		return errors.New("pathgeom: point 0 is not finite")
	}
	previous := first
	var firstDirection, incoming Point
	end := len(points)
	if closed {
		end++
	}
	for i := 1; i < end; i++ {
		next := points[i%len(points)]
		if !next.finite() {
			return fmt.Errorf("pathgeom: point %d is not finite", i)
		}
		if next == previous {
			continue
		}
		delta := next.sub(previous)
		if !delta.finite() {
			return fmt.Errorf("pathgeom: segment ending at point %d overflows", i)
		}
		var edge edgeTangents
		if i < len(tangents) {
			edge = tangents[i]
		}
		if edge.start == (Point{}) {
			edge.start = delta.unit()
			edge.end = edge.start
		}
		if err := x.sweep(previous, next, edge); err != nil {
			return err
		}
		if incoming == (Point{}) {
			firstDirection = edge.start
		} else if !edge.smooth {
			if err := x.join(previous, incoming, edge.start); err != nil {
				return err
			}
		}
		previous, incoming = next, edge.end
	}

	if incoming == (Point{}) {
		if closed {
			return nil
		}
		return x.collapsed(first)
	}
	if closed {
		return x.join(first, incoming, firstDirection)
	}
	if err := x.cap(first, firstDirection.scale(-1)); err != nil {
		return err
	}
	return x.cap(previous, incoming)
}

func (s Stroke) validate(tolerance float64, emit func([]Point) error) error {
	var errs []error
	if !(s.Width >= 0 && s.Width <= math.MaxFloat64) {
		errs = append(errs, errors.New("pathgeom: width must be finite and nonnegative"))
	}
	if !(s.MiterLimit >= 0 && s.MiterLimit <= math.MaxFloat64) {
		errs = append(errs, errors.New("pathgeom: miter limit must be finite and nonnegative"))
	}
	if s.Cap > capSquare {
		errs = append(errs, fmt.Errorf("pathgeom: unknown cap %d", s.Cap))
	}
	if s.Join > joinBevel {
		errs = append(errs, fmt.Errorf("pathgeom: unknown join %d", s.Join))
	}
	if !(tolerance > 0 && tolerance <= math.MaxFloat64) {
		errs = append(errs, errors.New("pathgeom: tolerance must be finite and positive"))
	}
	if emit == nil {
		errs = append(errs, errors.New("pathgeom: emit callback is required"))
	}
	return errors.Join(errs...)
}

type strokeExpansion struct {
	scratch *[4]Point
	Stroke
	radius, arcStep float64
	emit            func([]Point) error
}

func (x strokeExpansion) strip(a, b, direction Point) error {
	normal := direction.left().scale(x.radius)
	return x.polygon(a.sub(normal), b.sub(normal), b.add(normal), a.add(normal))
}

func (x strokeExpansion) sweep(a, b Point, edge edgeTangents) error {
	n0, n1 := edge.start.left(), edge.end.left()
	u, v := n0.scale(x.radius), n1.scale(x.radius)
	cross := n0.cross(n1)
	if cross == 0 && n0.dot(n1) < 0 {
		// A collinear reversal changes the tangent's sign but not the
		// cross-section. Pair offsets on the same side of the line.
		v = v.scale(-1)
	}
	if cross != 0 {
		// A stroke wider than its bend can cross on the inside. Emit the
		// two lobes separately so both have positive winding.
		d := b.sub(a)
		t, q := d.cross(n1)/cross, d.cross(n0)/cross
		if math.Abs(t) <= x.radius && math.Abs(q) <= x.radius {
			p := a.add(n0.scale(t))
			if err := x.polygon(a.sub(u), b.sub(v), p); err != nil {
				return err
			}
			return x.polygon(a.add(u), b.add(v), p)
		}
	}
	return x.polygon(a.sub(u), b.sub(v), b.add(v), a.add(u))
}

func (x strokeExpansion) join(p, incoming, outgoing Point) error {
	cross := incoming.cross(outgoing)
	dot := incoming.dot(outgoing)
	start, end := incoming.left().scale(-x.radius), outgoing.left().scale(-x.radius)
	if cross == 0 {
		if dot < 0 && x.Join == joinRound {
			return x.arc(p, start, start.scale(-1), math.Pi)
		}
		return nil
	}
	if cross < 0 {
		// Swap the left offsets to keep the exterior wedge counterclockwise.
		start, end = end.scale(-1), start.scale(-1)
		cross = -cross
	}
	switch x.Join {
	case joinRound:
		return x.arc(p, start, end, math.Atan2(cross, dot))
	case joinMiter:
		// The tip is on the tangent at the start of the outer arc. Its
		// tangent distance is r*tan(turn/2); the alternate formula avoids
		// subtracting nearly equal numbers near a reversal.
		var tangent float64
		if dot < 0 {
			tangent = (1 - dot) / cross
		} else {
			tangent = cross / (1 + dot)
		}
		if math.Hypot(1, tangent) <= x.MiterLimit {
			tip := p.add(start.add(start.left().scale(tangent)))
			return x.polygon(p, p.add(start), tip, p.add(end))
		}
	}
	return x.polygon(p, p.add(start), p.add(end))
}

func (x strokeExpansion) cap(p, outward Point) error {
	switch x.Cap {
	case capRound:
		normal := outward.left().scale(x.radius)
		return x.arc(p, normal.scale(-1), normal, math.Pi)
	case capSquare:
		return x.strip(p, p.add(outward.scale(x.radius)), outward)
	default:
		return nil
	}
}

func (x strokeExpansion) collapsed(p Point) error {
	axis := Point{1, 0}
	offset := axis.scale(x.radius)
	switch x.Cap {
	case capRound:
		return x.arc(p, offset, offset, 2*math.Pi)
	case capSquare:
		return x.strip(p.sub(offset), p.add(offset), axis)
	default:
		return nil
	}
}

func chordStep(tolerance, radius float64) float64 {
	// Chord error is 2r*sin²(step/4). A quarter turn is the largest
	// allowed step so semicircles and circles can't collapse to lines.
	return min(math.Pi/2, 4*math.Asin(math.Sqrt(min(1, (tolerance/radius)/2))))
}

func (x strokeExpansion) arc(center, start, end Point, sweep float64) error {
	// Clamp before converting to int; arcStep may have rounded down to zero.
	n := int(min(maxArcSegments, max(1, math.Ceil(sweep/x.arcStep))))
	full := sweep == 2*math.Pi
	vertices := make([]Point, 0, n+2)
	if !full {
		vertices = append(vertices, center)
	}
	vertices = append(vertices, center.add(start))
	for i := 1; i < n; i++ {
		sin, cos := math.Sincos(sweep * float64(i) / float64(n))
		vertices = append(vertices, center.add(start.scale(cos).add(start.left().scale(sin))))
	}
	if !full {
		// Use the original offset so the arc meets the segment exactly.
		vertices = append(vertices, center.add(end))
	}
	return x.emitPolygon(vertices)
}

func (x strokeExpansion) polygon(vertices ...Point) error {
	return x.emitPolygon(append(x.scratch[:0], vertices...))
}

func (x strokeExpansion) emitPolygon(vertices []Point) error {
	// Rounding an offset at a large translation can collapse coincident
	// vertices or even flip a thin wedge. Check the actual emitted polygon.
	vertices = slices.Compact(vertices)
	if len(vertices) > 1 && vertices[0] == vertices[len(vertices)-1] {
		vertices = vertices[:len(vertices)-1]
	}
	origin := vertices[0]
	var width, height float64
	for _, v := range vertices {
		d := v.sub(origin)
		if !d.finite() {
			return errors.New("pathgeom: stroke contour overflows")
		}
		width = max(width, math.Abs(d.X))
		height = max(height, math.Abs(d.Y))
	}
	if len(vertices) < 3 || width == 0 || height == 0 {
		return nil
	}
	var previous Point
	var area float64
	for _, v := range vertices[1:] {
		d := v.sub(origin)
		next := Point{d.X / width, d.Y / height}
		area += previous.cross(next)
		previous = next
	}
	if area == 0 {
		return nil
	}
	if area < 0 {
		slices.Reverse(vertices)
	}
	return x.emit(vertices)
}

func (p Point) add(q Point) Point     { return Point{p.X + q.X, p.Y + q.Y} }
func (p Point) sub(q Point) Point     { return Point{p.X - q.X, p.Y - q.Y} }
func (p Point) scale(s float64) Point { return Point{p.X * s, p.Y * s} }
func (p Point) left() Point           { return Point{-p.Y, p.X} }
func (p Point) cross(q Point) float64 { return p.X*q.Y - p.Y*q.X }
func (p Point) dot(q Point) float64   { return p.X*q.X + p.Y*q.Y }
func (p Point) finite() bool {
	return math.Abs(p.X) <= math.MaxFloat64 && math.Abs(p.Y) <= math.MaxFloat64
}

func (p Point) unit() Point {
	// Scale first so both subnormal and very large segments normalize safely.
	scale := max(math.Abs(p.X), math.Abs(p.Y))
	x, y := p.X/scale, p.Y/scale
	return Point{x, y}.scale(1 / math.Hypot(x, y))
}
