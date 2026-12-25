package ui

import (
	"math"

	"github.com/metalgrid/weld/internal/css"
)

type sizingLengthKind uint8

const (
	sizingAbsent sizingLengthKind = iota
	sizingAuto
	sizingPixels
)

type sizingLength struct {
	kind sizingLengthKind
	px   float32
}

type sizingAxis struct {
	preferred sizingLength
	min       sizingLength
	max       sizingLength
}

// boxMetrics keeps the individual edges for placement. Border width is uniform
// in compiled CSS. Shadows are paint overflow and have no sizing metric.
type boxMetrics struct {
	padding Edges
	border  float32
	margin  Edges
}

// axisBoxMetrics keeps sums wide so opposing edges cannot overflow and a hard
// bound can be applied before narrowing back to UI units.
type axisBoxMetrics struct {
	frame  float64 // Padding and border, excluding margin.
	margin float64
}

func (b boxMetrics) horizontal() axisBoxMetrics {
	return axisBoxMetrics{
		frame:  float64(b.padding.Left) + float64(b.padding.Right) + 2*float64(b.border),
		margin: float64(b.margin.Left) + float64(b.margin.Right),
	}
}

func (b boxMetrics) vertical() axisBoxMetrics {
	return axisBoxMetrics{
		frame:  float64(b.padding.Top) + float64(b.padding.Bottom) + 2*float64(b.border),
		margin: float64(b.margin.Top) + float64(b.margin.Bottom),
	}
}

type sizingStyle struct {
	width, height              sizingAxis
	box                        boxMetrics
	grow, shrink, gap          float32
	alignItems, justifyContent string // Empty leaves alignment to the layout policy.
}

// sizingFromStyle copies only layout values from a compiled style. Layout owns
// the defaults: zero gap and grow, one shrink, and no alignment override.
func sizingFromStyle(style css.Style) sizingStyle {
	length := func(slot string) sizingLength {
		v, ok := style.Length(slot)
		if !ok {
			return sizingLength{kind: sizingAbsent}
		}
		if v.Auto {
			return sizingLength{kind: sizingAuto}
		}
		return sizingLength{kind: sizingPixels, px: v.PX}
	}
	pixels := func(slot string) float32 {
		v, _ := style.Length(slot)
		return v.PX
	}
	edges := func(prefix string) Edges {
		return Edges{
			Top:    pixels(prefix + "-top"),
			Right:  pixels(prefix + "-right"),
			Bottom: pixels(prefix + "-bottom"),
			Left:   pixels(prefix + "-left"),
		}
	}
	grow, _ := style.Factor("flex-grow")
	shrink, ok := style.Factor("flex-shrink")
	if !ok {
		shrink = 1
	}
	alignItems, _ := style.Alignment("align-items")
	justifyContent, _ := style.Alignment("justify-content")
	return sizingStyle{
		width:          sizingAxis{preferred: length("width"), min: length("min-width"), max: length("max-width")},
		height:         sizingAxis{preferred: length("height"), min: length("min-height"), max: length("max-height")},
		box:            boxMetrics{padding: edges("padding"), border: pixels("border-width"), margin: edges("margin")},
		grow:           grow,
		shrink:         shrink,
		gap:            pixels("gap"),
		alignItems:     alignItems,
		justifyContent: justifyContent,
	}
}

// resolvedSizing distinguishes the size charged to the parent from the sizes
// available for border and content geometry. Insets can exhaust either box.
type resolvedSizing struct {
	outer, border, content Size
}

type resolvedSizingAxis struct {
	outer, border, content float32
}

// resolve takes intrinsic content (without insets) and hard bounds on the outer
// box, including margin. Omitted and auto dimensions both use intrinsic sizing
// here; the style record retains the distinction for later layout policies.
func (s sizingStyle) resolve(intrinsic Size, parent Constraints) resolvedSizing {
	w := s.width.resolve(intrinsic.Width, s.box.horizontal(), parent.Min.Width, parent.Max.Width)
	h := s.height.resolve(intrinsic.Height, s.box.vertical(), parent.Min.Height, parent.Max.Height)
	return resolvedSizing{
		outer:   Size{Width: w.outer, Height: h.outer},
		border:  Size{Width: w.border, Height: h.border},
		content: Size{Width: w.content, Height: h.content},
	}
}

func (s sizingAxis) resolve(intrinsic float32, box axisBoxMetrics, parentMin, parentMax float32) resolvedSizingAxis {
	border := sizingExtent(intrinsic) + box.frame
	if s.preferred.kind == sizingPixels {
		border = float64(s.preferred.px)
	}
	if s.max.kind == sizingPixels {
		border = min(border, float64(s.max.px))
	}
	if s.min.kind == sizingPixels {
		border = max(border, float64(s.min.px))
	}

	lower, upper := sizingExtent(parentMin), sizingExtent(parentMax)
	outer := min(max(border+box.margin, lower), upper)
	// Apply the same hard bounds in border-box coordinates rather than
	// subtracting margin from the rounded outer size. A margin larger than
	// the available space consumes it, leaving a zero-sized border box.
	border = max(0, min(max(border, lower-box.margin), upper-box.margin))
	return resolvedSizingAxis{
		outer:   float32(outer),
		border:  float32(border),
		content: float32(max(0, border-box.frame)),
	}
}

// sizingExtent keeps intrinsic sizes and parent bounds in the UI size range.
// A positive infinity is effectively unbounded; NaN and negatives are empty.
func sizingExtent(v float32) float64 {
	if math.IsNaN(float64(v)) {
		return 0
	}
	return min(max(0, float64(v)), math.MaxFloat32)
}
