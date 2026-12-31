package sdl3

import (
	"math"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/imageasset"
	"github.com/metalgrid/weld/ui"
)

type bitmapCorners struct {
	left, top, right, bottom, radius float64
}

// Only the four corner squares need a coverage calculation. Keep the wide
// middle strips on the normal texture path, even for a skin with zero insets.
func (p *Platform) renderMaskedBitmap(c ui.PaintCommand, clip sdl.Rect, m imageasset.RoundedMask) error {
	snap := func(v float32) float64 { return math.Ceil(float64(v) - 0.5) }
	left, top, right, bottom := snap(m.Left), snap(m.Top), snap(m.Right), snap(m.Bottom)
	r := min(float64(m.Radius), (right-left)/2, (bottom-top)/2)
	if r <= 0 {
		return nil
	}
	mask := bitmapCorners{left + r, top + r, right - r, bottom - r, r}
	cuts := func(start, size int32, lo, hi float64) [4]int32 {
		end := start + size
		cut := func(v float64) int32 { return int32(max(float64(start), min(float64(end), v))) }
		a := cut(math.Ceil(lo))
		return [4]int32{start, a, max(a, cut(math.Floor(hi))), end}
	}
	x := cuts(clip.X, clip.W, mask.left, mask.right)
	y := cuts(clip.Y, clip.H, mask.top, mask.bottom)
	for j := range 3 {
		for i := range 3 {
			part := sdl.Rect{X: x[i], Y: y[j], W: x[i+1] - x[i], H: y[j+1] - y[j]}
			if part.W == 0 || part.H == 0 {
				continue
			}
			var corners *bitmapCorners
			if i != 1 && j != 1 {
				corners = &mask
			}
			if err := p.renderBitmapRegion(c, part, corners); err != nil {
				return err
			}
		}
	}
	return nil
}

// Match the shader's 16×16 sample grid. Whole pixels need no subsampling.
func (m bitmapCorners) coverage(x, y int32) float64 {
	px, py := float64(x)+0.5, float64(y)+0.5
	dx, dy := max(m.left-px, px-m.right), max(m.top-py, py-m.bottom)
	r2 := m.radius * m.radius
	if (dx+0.5)*(dx+0.5)+(dy+0.5)*(dy+0.5) <= r2 {
		return 1
	}
	if dx >= 0.5 && dy >= 0.5 && (dx-0.5)*(dx-0.5)+(dy-0.5)*(dy-0.5) >= r2 {
		return 0
	}
	count := 0
	for j := range 16 {
		sy := py + (float64(j)-7.5)/16
		d := max(m.top-sy, sy-m.bottom, 0)
		if d > m.radius {
			continue
		}
		reach := math.Sqrt(r2 - d*d)
		first := max(0, math.Ceil((m.left-px-reach)*16+7.5))
		last := min(15, math.Floor((m.right-px+reach)*16+7.5))
		count += int(max(0, last-first+1))
	}
	return float64(count) / 256
}
