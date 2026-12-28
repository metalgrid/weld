package sdl3

import (
	"errors"
	"math"
	"slices"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/pathgeom"
	"github.com/metalgrid/weld/ui"
)

const (
	pathBandHeight = 8
	maxPathRecords = 1 << 20   // 16 MiB per frame, including band headers.
	maxPathWork    = 128 << 20 // Pixel-edge pairs, before the eight sample rows.
)

type pathFrame struct {
	curve     pathgeom.Curve
	edges     [][4]float32
	vertices  int
	flattened int
	data      [][4]float32
	work      int64
}

// Retain only small, pointer-free scratch arrays between responsive frames.
func (f *pathFrame) reset() {
	if cap(f.data) > 16384 {
		f.data = nil
	}
	if cap(f.edges) > 8192 {
		f.edges = nil
	}
	f.curve.Begin(0, 0)
	*f = pathFrame{data: f.data[:0], edges: f.edges[:0], curve: f.curve}
}

type pathDraw struct {
	frame   *pathFrame
	base    uint32
	clip    sdl.Rect
	color   ui.Color
	evenOdd bool
}

// bin stores one header per eight physical rows, followed by each band's
// directed edges. Keep edges outside the horizontal clip: an enclosing
// contour can cover every visible pixel without crossing the clip.
func (f *pathFrame) bin(clip sdl.Rect, edges [][4]float32) (*pathDraw, error) {
	if len(edges) == 0 || clip.W <= 0 || clip.H <= 0 {
		return nil, nil
	}
	// The shader reads a header even for an empty band.
	area := int64(clip.W) * int64(clip.H)
	if area > maxPathWork-f.work {
		return nil, errors.New("sdl3: path scissor work limit exceeded")
	}
	f.work += area
	bands := (int(clip.H)-1)/pathBandHeight + 1
	available := maxPathRecords - len(f.data)
	total := bands
	if total > available {
		return nil, errors.New("sdl3: path band limit exceeded")
	}
	span := func(e [4]float32) (int, int) {
		y0, y1 := float64(e[1])-float64(clip.Y), float64(e[3])-float64(clip.Y)
		lo, hi := max(0, min(y0, y1)), min(float64(clip.H), max(y0, y1))
		if lo >= hi {
			return 0, 0
		}
		return int(lo / pathBandHeight), int(math.Ceil(hi / pathBandHeight))
	}
	for _, e := range edges {
		start, end := span(e)
		total += end - start
		if total > available {
			return nil, errors.New("sdl3: path edge storage limit exceeded")
		}
	}
	if total == bands {
		return nil, nil
	}
	base := len(f.data)
	f.data = slices.Grow(f.data, total)[:base+total]
	block := f.data[base:]
	for i := range bands {
		block[i] = [4]float32{0, 0, float32(clip.X + clip.W), float32(clip.X)}
	}
	for _, e := range edges {
		start, end := span(e)
		left, right := float32(math.Floor(float64(min(e[0], e[2])))), float32(math.Ceil(float64(max(e[0], e[2]))))
		for i := start; i < end; i++ {
			b := &block[i]
			b[1]++
			b[2] = min(b[2], max(left, float32(clip.X)))
			b[3] = max(b[3], min(right, float32(clip.X+clip.W)))
		}
	}
	next := bands
	for i := range bands {
		b := &block[i]
		f.work += int64(b[1]) * int64(b[3]-b[2]) * int64(min(pathBandHeight, int(clip.H)-i*pathBandHeight))
		if b[1] > 4096 || f.work > maxPathWork {
			return nil, errors.New("sdl3: path coverage work limit exceeded")
		}
		b[0] = float32(next)
		next += int(b[1])
		b[1] = 0
	}
	for _, e := range edges {
		start, end := span(e)
		for i := start; i < end; i++ {
			b := &block[i]
			block[int(b[0]+b[1])] = e
			b[1]++
		}
	}
	return &pathDraw{frame: f, base: uint32(base), clip: clip}, nil
}
