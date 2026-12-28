package sdl3

import (
	"errors"
	"image"
	"math"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/pathdata"
	"github.com/metalgrid/weld/internal/pathgeom"
	"github.com/metalgrid/weld/ui"
)

func (f *pathFrame) prepare(cmd ui.PaintCommand, width, height int, sx, sy float64) (*pathDraw, error) {
	data := pathdata.Resolve(cmd.Path)
	if data == nil || cmd.Rect.Width != data.Bounds.Width || cmd.Rect.Height != data.Bounds.Height {
		return nil, errors.New("invalid path payload or bounds")
	}
	logical := ui.Size{Width: float32(float64(width) / sx), Height: float32(float64(height) / sy)}
	coords, err := ui.NewCoordinates(logical, image.Pt(width, height))
	if err != nil {
		return nil, err
	}
	for _, r := range []*ui.Rect{&cmd.Rect, cmd.Clip} {
		if r == nil {
			continue
		}
		for _, v := range [...]float32{r.X, r.Y, r.Width, r.Height, r.X + r.Width, r.Y + r.Height} {
			if !(math.Abs(float64(v)) <= math.MaxFloat32) {
				return nil, errors.New("nonfinite path bounds or clip")
			}
		}
	}
	bounds := coords.PixelClip(cmd.Rect)
	if cmd.Clip != nil {
		c, r := cmd.Clip, cmd.Rect
		if r.X >= c.X+c.Width || c.X >= r.X+r.Width || r.Y >= c.Y+c.Height || c.Y >= r.Y+r.Height {
			return nil, nil
		}
		bounds = bounds.Intersect(coords.PixelClip(*c))
	}
	if bounds.Empty() || cmd.Color.A == 0 {
		return nil, nil
	}
	if bounds.Max.X > math.MaxInt32 || bounds.Max.Y > math.MaxInt32 {
		return nil, errors.New("path viewport exceeds native range")
	}
	clip := sdl.Rect{X: int32(bounds.Min.X), Y: int32(bounds.Min.Y), W: int32(bounds.Dx()), H: int32(bounds.Dy())}
	// A caller can replay a snapshot at another position. Compute that
	// delta from the original rounded command, not the unrounded origin.
	dx := float64(data.Origin.X) + float64(cmd.Rect.X-(data.Bounds.X+data.Origin.X))
	dy := float64(data.Origin.Y) + float64(cmd.Rect.Y-(data.Bounds.Y+data.Origin.Y))
	edges := pathEdges{edges: f.edges[:0], dx: dx, dy: dy, sx: sx, sy: sy, remaining: min(1<<17, (1<<20)-f.vertices)}
	f.flattened += len(data.Verbs)
	if f.flattened > 1<<20 {
		return nil, errors.New("sdl3: frame flattening limit exceeded")
	}
	budget := edges.remaining
	if err := edges.flatten(data, f); err != nil {
		return nil, err
	}
	f.edges = edges.edges[:0]
	f.vertices += budget - edges.remaining
	draw, err := f.bin(clip, edges.edges)
	if draw != nil {
		draw.color = cmd.Color
		draw.evenOdd = data.Style.FillRule == pathdata.FillEvenOdd
	}
	return draw, err
}

func (b *pathEdges) flatten(data *pathdata.Data, f *pathFrame) error {
	style := data.Style
	stroke := pathgeom.Stroke{Width: float64(style.Width), MiterLimit: float64(style.MiterLimit), Cap: uint8(style.Cap), Join: uint8(style.Join)}
	curve := &f.curve
	curve.Begin(1/(128*max(b.sx, b.sy)), stroke.Width/2)
	drawable := false
	initial := f.flattened
	flush := func(closed bool) error {
		var err error
		f.flattened = initial + curve.Used()
		if f.flattened > 1<<20 {
			return errors.New("sdl3: frame flattening limit exceeded")
		}
		if drawable {
			if style.Stroke {
				err = curve.Stroke(stroke, closed, b.contour)
			} else {
				err = b.contour(curve.Points)
			}
		}
		curve.Reset()
		drawable = false
		return err
	}
	point := func(p pathdata.Point) pathgeom.Point { return pathgeom.Point{X: float64(p.X), Y: float64(p.Y)} }
	for _, v := range data.Verbs {
		var err error
		switch v.Kind {
		case pathdata.MoveTo:
			if err = flush(false); err == nil {
				err = curve.Add(point(v.P1))
			}
		case pathdata.Close:
			err = flush(true)
		case pathdata.Arc:
			sin, cos := math.Sincos(float64(v.Start))
			err = curve.Arc(point(v.P1), float64(v.Radius), math.Atan2(sin, cos), float64(v.Sweep))
			drawable = true
		case pathdata.LineTo:
			err = curve.Add(point(v.P1))
			drawable = true
		case pathdata.QuadTo, pathdata.CubicTo:
			start := curve.Points[len(curve.Points)-1]
			c1, c2, end := point(v.P1), point(v.P2), point(v.P3)
			if v.Kind == pathdata.QuadTo {
				end = c2
				c2 = pathgeom.Point{X: (end.X + 2*c1.X) / 3, Y: (end.Y + 2*c1.Y) / 3}
				c1 = pathgeom.Point{X: (start.X + 2*c1.X) / 3, Y: (start.Y + 2*c1.Y) / 3}
			}
			err = curve.Cubic(start, c1, c2, end, 0)
			drawable = true
		}
		if err != nil {
			return err
		}
	}
	return flush(false)
}
