package ui

import (
	"errors"
	"fmt"
	"math"

	"github.com/metalgrid/weld/internal/pathdata"
)

const (
	maxPathVerbs = 4096
	fullTurn     = float32(2 * math.Pi)
)

// Path builds reusable geometry in local logical coordinates. Its zero value
// is ready to use. DrawPath and FillPath validate and snapshot its geometry.
type Path struct {
	verbs   []pathdata.Verb
	tooLong bool
}

// MoveTo begins a contour at p without drawing a segment.
func (p *Path) MoveTo(point Point) {
	p.appendVerb(pathdata.Verb{Kind: pathdata.MoveTo, P1: pathdata.Point(point)})
}

// LineTo adds a line from the current point to point.
func (p *Path) LineTo(point Point) {
	p.appendVerb(pathdata.Verb{Kind: pathdata.LineTo, P1: pathdata.Point(point)})
}

// QuadTo adds a quadratic Bézier segment to end.
func (p *Path) QuadTo(control, end Point) {
	p.appendVerb(pathdata.Verb{Kind: pathdata.QuadTo, P1: pathdata.Point(control), P2: pathdata.Point(end)})
}

// CubicTo adds a cubic Bézier segment to end.
func (p *Path) CubicTo(c1, c2, end Point) {
	p.appendVerb(pathdata.Verb{Kind: pathdata.CubicTo, P1: pathdata.Point(c1), P2: pathdata.Point(c2), P3: pathdata.Point(end)})
}

// Arc adds a circular arc with angles in clockwise radians from +X. It begins
// a contour at the arc start or connects the current point to that start.
func (p *Path) Arc(center Point, radius, start, sweep float32) {
	p.appendVerb(pathdata.Verb{Kind: pathdata.Arc, P1: pathdata.Point(center), Radius: radius, Start: start, Sweep: sweep})
}

// Close closes and ends the current contour.
func (p *Path) Close() {
	p.appendVerb(pathdata.Verb{Kind: pathdata.Close})
}

func (p *Path) appendVerb(verb pathdata.Verb) {
	if p == nil {
		return
	}
	if len(p.verbs) == maxPathVerbs {
		p.tooLong = true
		return
	}
	if len(p.verbs) == cap(p.verbs) {
		grown := make([]pathdata.Verb, len(p.verbs), min(maxPathVerbs, max(8, 2*cap(p.verbs))))
		copy(grown, p.verbs)
		p.verbs = grown
	}
	p.verbs = append(p.verbs, verb)
}

func (p *Path) geometryBounds() (pathBounds, error) {
	var bounds pathBounds
	if p == nil {
		return bounds, errors.New("ui: missing path")
	}
	if p.tooLong {
		return bounds, fmt.Errorf("ui: path exceeds the %d-verb limit", maxPathVerbs)
	}
	for i, verb := range p.verbs {
		if err := bounds.add(verb); err != nil {
			return pathBounds{}, fmt.Errorf("ui: path verb %d: %w", i+1, err)
		}
	}
	if !bounds.drawable {
		return pathBounds{}, errors.New("ui: path has no drawable segments")
	}
	bounds.finishOpenContour()
	return bounds, nil
}
