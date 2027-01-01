package sdl3

import (
	"errors"
	"math"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

// Only the curved boundary needs individual pixels. Each straight span uses
// one quad. The validated radius (at most 64) bounds the mesh, not the area.
type roundedMesh struct {
	vertices []sdl.Vertex
	indices  []int32
}

func snapEdge(x float32) float64 { return math.Ceil(float64(x) - 0.5) }

func (p *Platform) drawRounded(rect ui.Rect, radius float32, color ui.Color, gradient, overlay *ui.Gradient) error {
	left, top := snapEdge(rect.X), snapEdge(rect.Y)
	right, bottom := snapEdge(rect.X+rect.Width), snapEdge(rect.Y+rect.Height)
	if !(left >= -math.MaxFloat32 && top >= -math.MaxFloat32 && right <= math.MaxFloat32 && bottom <= math.MaxFloat32) {
		return errors.New("sdl3: non-finite rounded bounds")
	}
	if left >= right || top >= bottom || gradient == nil && color.A == 0 {
		return nil
	}
	m := &p.rounded
	m.vertices = m.vertices[:0]
	m.indices = m.indices[:0]
	fill := sdlColor(color)
	quad := func(x, y, x2, y2, coverage float64) {
		if x >= x2 || y >= y2 || coverage == 0 {
			return
		}
		a, b := float32(x), float32(y)
		c, d := float32(x2), float32(y2)
		if coverage < 1 {
			// Match paint_rect.frag. A coincident gradient and its base
			// share one silhouette, not two independently blended edges.
			center := sdl.FPoint{X: a + 0.5, Y: b + 0.5}
			ink := fill
			if gradient != nil {
				ink = gradientColorAt(rect, *gradient, center)
			}
			if overlay != nil {
				alpha := float64(gradientColorAt(rect, *overlay, center).A)
				coverage *= (1 - alpha) / (1 - alpha*coverage)
			}
			ink.A *= float32(coverage)
			m.quad(a, b, c, d, ink, ink, ink, ink)
			return
		}
		if gradient == nil {
			m.quad(a, b, c, d, fill, fill, fill, fill)
			return
		}
		m.gradientSpan(rect, *gradient, a, b, c, d)
	}
	w, h := right-left, bottom-top
	r := min(float64(radius), w/2, h/2)
	mask := bitmapCorners{r, r, w - r, h - r, r}
	// Reflect one corner. A center row or column in an odd diameter
	// belongs to the first half only, including for a one-pixel circle.
	rows := int(math.Ceil(r))
	for y := range rows {
		row := func(x1, x2, coverage float64) {
			t, b := top+float64(y), bottom-float64(y)-1
			quad(x1, t, x2, t+1, coverage)
			if b > t {
				quad(x1, b, x2, b+1, coverage)
			}
		}
		inset := 0.0
		for x := range rows {
			coverage := mask.coverage(int32(x), int32(y))
			if coverage == 1 {
				break
			}
			l, rr := left+inset, right-inset-1
			row(l, l+1, coverage)
			if rr > l {
				row(rr, rr+1, coverage)
			}
			inset++
		}
		row(left+inset, right-inset, 1)
	}
	quad(left, top+float64(rows), right, bottom-float64(rows), 1)
	if len(m.vertices) == 0 {
		return nil
	}
	return p.renderGeometry(m.vertices, m.indices)
}

// A snapped vertex can lie outside the gradient. Clamping that vertex
// would shift every sample in the span. Draw the end pixel separately.
func (m *roundedMesh) gradientSpan(rect ui.Rect, g ui.Gradient, x, y, right, bottom float32) {
	horizontal := g.Direction == ui.GradientToRight
	start, end, lo, hi := y, bottom, rect.Y, rect.Y+rect.Height
	if horizontal {
		start, end, lo, hi = x, right, rect.X, rect.X+rect.Width
	}
	at := func(v float32) sdl.FColor { return gradientColorAt(rect, g, sdl.FPoint{X: v, Y: v}) }
	span := func(a, b float32, from, to sdl.FColor) {
		if horizontal {
			m.quad(a, y, b, bottom, from, to, to, from)
		} else {
			m.quad(x, a, right, b, from, from, to, to)
		}
	}
	if start < lo {
		color := at(start + 0.5)
		span(start, start+1, color, color)
		start++
	}
	if start < end && end > hi {
		color := at(end - 0.5)
		span(end-1, end, color, color)
		end--
	}
	if start < end {
		span(start, end, at(start), at(end))
	}
}

func (m *roundedMesh) quad(x, y, right, bottom float32, tl, tr, br, bl sdl.FColor) {
	i := int32(len(m.vertices))
	m.vertices = append(m.vertices,
		sdl.Vertex{Position: sdl.FPoint{X: x, Y: y}, Color: tl},
		sdl.Vertex{Position: sdl.FPoint{X: right, Y: y}, Color: tr},
		sdl.Vertex{Position: sdl.FPoint{X: right, Y: bottom}, Color: br},
		sdl.Vertex{Position: sdl.FPoint{X: x, Y: bottom}, Color: bl})
	m.indices = append(m.indices, i, i+1, i+2, i, i+2, i+3)
}
