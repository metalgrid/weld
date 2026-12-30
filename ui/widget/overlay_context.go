package widget

import "github.com/metalgrid/weld/ui"

// Prefer the innermost matching anchor. Covered subtrees have no input rank.
func (h *OverlayHost) openContext(x, y float32, pointer bool, rank func(string) int) bool {
	p := ui.Point{X: x, Y: y}
	best, index := -1, -1
	for i, r := range h.contextBounds {
		layer := h.layers[i]
		if !layer.Context || layer.Anchor == nil || r.Width <= 0 || r.Height <= 0 || pointer && !r.Contains(p) {
			continue
		}
		if n := rank(string(layer.Anchor.ID())); n > best {
			best, index = n, i
		}
	}
	// A deeper candidate must first receive the real hit through its parents.
	if index < 0 || pointer && best != 0 {
		return false
	}
	id := h.layers[index].ID
	if pointer {
		if handle, err := h.ShowAt(id, p); err == nil {
			handle.entry.trackAnchor = true
		}
	} else {
		_, _ = h.Show(id)
	}
	return true
}
