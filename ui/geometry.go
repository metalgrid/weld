// Package ui defines the platform-independent building blocks of a Weld UI.
//
// An [Element] participates in layout, painting, and event handling. Compose
// elements with row, column, stack, grid, and spacing containers, or implement
// Element for custom content. The ui/widget package provides ready-made
// controls; the Weld application runtime owns windows and native services.
//
// Layout uses logical units and [Constraints], while [PaintContext] collects
// drawing commands. Pointer positions delivered to children are local to the
// child. [Coordinates] converts between logical positions and physical pixels.
// A [Router] and [EventContext] coordinate input and focus; optional interfaces
// expose child routing, accessibility, cursor, and interaction state.
// Retained element trees require stable, unique, nonempty IDs as described by
// [InputChildrenProvider].
package ui

// Point is a position in logical UI coordinates.
type Point struct {
	X float32
	Y float32
}

// Size is a size in logical UI units.
type Size struct {
	Width  float32
	Height float32
}

// Rect is a rectangle in logical UI coordinates. X and Y are its origin;
// Width and Height are its extents.
type Rect struct {
	X      float32
	Y      float32
	Width  float32
	Height float32
}

// Constraints bound a layout size in logical units. Min and Max are inclusive
// per-axis bounds; callers should supply Min no greater than Max.
type Constraints struct {
	Min Size
	Max Size
}

// Constrain clamps a size to the constraints.
func (s Size) Constrain(constraints Constraints) Size {
	return Size{
		Width:  min(max(s.Width, constraints.Min.Width), constraints.Max.Width),
		Height: min(max(s.Height, constraints.Min.Height), constraints.Max.Height),
	}
}

// Contains reports whether point lies within the half-open rectangle: the
// left and top edges are included, and the right and bottom edges are excluded.
func (r Rect) Contains(point Point) bool {
	return point.X >= r.X && point.X < r.X+r.Width &&
		point.Y >= r.Y && point.Y < r.Y+r.Height
}
