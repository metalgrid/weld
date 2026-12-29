package widget

import (
	"math"

	"github.com/metalgrid/weld/ui"
)

type scrollBar struct {
	track, thumb ui.Rect
	horizontal   bool
	maximum      float32
}

// newScrollBar maps the logical scroll range onto the track's active axis.
func newScrollBar(track ui.Rect, horizontal bool, viewport, content, offset, minThumb float32) scrollBar {
	b := scrollBar{track: track, thumb: track, horizontal: horizontal, maximum: max(0, content-viewport)}
	if b.maximum == 0 {
		return b
	}

	origin, extent := track.Y, track.Height
	if horizontal {
		origin, extent = track.X, track.Width
	}
	length := float32(min(float64(extent), max(float64(minThumb), float64(extent)*float64(viewport)/float64(content))))
	fraction := float64(min(max(0, offset), b.maximum)) / float64(b.maximum)
	// Use the stored thumb length for both placement and drag, and round the
	// translated position only once. Saturate if it cannot fit in a Rect.
	position := float32(min(math.MaxFloat32, float64(origin)+(float64(extent)-float64(length))*fraction))
	if horizontal {
		b.thumb.X, b.thumb.Width = position, length
	} else {
		b.thumb.Y, b.thumb.Height = position, length
	}
	return b
}

// dragOffset applies total pointer displacement to the press-time offset.
// A thumb with no travel leaves the logical offset unchanged within its range.
func (b scrollBar) dragOffset(start, delta float32) float32 {
	return float32(b.dragPosition(float64(start), delta, float64(b.maximum)))
}

// Keep the document range precise even when one pixel spans many rows.
func (b scrollBar) dragPosition(offset float64, delta float32, maximum float64) float64 {
	extent, length := b.track.Height, b.thumb.Height
	if b.horizontal {
		extent, length = b.track.Width, b.thumb.Width
	}
	travel := float64(extent) - float64(length)
	if travel > 0 {
		offset += float64(delta) * maximum / travel
	}
	return min(max(0, offset), maximum)
}
