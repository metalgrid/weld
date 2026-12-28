package ui

import (
	"cmp"
	"errors"
	"fmt"

	"github.com/metalgrid/weld/internal/pathdata"
)

// LineCap controls the ends of an open stroked contour.
type LineCap uint8

const (
	// CapButt stops at the endpoint.
	CapButt = LineCap(pathdata.CapButt)
	// CapRound rounds the endpoint with a semicircle.
	CapRound = LineCap(pathdata.CapRound)
	// CapSquare extends the end by half the stroke width.
	CapSquare = LineCap(pathdata.CapSquare)
)

// LineJoin controls how adjoining stroked segments meet.
type LineJoin uint8

const (
	// JoinMiter extends the outer edges up to the miter limit.
	JoinMiter = LineJoin(pathdata.JoinMiter)
	// JoinRound rounds the outer corner.
	JoinRound = LineJoin(pathdata.JoinRound)
	// JoinBevel cuts off the outer corner.
	JoinBevel = LineJoin(pathdata.JoinBevel)
)

// Stroke describes an outline. Width is positive and in logical units. A zero
// MiterLimit selects 4; an explicit limit must be finite and at least 1.
type Stroke struct {
	Color      Color
	Width      float32
	Cap        LineCap
	Join       LineJoin
	MiterLimit float32
}

// FillRule selects which points in a contour are inside the fill.
type FillRule uint8

const (
	// FillNonZero fills points with a nonzero winding number.
	FillNonZero = FillRule(pathdata.FillNonZero)
	// FillEvenOdd fills points with an odd number of crossings.
	FillEvenOdd = FillRule(pathdata.FillEvenOdd)
)

// Fill describes the color and winding rule for a filled path.
type Fill struct {
	Color Color
	Rule  FillRule
}

type pathView = pathdata.View

// PathDraw is the immutable geometry and style of a PaintPath command.
type PathDraw struct{ pathView }

// DrawLine strokes a line segment in local coordinates.
func (c *PaintContext) DrawLine(a, b Point, stroke Stroke) error {
	var path Path
	path.MoveTo(a)
	path.LineTo(b)
	return c.DrawPath(&path, stroke)
}

// DrawPolyline strokes connected line segments without closing the contour.
func (c *PaintContext) DrawPolyline(points []Point, stroke Stroke) error {
	if len(points) < 2 {
		return errors.New("ui: polyline needs at least two points")
	}
	if len(points) > maxPathVerbs {
		return fmt.Errorf("ui: polyline exceeds the %d-verb limit", maxPathVerbs)
	}
	path := Path{verbs: make([]pathdata.Verb, 0, len(points))}
	path.MoveTo(points[0])
	for _, point := range points[1:] {
		path.LineTo(point)
	}
	return c.DrawPath(&path, stroke)
}

// DrawCircle strokes a closed circle in local coordinates.
func (c *PaintContext) DrawCircle(center Point, radius float32, stroke Stroke) error {
	var path Path
	path.Arc(center, radius, 0, fullTurn)
	path.Close()
	return c.DrawPath(&path, stroke)
}

// FillCircle fills a circle in local coordinates.
func (c *PaintContext) FillCircle(center Point, radius float32, fill Fill) error {
	var path Path
	path.Arc(center, radius, 0, fullTurn)
	path.Close()
	return c.FillPath(&path, fill)
}

// DrawArc strokes an open circular arc with angles in clockwise radians from +X.
func (c *PaintContext) DrawArc(center Point, radius, start, sweep float32, stroke Stroke) error {
	var path Path
	path.Arc(center, radius, start, sweep)
	return c.DrawPath(&path, stroke)
}

// DrawPath strokes a snapshot of path. Invalid arguments leave the command list unchanged.
func (c *PaintContext) DrawPath(path *Path, stroke Stroke) error {
	if !finitePathValue(stroke.Width) || stroke.Width <= 0 {
		return errors.New("ui: stroke width must be positive and finite")
	}
	if stroke.Cap > CapSquare {
		return fmt.Errorf("ui: invalid line cap %d", stroke.Cap)
	}
	if stroke.Join > JoinBevel {
		return fmt.Errorf("ui: invalid line join %d", stroke.Join)
	}
	miter := cmp.Or(stroke.MiterLimit, 4)
	if !finitePathValue(miter) || miter < 1 {
		return errors.New("ui: stroke miter limit must be finite and at least 1")
	}
	style := pathdata.Style{
		Stroke: true, Width: stroke.Width, Cap: pathdata.LineCap(stroke.Cap),
		Join: pathdata.LineJoin(stroke.Join), MiterLimit: miter,
	}
	return c.paintPath(path, style, stroke.Color)
}

// FillPath fills a snapshot of path, treating open contours as closed. Invalid
// arguments leave the command list unchanged.
func (c *PaintContext) FillPath(path *Path, fill Fill) error {
	if fill.Rule > FillEvenOdd {
		return fmt.Errorf("ui: invalid fill rule %d", fill.Rule)
	}
	return c.paintPath(path, pathdata.Style{FillRule: pathdata.FillRule(fill.Rule)}, fill.Color)
}

func (c *PaintContext) paintPath(path *Path, style pathdata.Style, color Color) error {
	if c == nil {
		return errors.New("ui: missing path paint context")
	}
	bounds, err := path.geometryBounds()
	if err != nil {
		return err
	}
	local := bounds.rect(style)
	window := local
	window.X += c.origin.X
	window.Y += c.origin.Y
	if !local.hasFinitePathBounds() || !window.hasFinitePathBounds() {
		return errors.New("ui: path bounds must be finite and representable")
	}
	// Large miter bounds can lose a small translation in float32. Keep
	// the original context offset as well as the translated bounds.
	c.addAbsolute(PaintCommand{
		Type: PaintPath, Rect: window, Color: color,
		Path: &PathDraw{pathView: pathdata.New(path.verbs, style, pathdata.Rect(local), pathdata.Point(c.origin))},
	})
	return nil
}
