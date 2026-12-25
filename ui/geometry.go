// Package ui defines platform-independent elements, layout, and input.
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

// Rect is a rectangle in logical UI coordinates.
type Rect struct {
	X      float32
	Y      float32
	Width  float32
	Height float32
}

// Constraints bound a layout size.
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

// Contains reports whether the rectangle contains a point.
func (r Rect) Contains(point Point) bool {
	return point.X >= r.X && point.X < r.X+r.Width &&
		point.Y >= r.Y && point.Y < r.Y+r.Height
}
