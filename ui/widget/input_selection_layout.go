package widget

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/metalgrid/weld/ui"
)

type inputStop struct {
	source int
	caret  ui.Rect
}

// inputSelectionLayout retains numeric geometry only, not text or a measurer.
type inputSelectionLayout struct {
	stops         []inputStop
	highlight     ui.Rect
	scroll        float32
	valueRevision uint64
	composing     bool
}

func (window inputWindow) selectionLayout(context *ui.LayoutContext, style Style, boundaries []inputBoundary, anchor, active int, size ui.Size, geometry ui.TextGeometry, shaped bool) (inputSelectionLayout, ui.Rect, error) {
	stops := make([]inputStop, len(boundaries))
	for i, edge := range boundaries {
		stops[i].source = edge.source
	}
	if shaped {
		window.shapeStops(boundaries, stops, geometry)
	} else {
		for i, edge := range boundaries {
			var width float32
			switch edge.display {
			case 0:
			case len(window.text):
				width = size.Width
			default:
				if size.Width > 0 {
					prefix, err := context.MeasureText(window.text[:edge.display], style.FontPath, style.FontSize)
					if err != nil {
						return inputSelectionLayout{}, ui.Rect{}, err
					}
					width = min(size.Width, max(stops[i-1].caret.X, prefix.Width))
				}
			}
			stops[i].caret = ui.Rect{X: width, Height: size.Height}
		}
	}
	view := inputSelectionLayout{stops: stops}
	caret := stops[view.index(active)].caret
	if anchor != active {
		other := stops[view.index(anchor)].caret
		view.highlight = ui.Rect{X: min(caret.X, other.X), Width: max(caret.X, other.X) - min(caret.X, other.X), Height: size.Height}
	}
	return view, caret, nil
}

func (window inputWindow) shapeStops(boundaries []inputBoundary, stops []inputStop, geometry ui.TextGeometry) {
	end := geometry.EndCaret
	spaceStart := len(strings.TrimRight(window.text, " "))
	if spaceStart < len(window.text) {
		// SDL's endpoint can omit trailing space advances included in Size.
		end.X = max(end.X, geometry.Size.Width)
	}
	if len(stops) == 1 {
		end.X = 0
		stops[0].caret = end
		return
	}
	first := ui.Rect{Y: end.Y, Height: end.Height}
	if len(geometry.Clusters) > 0 {
		first = geometry.Clusters[0].Bounds
		first.Width = 0
	}
	stops[0].caret = first
	last, cluster := 0, 0
	for i := 1; i < len(stops); i++ {
		offset := boundaries[i].display
		next := end
		if i < len(stops)-1 {
			for cluster < len(geometry.Clusters) && geometry.Clusters[cluster].Start < offset {
				cluster++
			}
			if cluster == len(geometry.Clusters) || geometry.Clusters[cluster].Start != offset {
				continue
			}
			next = geometry.Clusters[cluster].Bounds
			next.Width = 0
			if offset > spaceStart && next.X <= stops[last].caret.X {
				continue
			}
		}
		prev := stops[last].caret
		next.X = max(prev.X, next.X)
		// A shaping cluster can span several graphemes, as in a ligature.
		// Spread stops between the exact shaped edges without reshaping prefixes.
		for j := last + 1; j < i; j++ {
			stops[j].caret = prev
			stops[j].caret.X += (next.X - prev.X) * float32(j-last) / float32(i-last)
		}
		stops[i].caret = next
		last = i
	}
}

// index finds the boundary for a source offset, clamping an off-window anchor.
func (v inputSelectionLayout) index(offset int) int {
	i, _ := slices.BinarySearchFunc(v.stops, offset, func(stop inputStop, offset int) int {
		return cmp.Compare(stop.source, offset)
	})
	return min(i, len(v.stops)-1)
}

func (v inputSelectionLayout) scrollToCaret(prior inputSelectionLayout, active int, caretX, viewWidth float32) float32 {
	var scroll float32
	if prior.valueRevision == v.valueRevision && len(prior.stops) > 0 && len(v.stops) > 0 {
		// If the bounded window moves, pin the same shared source edge to
		// the same pixel. Only scroll farther if the caret leaves the viewport.
		shared := max(prior.stops[0].source, v.stops[0].source)
		if active >= shared && active <= prior.stops[len(prior.stops)-1].source {
			shared = active
		}
		old, next := prior.stops[prior.index(shared)], v.stops[v.index(shared)]
		if old.source == shared && next.source == shared {
			scroll = max(0, prior.scroll+next.caret.X-old.caret.X)
		}
	}
	return min(caretX, max(scroll, caretX-max(0, viewWidth-1)))
}

// scrollLimit includes both the painted text and room for the rightmost caret.
// At a fixed width, a sliding window may scroll farther to pin a shared edge.
func (v inputSelectionLayout) scrollLimit(caretX, textWidth, viewWidth float32) float32 {
	endX := caretX
	if len(v.stops) > 0 {
		endX = v.stops[len(v.stops)-1].caret.X
	}
	return max(0, textWidth-viewWidth, endX-max(0, viewWidth-1))
}

// selectionHit maps an element-local X to the nearest committed grapheme edge
// in the last successful layout. Selection-only changes leave offsets valid.
func (b *textBox) selectionHit(x float32) (int, bool) {
	v := b.selectionView
	if len(v.stops) == 0 || b.state == nil || v.valueRevision != b.state.valueRevision ||
		v.composing || (!b.mask && b.preedit.text != "") || math.IsNaN(float64(x)) {
		return 0, false
	}
	x -= b.style.contentOrigin().X + b.viewport.X - v.scroll
	offset := v.nearestOffset(x)
	// Replacing a TextState in place can leave the revision unchanged.
	if !b.state.selectionBoundaries(0, offset) {
		return 0, false
	}
	return offset, true
}

func (v inputSelectionLayout) nearestOffset(x float32) int {
	if x < v.stops[0].caret.X {
		return v.stops[0].source
	}
	last := v.stops[len(v.stops)-1]
	if x >= last.caret.X {
		return last.source
	}
	nearest, distance := last.source, float32(math.Abs(float64(last.caret.X-x)))
	for _, stop := range v.stops {
		d := float32(math.Abs(float64(stop.caret.X - x)))
		if d < distance || d == distance && stop.source > nearest {
			nearest, distance = stop.source, d
		}
	}
	return nearest
}
