package ui

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
)

// ErrTextShapeUnsupported indicates that geometry is unavailable for this text.
// Callers can still measure and draw through the ordinary text path.
var ErrTextShapeUnsupported = errors.New("ui: text shaping geometry is unsupported")

// TextShaper returns the logical geometry of a single, unwrapped LTR line.
// It returns ErrTextShapeUnsupported (possibly wrapped) when it cannot supply
// this geometry, without changing how the text is measured or drawn.
type TextShaper func(text, fontPath string, fontSize float32) (TextGeometry, error)

// TextCluster describes a shaping cluster, not a Unicode grapheme or a general
// editing boundary. Start and End define a half-open range of UTF-8 bytes.
type TextCluster struct {
	Start, End int
	Bounds     Rect
}

// TextGeometry is a Go-owned snapshot in logical units relative to the text's
// draw origin. Clusters cover the text in order with adjacent byte ranges.
// EndCaret is the final zero-width caret and need not be at Size.Width.
// Empty text has no clusters and a single caret at byte zero.
type TextGeometry struct {
	Size     Size
	Clusters []TextCluster
	EndCaret Rect
}

// CaretAt returns a zero-width caret for an exact cluster boundary, including
// the text end. Offsets inside a cluster (even at a rune boundary) are errors.
func (g TextGeometry) CaretAt(offset int) (Rect, error) {
	if offset == g.endOffset() {
		return g.EndCaret, nil
	}
	i, found := slices.BinarySearchFunc(g.Clusters, offset, func(c TextCluster, offset int) int {
		return cmp.Compare(c.Start, offset)
	})
	if !found {
		return Rect{}, fmt.Errorf("ui: byte offset %d is not a shaping cluster boundary", offset)
	}
	caret := g.Clusters[i].Bounds
	caret.Width = 0
	return caret, nil
}

// HitTest returns the UTF-8 byte offset of the nearest caret to the given
// text-local X, including the endpoint. Ties choose the later offset. Positions
// before and after the line clamp to its first and last stops; NaN selects zero.
func (g TextGeometry) HitTest(x float32) int {
	if len(g.Clusters) == 0 || math.IsNaN(float64(x)) || x < g.Clusters[0].Bounds.X {
		return 0
	}
	if x >= g.EndCaret.X {
		return g.endOffset()
	}
	nearest, distance := g.endOffset(), float64(g.EndCaret.X)-float64(x)
	for _, c := range g.Clusters {
		d := math.Abs(float64(c.Bounds.X) - float64(x))
		if d < distance || d == distance && c.Start > nearest {
			nearest, distance = c.Start, d
		}
	}
	return nearest
}

func (g TextGeometry) endOffset() int {
	if len(g.Clusters) == 0 {
		return 0
	}
	return g.Clusters[len(g.Clusters)-1].End
}
