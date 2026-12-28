// Package pathdata bridges immutable, local-coordinate paths to Weld's internal
// renderers. It does not own tessellation or renderer resources.
package pathdata

import (
	"reflect"
	"slices"
)

// Point and Rect use logical units in the original path's coordinate space.
type Point struct{ X, Y float32 }
type Rect struct{ X, Y, Width, Height float32 }

// Kind identifies a path verb.
type Kind uint8

const (
	MoveTo Kind = iota
	LineTo
	QuadTo
	CubicTo
	Arc
	Close
)

// Verb stores the original operands in builder argument order. Arc uses P1 as
// its center and angles in clockwise radians from +X. It begins a contour if
// none is open; otherwise it connects the current point to the arc start.
// A sweep of ±float32(2π) denotes one full turn. Close ends the open contour.
type Verb struct {
	Kind                 Kind
	P1, P2, P3           Point
	Radius, Start, Sweep float32
}

type LineCap uint8

const (
	CapButt LineCap = iota
	CapRound
	CapSquare
)

type LineJoin uint8

const (
	JoinMiter LineJoin = iota
	JoinRound
	JoinBevel
)

type FillRule uint8

const (
	FillNonZero FillRule = iota
	FillEvenOdd
)

// Style describes a stroke when Stroke is true, or a fill otherwise. Fill
// treats open contours as closed. The command carries the color separately.
type Style struct {
	Stroke     bool
	Width      float32
	Cap        LineCap
	Join       LineJoin
	MiterLimit float32
	FillRule   FillRule
}

// Data is a validated path snapshot. Internal consumers must treat it and its
// verbs as read-only. Bounds include stroke expansion and exclude translation
// and clipping. Origin is separate so large padding cannot erase translation.
type Data struct {
	Verbs  []Verb
	Style  Style
	Bounds Rect
	Origin Point
}

// View holds a sealed reference to path data. Its zero value is invalid.
type View struct{ data *Data }

// New snapshots a validated path without retaining the builder's storage.
func New(verbs []Verb, style Style, bounds Rect, origin Point) View {
	return View{data: &Data{Verbs: slices.Clone(verbs), Style: style, Bounds: bounds, Origin: origin}}
}

func (v View) pathDataView() View { return v }

type source interface{ pathDataView() View }

// Resolve returns a read-only snapshot, or nil for a missing payload.
func Resolve(src source) *Data {
	if src == nil {
		return nil
	}
	if v := reflect.ValueOf(src); v.Kind() == reflect.Pointer && v.IsNil() {
		return nil
	}
	return src.pathDataView().data
}
