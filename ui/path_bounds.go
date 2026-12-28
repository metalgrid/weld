package ui

import (
	"errors"
	"math"

	"github.com/metalgrid/weld/internal/pathdata"
)

// pathBounds tracks a conservative hull and whether the stroke can have caps
// or joins. Float64 intermediates keep large, finite operands from overflowing
// before the final rectangle is checked for representability.
type pathBounds struct {
	left, top, right, bottom float64
	drawable, open           bool
	hasCaps, hasJoins        bool
	start                    pathdata.Point
	segments                 int
	singleFullArc            bool
}

func (b *pathBounds) add(verb pathdata.Verb) error {
	switch verb.Kind {
	case pathdata.MoveTo:
		if !finitePathPoint(verb.P1) {
			return errors.New("point must be finite")
		}
		b.finishOpenContour()
		b.start, b.open = verb.P1, true
	case pathdata.Close:
		if !b.open {
			return errors.New("close requires an open contour")
		}
		b.hasJoins = b.hasJoins || (b.segments > 0 && !b.singleFullArc)
		b.open, b.segments = false, 0
	case pathdata.Arc:
		return b.addArc(verb)
	case pathdata.LineTo, pathdata.QuadTo, pathdata.CubicTo:
		if !b.open {
			return errors.New("segment requires an open contour")
		}
		points := [...]pathdata.Point{verb.P1, verb.P2, verb.P3}
		count := int(verb.Kind-pathdata.LineTo) + 1
		b.beginSegment()
		for _, point := range points[:count] {
			if !finitePathPoint(point) {
				return errors.New("point must be finite")
			}
			// Bézier segments stay inside the convex hull of their control points.
			b.include(float64(point.X), float64(point.Y))
		}
	}
	return nil
}

func (b *pathBounds) addArc(verb pathdata.Verb) error {
	if !finitePathPoint(verb.P1) {
		return errors.New("arc center must be finite")
	}
	if !finitePathValue(verb.Radius) || verb.Radius <= 0 {
		return errors.New("arc radius must be positive and finite")
	}
	if !finitePathValue(verb.Start) {
		return errors.New("arc start must be finite")
	}
	if !(verb.Sweep >= -fullTurn && verb.Sweep <= fullTurn) || verb.Sweep == 0 {
		return errors.New("arc sweep must be finite and nonzero and not exceed one turn")
	}

	x, y, radius := float64(verb.P1.X), float64(verb.P1.Y), float64(verb.Radius)
	full := verb.Sweep == fullTurn || verb.Sweep == -fullTurn
	if b.open {
		// The previous point and arc start enclose the connecting segment.
		// Reserve for its possible join even when the connector collapses.
		b.beginSegment()
		b.hasJoins = true
	} else {
		b.open, b.segments, b.singleFullArc = true, 1, full
	}
	if full {
		b.includeOffset(x, y, -radius, -radius)
		b.includeOffset(x, y, radius, radius)
		return nil
	}

	// Reduce the start before adding the sweep so even a very large start
	// angle does not swallow the sweep. Test the intervening cardinal extrema.
	sin, cos := math.Sincos(float64(verb.Start))
	b.includeOffset(x, y, radius*cos, radius*sin)
	start := math.Atan2(sin, cos)
	end := start + float64(verb.Sweep)
	sin, cos = math.Sincos(end)
	b.includeOffset(x, y, radius*cos, radius*sin)
	const quarter = math.Pi / 2
	for i, last := int(math.Ceil(min(start, end)/quarter)), int(math.Floor(max(start, end)/quarter)); i <= last; i++ {
		switch i & 3 {
		case 0:
			b.includeOffset(x, y, radius, 0)
		case 1:
			b.includeOffset(x, y, 0, radius)
		case 2:
			b.includeOffset(x, y, -radius, 0)
		case 3:
			b.includeOffset(x, y, 0, -radius)
		}
	}
	return nil
}

func (b *pathBounds) finishOpenContour() {
	b.hasCaps = b.hasCaps || b.segments > 0
	b.segments = 0
}

func (b *pathBounds) beginSegment() {
	if b.segments == 0 {
		b.include(float64(b.start.X), float64(b.start.Y))
	} else {
		b.hasJoins = true
	}
	b.segments++
	b.singleFullArc = false
}

func (b *pathBounds) include(x, y float64) {
	if !b.drawable {
		b.left, b.top, b.right, b.bottom = x, y, x, y
		b.drawable = true
		return
	}
	b.left, b.top = min(b.left, x), min(b.top, y)
	b.right, b.bottom = max(b.right, x), max(b.bottom, y)
}

func (b *pathBounds) includeOffset(x, y, dx, dy float64) {
	b.include(outwardAdd(x, dx, -1), outwardAdd(y, dy, -1))
	b.include(outwardAdd(x, dx, 1), outwardAdd(y, dy, 1))
}

func (b pathBounds) rect(style pathdata.Style) Rect {
	var outset float64
	if style.Stroke {
		extent := 1.0
		if b.hasCaps && style.Cap == pathdata.CapSquare {
			extent = math.Sqrt2 // A rotated square cap can reach a half-diagonal.
		}
		if b.hasJoins && style.Join == pathdata.JoinMiter {
			extent = max(extent, float64(style.MiterLimit))
		}
		outset = float64(style.Width) * 0.5 * extent
	}
	x, width := outwardSpan(outwardAdd(b.left, -outset, -1), outwardAdd(b.right, outset, 1))
	y, height := outwardSpan(outwardAdd(b.top, -outset, -1), outwardAdd(b.bottom, outset, 1))
	return Rect{X: x, Y: y, Width: width, Height: height}
}

// outwardAdd uses the rounding residual to retain even an offset too small
// to change a large coordinate in float64, without padding exact sums.
func outwardAdd(a, b float64, direction int) float64 {
	sum := a + b
	part := sum - a
	residual := (a - (sum - part)) + (b - part)
	if residual*float64(direction) > 0 {
		return math.Nextafter(sum, math.Inf(direction))
	}
	return sum
}

func outwardSpan(lower, upper float64) (float32, float32) {
	lo, hi := float32(lower), float32(upper)
	if float64(lo) > lower {
		lo = math.Nextafter32(lo, float32(math.Inf(-1)))
	}
	if float64(hi) < upper {
		hi = math.Nextafter32(hi, float32(math.Inf(1)))
	}
	span := hi - lo
	if lo+span < hi {
		span = math.Nextafter32(span, float32(math.Inf(1)))
	}
	return lo, span
}

func finitePathValue(value float32) bool {
	return value >= -math.MaxFloat32 && value <= math.MaxFloat32
}

func finitePathPoint(point pathdata.Point) bool {
	return finitePathValue(point.X) && finitePathValue(point.Y)
}

func (r Rect) hasFinitePathBounds() bool {
	return finitePathValue(r.X) && finitePathValue(r.Y) &&
		finitePathValue(r.Width) && finitePathValue(r.Height) &&
		finitePathValue(r.X+r.Width) && finitePathValue(r.Y+r.Height) &&
		(r.Width == 0 || r.X+r.Width > r.X) && (r.Height == 0 || r.Y+r.Height > r.Y)
}
