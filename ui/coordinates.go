package ui

import (
	"fmt"
	"image"
	"math"
)

// Coordinates maps between a logical viewport and a physical pixel output.
// Both origins are (0, 0), and each axis scales independently. Use
// NewCoordinates to construct a transform; the zero value is not a viewport.
type Coordinates struct {
	logical  Size
	physical image.Point
}

// NewCoordinates constructs a transform for positive, finite logical dimensions
// and positive physical pixel dimensions. A zero-sized viewport is an error.
func NewCoordinates(logical Size, physical image.Point) (Coordinates, error) {
	if !(logical.Width > 0 && logical.Width <= math.MaxFloat32 &&
		logical.Height > 0 && logical.Height <= math.MaxFloat32) {
		return Coordinates{}, fmt.Errorf("ui: logical viewport must have positive finite dimensions, got %v", logical)
	}
	if physical.X <= 0 || physical.Y <= 0 {
		return Coordinates{}, fmt.Errorf("ui: physical viewport must have positive pixel dimensions, got %v", physical)
	}
	return Coordinates{logical: logical, physical: physical}, nil
}

// ToPhysical maps a logical point to continuous pixel coordinates, without
// rounding to whole pixels or clipping to the viewport. It panics if the
// transform is uninitialized or the result is outside the finite float32 range.
func (c Coordinates) ToPhysical(p Point) Point {
	return coordinatesPoint(
		scalePixels(p.X, c.logical.Width, c.physical.X),
		scalePixels(p.Y, c.logical.Height, c.physical.Y),
	)
}

// ToLogical maps a continuous pixel position to logical coordinates without
// clipping. Use the result for half-open logical hit tests with Rect.Contains.
// It panics if the transform is uninitialized or the result is outside the
// finite float32 range.
func (c Coordinates) ToLogical(p Point) Point {
	return coordinatesPoint(
		float64(p.X)*float64(c.logical.Width)/float64(c.physical.X),
		float64(p.Y)*float64(c.logical.Height)/float64(c.physical.Y),
	)
}

func coordinatesPoint(x, y float64) Point {
	if !(math.Abs(x) <= math.MaxFloat32 && math.Abs(y) <= math.MaxFloat32) {
		panic("ui: transformed point must have finite float32 coordinates")
	}
	return Point{X: float32(x), Y: float32(y)}
}

func scalePixels(edge, logical float32, pixels int) float64 {
	return float64(edge) * float64(pixels) / float64(logical)
}

// PixelClip intersects r with the logical viewport before rounding its minimum
// edges down and maximum edges up to whole pixels. The result is clamped to the
// physical output. Empty intersections and non-finite rectangles return the
// zero rectangle. Intersect nested clips in logical space before calling this
// method: adjacent logical rectangles may cover the same pixel after rounding,
// but their half-open logical hit areas do not overlap.
func (c Coordinates) PixelClip(r Rect) image.Rectangle {
	if !(math.Abs(float64(r.X)) <= math.MaxFloat32 && math.Abs(float64(r.Y)) <= math.MaxFloat32 &&
		r.Width > 0 && r.Width <= math.MaxFloat32 && r.Height > 0 && r.Height <= math.MaxFloat32) {
		return image.Rectangle{}
	}

	// Use the same logical edges as Rect.Contains before scaling. Clipping also
	// bounds a right or bottom edge whose float32 sum overflowed.
	left, top := max(0, r.X), max(0, r.Y)
	right, bottom := min(c.logical.Width, r.X+r.Width), min(c.logical.Height, r.Y+r.Height)
	if left >= right || top >= bottom {
		return image.Rectangle{}
	}

	return image.Rectangle{
		Min: image.Pt(
			clipPixelEdge(left, c.logical.Width, c.physical.X, math.Floor),
			clipPixelEdge(top, c.logical.Height, c.physical.Y, math.Floor),
		),
		Max: image.Pt(
			clipPixelEdge(right, c.logical.Width, c.physical.X, math.Ceil),
			clipPixelEdge(bottom, c.logical.Height, c.physical.Y, math.Ceil),
		),
	}
}

func clipPixelEdge(edge, logicalLimit float32, pixelLimit int, round func(float64) float64) int {
	// Keep the viewport boundary exact even when the pixel extent cannot be
	// represented by float64.
	if edge == logicalLimit {
		return pixelLimit
	}
	pixel := round(scalePixels(edge, logicalLimit, pixelLimit))
	if pixel >= float64(pixelLimit) {
		return pixelLimit
	}
	return int(max(0, pixel))
}
