package widget

import "github.com/metalgrid/weld/ui"

func (v *ScrollView) dragAutoScroll(at ui.Point) bool {
	p := v.frame.local(at)
	port := v.portRect()
	if !port.Contains(p) {
		return false
	}
	before := v.Offset()
	if v.axes&ScrollHorizontal != 0 {
		v.x.ScrollBy(dragEdgeStep(p.X, port.Width))
	}
	if v.axes&ScrollVertical != 0 {
		v.y.ScrollBy(dragEdgeStep(p.Y, port.Height))
	}
	return v.Offset() != before
}

func dragEdgeStep(at, size float32) float32 {
	// Keep a neutral middle and scale down the step in a small port.
	edge := min(24, size/4)
	step := min(8, edge)
	switch {
	case at < edge:
		return -step
	case at >= size-edge:
		return step
	default:
		return 0
	}
}
