package ui

import (
	"math"
	"sort"
)

// ScrollState stores a vertical scroll offset and its bounds. It ignores
// non-finite sizes and NaN offsets or deltas. Infinite offsets and deltas
// scroll to the corresponding end of the range.
type ScrollState struct {
	offset       float32
	contentSize  float32
	viewportSize float32
}

// NewScrollState creates an empty scroll state.
func NewScrollState() *ScrollState {
	return &ScrollState{}
}

// Offset returns the current scroll offset.
func (s *ScrollState) Offset() float32 {
	if s == nil {
		return 0
	}
	return s.offset
}

// SetOffset changes the scroll offset and clamps it to the valid range.
func (s *ScrollState) SetOffset(offset float32) {
	if s == nil || math.IsNaN(float64(offset)) {
		return
	}
	s.offset = offset
	s.Clamp()
}

// ScrollBy changes the scroll offset by a delta.
func (s *ScrollState) ScrollBy(delta float32) {
	if s == nil {
		return
	}
	s.SetOffset(s.offset + delta)
}

// SetContentSize changes the scrollable content size.
func (s *ScrollState) SetContentSize(size float32) {
	if s == nil || !(size >= -math.MaxFloat32 && size <= math.MaxFloat32) {
		return
	}
	s.contentSize = max(0, size)
	s.Clamp()
}

// SetViewportSize changes the visible viewport size.
func (s *ScrollState) SetViewportSize(size float32) {
	if s == nil || !(size >= -math.MaxFloat32 && size <= math.MaxFloat32) {
		return
	}
	s.viewportSize = max(0, size)
	s.Clamp()
}

// Clamp restricts the offset to the scrollable range.
func (s *ScrollState) Clamp() {
	if s == nil {
		return
	}
	maximum := max(0, s.contentSize-s.viewportSize)
	s.offset = min(max(0, s.offset), maximum)
}

// VisibleRange returns the row indexes intersecting the viewport.
func (s *ScrollState) VisibleRange(offsets []float32) (int, int) {
	if s == nil || len(offsets) < 2 {
		return 0, 0
	}
	count := len(offsets) - 1
	first := sort.Search(count, func(i int) bool {
		return offsets[i+1] > s.offset
	})
	last := sort.Search(count, func(i int) bool {
		return offsets[i] >= s.offset+s.viewportSize
	})
	last = max(last, first)
	return first, last
}
