package ui

import (
	"math"
	"math/big"
)

type flexDirection uint8

const (
	flexHorizontal flexDirection = iota
	flexVertical
)

type flexItem struct {
	style     sizingStyle
	intrinsic Size // Content measurement, excluding padding, border and margin.
}

// flexPlacement contains logical rectangles relative to the container's content
// origin. Margins take up space but are not part of either rectangle.
type flexPlacement struct {
	border, content Rect
}

type flexAxisBox struct {
	metrics                   axisBoxMetrics
	marginStart, contentInset float64
	basis, lower, upper       float64
	automatic                 bool
}

func newFlexAxisBox(dim sizingAxis, intrinsic float32, metrics axisBoxMetrics, marginStart, paddingStart, border float32) flexAxisBox {
	box := flexAxisBox{
		metrics:      metrics,
		marginStart:  float64(marginStart),
		contentInset: float64(paddingStart) + float64(border),
		basis:        sizingExtent(intrinsic) + metrics.frame,
		upper:        math.MaxFloat32,
		automatic:    dim.preferred.kind != sizingPixels,
	}
	if !box.automatic {
		box.basis = float64(dim.preferred.px)
	}
	if dim.min.kind == sizingPixels {
		box.lower = float64(dim.min.px)
	}
	if dim.max.kind == sizingPixels {
		box.upper = max(box.lower, float64(dim.max.px))
	}
	return box
}

func (b flexAxisBox) clamp(value float64) float64 {
	return min(max(value, b.lower), b.upper)
}

type flexAllocation struct {
	main, cross flexAxisBox
	target      float64
	factor      float64
	weight      float64
	frozen      bool
	violation   float64
}

type flexLine []flexAllocation

// allocate lays out a single flex line in input order without measuring or
// clipping its items. The available size is the already resolved container
// content box; only the container's gap and alignment values are read here.
// Zero factors opt out of the corresponding distribution, and nonzero factors
// divide all distributable space proportionally, even when they sum below one.
// Missing alignment defaults to start. Overfull placement also starts at the
// start edge, preserving fixed items and CSS minima for later clipping.
func (d flexDirection) allocate(container sizingStyle, available Size, items []flexItem) []flexPlacement {
	if len(items) == 0 {
		return nil
	}
	main, cross := sizingExtent(available.Width), sizingExtent(available.Height)
	if d == flexVertical {
		main, cross = cross, main
	}
	gap := sizingExtent(container.gap)
	budget := main - gap*float64(len(items)-1)
	alloc := make(flexLine, len(items))
	var hypothetical float64
	for i, item := range items {
		s, b := item.style, item.style.box
		x := newFlexAxisBox(s.width, item.intrinsic.Width, b.horizontal(), b.margin.Left, b.padding.Left, b.border)
		y := newFlexAxisBox(s.height, item.intrinsic.Height, b.vertical(), b.margin.Top, b.padding.Top, b.border)
		if d == flexVertical {
			x, y = y, x
		}
		alloc[i] = flexAllocation{main: x, cross: y, target: x.clamp(x.basis)}
		budget -= x.metrics.margin
		hypothetical += alloc[i].target
	}
	if budget != hypothetical {
		// Clamped bases choose the direction; unbounded bases supply the
		// starting sizes and the scaled shrink weights for that direction.
		grow := budget > hypothetical
		for i, item := range items {
			a := &alloc[i]
			a.factor = sizingExtent(item.style.grow)
			a.weight = a.factor
			if !grow {
				a.factor = sizingExtent(item.style.shrink)
				a.weight = a.factor * a.main.basis
			}
			// An item already beyond a bound in the direction of flexing
			// starts frozen at that bound, as do zero-weight items.
			a.frozen = a.weight == 0 || grow && a.main.basis > a.target || !grow && a.main.basis < a.target
		}
		alloc.distribute(budget, grow)
	}

	var occupied float64
	for _, a := range alloc {
		occupied += a.target
	}
	cursor, between := flexJustify(container.justifyContent, max(0, budget-occupied), len(items))
	result := make([]flexPlacement, len(items))
	for i, a := range alloc {
		start := cursor + float64(i)*(gap+between)
		result[i] = a.place(d, start, cross, container.alignItems)
		cursor += a.target + a.main.metrics.margin
	}
	return result
}

func (a flexAllocation) place(d flexDirection, cursor, cross float64, align string) flexPlacement {
	crossBorder := a.cross.clamp(a.cross.basis)
	if align == "stretch" && a.cross.automatic {
		crossBorder = a.cross.clamp(cross - a.cross.metrics.margin)
	}
	var crossOffset float64
	switch align {
	case "end":
		crossOffset = max(0, cross-crossBorder-a.cross.metrics.margin)
	case "center":
		crossOffset = max(0, cross-crossBorder-a.cross.metrics.margin) / 2
	}
	mainStart := cursor + a.main.marginStart
	crossStart := crossOffset + a.cross.marginStart
	return flexPlacement{
		border: d.rect(mainStart, crossStart, a.target, crossBorder),
		content: d.rect(
			mainStart+min(a.target, a.main.contentInset),
			crossStart+min(crossBorder, a.cross.contentInset),
			max(0, a.target-a.main.metrics.frame),
			max(0, crossBorder-a.cross.metrics.frame),
		),
	}
}

// distribute retries from the original bases after each freeze. If both
// bounds are hit in one pass, the net violation determines which side freezes;
// freezing both could strand space that the opposite side could absorb.
func (items flexLine) distribute(budget float64, grow bool) {
	for {
		var weights, bases, firstFactor float64
		uniformShrink := !grow
		remaining := budget
		for _, a := range items {
			if a.frozen {
				remaining -= a.target
			} else {
				if weights == 0 {
					firstFactor = a.factor
				}
				uniformShrink = uniformShrink && a.factor == firstFactor
				weights += a.weight
				bases += a.main.basis
			}
		}
		if weights == 0 {
			return
		}
		for i := range items {
			a := &items[i]
			if a.frozen {
				continue
			}
			share := a.weight / weights
			proposed := a.main.basis + (remaining-bases)*share
			if uniformShrink {
				// Equal shrink factors reduce to allocating the remaining
				// budget by basis, without subtracting nearly equal large sizes.
				proposed = remaining * (a.main.basis / bases)
			} else if !grow && math.Abs(proposed) <= a.main.basis*0x1p-20 {
				// Recompute the whole pass before testing any bounds when
				// cancellation could cost bits needed by float32 geometry.
				items.preciseShrink(budget)
				break
			}
			a.target = proposed
		}
		var clampedTotal float64
		var hitMin, hitMax bool
		for i := range items {
			a := &items[i]
			if !a.frozen {
				proposed := a.target
				a.target = a.main.clamp(proposed)
				a.violation = a.target - proposed
				hitMin = hitMin || a.violation > 0
				hitMax = hitMax || a.violation < 0
				clampedTotal += a.target
			}
		}
		if !hitMin && !hitMax {
			return
		}
		freezeMin := hitMin
		if hitMin && hitMax {
			// Proposals sum to remaining before rounding. Compare the
			// clamped total with that budget instead of adding huge signed
			// corrections that can cancel and hide the true residual.
			if clampedTotal == remaining {
				return
			}
			freezeMin = clampedTotal > remaining
		}
		// The chosen side has at least one violation, so every retry
		// freezes another item. One-sided violations need no sum test.
		for i := range items {
			a := &items[i]
			if !a.frozen && (freezeMin && a.violation > 0 || !freezeMin && a.violation < 0) {
				a.frozen = true
			}
		}
	}
}

// preciseShrink computes (basis*weights + free*basis*factor)/weights, delaying
// division until after cancellation. The fixed precision covers the exponent
// span of three float32-derived factors plus a slice-length sum: the smallest
// product unit is 2^-447, and the magnitude stays below 2^460. This pass is
// linear in item count and never changes which items are already frozen.
func (items flexLine) preciseShrink(budget float64) {
	const precision = 1024
	var free, weights, basis, factor, weight, target big.Float
	free.SetPrec(precision).SetFloat64(budget)
	weights.SetPrec(precision)
	weight.SetPrec(precision)
	target.SetPrec(precision)
	for _, a := range items {
		if a.frozen {
			free.Sub(&free, basis.SetFloat64(a.target))
		} else {
			basis.SetFloat64(a.main.basis)
			free.Sub(&free, &basis)
			weight.Mul(&basis, factor.SetFloat64(a.factor))
			weights.Add(&weights, &weight)
		}
	}
	for i := range items {
		a := &items[i]
		if a.frozen {
			continue
		}
		basis.SetFloat64(a.main.basis)
		weight.Mul(&basis, factor.SetFloat64(a.factor))
		target.Mul(&basis, &weights)
		target.Add(&target, weight.Mul(&weight, &free))
		target.Quo(&target, &weights)
		a.target, _ = target.Float64()
	}
}

// flexJustify returns an initial offset and extra space between items, beyond
// the mandatory gap. A singleton has no between space.
func flexJustify(alignment string, free float64, count int) (start, between float64) {
	switch alignment {
	case "end":
		return free, 0
	case "center":
		return free / 2, 0
	case "space-between":
		if count > 1 {
			return 0, free / float64(count-1)
		}
	case "space-around":
		between = free / float64(count)
		return between / 2, between
	case "space-evenly":
		between = free / (float64(count) + 1)
		return between, between
	}
	return 0, 0
}

// rect narrows nonnegative logical coordinates and sizes only at the API
// boundary. Sums and weights elsewhere fit in float64 even at maximum slice
// length and CSS magnitude. Unrepresentable coordinates saturate, not wrap.
func (d flexDirection) rect(main, cross, mainSize, crossSize float64) Rect {
	if d == flexVertical {
		main, cross, mainSize, crossSize = cross, main, crossSize, mainSize
	}
	return Rect{
		X:      float32(min(main, math.MaxFloat32)),
		Y:      float32(min(cross, math.MaxFloat32)),
		Width:  float32(min(mainSize, math.MaxFloat32)),
		Height: float32(min(crossSize, math.MaxFloat32)),
	}
}
