package sdl3

import (
	"errors"
	"math"

	"github.com/metalgrid/weld/internal/pathgeom"
)

// Expand strokes in logical space before applying separate drawable scales.
// A closed contour retains its direction, including edges outside the clip.
type pathEdges struct {
	sx, sy, dx, dy float64
	edges          [][4]float32
	remaining      int
}

func (b *pathEdges) physical(p pathgeom.Point) (float32, float32, error) {
	x, y := (p.X+b.dx)*b.sx, (p.Y+b.dy)*b.sy
	// At larger magnitudes float32 cannot resolve the subpixel sample grid.
	if !(math.Abs(x) <= 1<<20 && math.Abs(y) <= 1<<20) {
		return 0, 0, errors.New("sdl3: path coordinate exceeds physical precision limit")
	}
	return float32(x), float32(y), nil
}

func (b *pathEdges) contour(points []pathgeom.Point) error {
	if len(points) < 3 {
		return nil
	}
	b.remaining -= len(points)
	if b.remaining < 0 {
		return errors.New("sdl3: path contour limit exceeded")
	}
	x0, y0, err := b.physical(points[len(points)-1])
	if err != nil {
		return err
	}
	for _, pt := range points {
		x1, y1, err := b.physical(pt)
		if err != nil {
			return err
		}
		if y0 != y1 {
			b.edges = append(b.edges, [4]float32{x0, y0, x1, y1})
		}
		x0, y0 = x1, y1
	}
	return nil
}
