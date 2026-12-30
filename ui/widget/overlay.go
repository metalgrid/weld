package widget

import (
	"fmt"
	"slices"

	"github.com/metalgrid/weld/ui"
)

// Overlay declares a layer and its dismissal policy. Its ID is local to the host.
type Overlay struct {
	ID           ui.ID
	Content      ui.Element
	InitialFocus ui.ID
	Anchor       *Anchor
	CanDismiss   func() bool
	OnDismiss    func()
}

// OverlayHost retains a fixed set of window-root children and stacks open layers.
type OverlayHost struct {
	styleMetadata
	id     ui.ID
	base   ui.Element
	layers []Overlay
	stack  []*overlayEntry

	// stackChanged observes committed changes before OnDismiss runs.
	stackChanged func(overlayStackChange)
}

// overlayEntry identifies one opening, not just its declared layer. Clearing
// host invalidates all handles to that opening without retaining the host.
type overlayEntry struct {
	host            *OverlayHost
	layerIndex      int
	point           *ui.Point // When set, this overrides the declared anchor.
	checkingDismiss bool
}

// overlayStackChange describes the input scope transition. An opening has no
// closed entry; removing a covered entry leaves the top unchanged.
type overlayStackChange struct {
	previousTop *overlayEntry
	currentTop  *overlayEntry
	closed      *overlayEntry
}

// OverlayHandle refers to one opening of a layer. Use it on the UI thread.
type OverlayHandle struct {
	entry *overlayEntry
}

// Anchor provides a retained placement reference for an overlay.
type Anchor struct {
	styleMetadata
	id    ui.ID
	child ui.Element
}

// NewAnchor associates a placement reference with a retained child.
func NewAnchor(id ui.ID, child ui.Element) *Anchor {
	return &Anchor{id: id, child: child, typeName: "anchor"}
}

// ID returns the anchor's stable element ID.
func (a *Anchor) ID() ui.ID { return a.id }

// NewOverlayHost declares the base and layers once, all layers initially closed.
func NewOverlayHost(id ui.ID, base ui.Element, layers ...Overlay) *OverlayHost {
	return &OverlayHost{id: id, base: base, layers: slices.Clone(layers), typeName: "overlay-host"}
}

// ID returns the host's stable element ID.
func (h *OverlayHost) ID() ui.ID { return h.id }

// InputChildren visits the base and declared layer content in stable order.
// Only the active input subtree is visible to the router.
func (h *OverlayHost) InputChildren(yield func(ui.Element, bool) bool) {
	top := h.top()
	if h.base != nil && !yield(h.base, top == nil) {
		return
	}
	for i, layer := range h.layers {
		if layer.Content != nil && !yield(layer.Content, top != nil && top.layerIndex == i) {
			return
		}
	}
}

// Show opens a declared layer with its default placement. Call it on the UI
// thread, not during layout or paint.
func (h *OverlayHost) Show(id ui.ID) (*OverlayHandle, error) {
	return h.show(id, nil)
}

// ShowAt opens a declared layer at a window-local logical point. Call it on
// the UI thread, not during layout or paint.
func (h *OverlayHost) ShowAt(id ui.ID, point ui.Point) (*OverlayHandle, error) {
	return h.show(id, new(point))
}

func (h *OverlayHost) show(id ui.ID, point *ui.Point) (*OverlayHandle, error) {
	index := -1
	for i, layer := range h.layers {
		if layer.ID == id {
			if index != -1 {
				return nil, fmt.Errorf("widget: duplicate overlay ID %q", id)
			}
			index = i
		}
	}
	if index == -1 {
		return nil, fmt.Errorf("widget: unknown overlay %q", id)
	}
	if h.layers[index].Content == nil {
		return nil, fmt.Errorf("widget: overlay %q has no content", id)
	}
	for _, entry := range h.stack {
		if entry.layerIndex == index {
			return nil, fmt.Errorf("widget: overlay %q is already open", id)
		}
	}

	previousTop := h.top()
	entry := &overlayEntry{host: h, layerIndex: index, point: point}
	h.stack = append(h.stack, entry)
	if h.stackChanged != nil {
		h.stackChanged(overlayStackChange{previousTop: previousTop, currentTop: entry})
	}
	return &OverlayHandle{entry: entry}, nil
}

// Open reports whether this opening is still live, even when it is covered.
func (handle *OverlayHandle) Open() bool {
	return handle != nil && handle.entry != nil && handle.entry.host != nil
}

// Close closes this opening only if it is on top, bypassing CanDismiss.
func (handle *OverlayHandle) Close() bool {
	if !handle.Open() || handle.entry.host.top() != handle.entry {
		return false
	}
	return handle.entry.host.closeEntry(handle.entry)
}

func (h *OverlayHost) top() *overlayEntry {
	if len(h.stack) == 0 {
		return nil
	}
	return h.stack[len(h.stack)-1]
}

// dismiss applies the user dismissal guard to the captured top entry. Its
// return value reports closure, not whether the initiating event was consumed.
func (h *OverlayHost) dismiss(entry *overlayEntry) bool {
	if entry == nil || h.top() != entry || entry.checkingDismiss {
		return false
	}
	if guard := h.layers[entry.layerIndex].CanDismiss; guard != nil {
		entry.checkingDismiss = true
		defer func() { entry.checkingDismiss = false }()
		if !guard() || h.top() != entry {
			return false
		}
	}
	return h.closeEntry(entry)
}

// closeEntry removes the exact opening and bypasses the guard. Anchor cleanup
// can remove covered entries too; public Close and guarded dismissal cannot.
func (h *OverlayHost) closeEntry(entry *overlayEntry) bool {
	index := slices.Index(h.stack, entry)
	if index == -1 {
		return false
	}
	previousTop := h.top()
	onDismiss := h.layers[entry.layerIndex].OnDismiss
	h.stack = slices.Delete(h.stack, index, index+1)
	entry.host = nil
	if h.stackChanged != nil {
		h.stackChanged(overlayStackChange{previousTop: previousTop, currentTop: h.top(), closed: entry})
	}
	if onDismiss != nil {
		onDismiss()
	}
	return true
}

// retireOverlays tears down every opening on removal or shutdown without
// running a guard, reporting a transition, or calling OnDismiss.
func (h *OverlayHost) retireOverlays() {
	for _, entry := range h.stack {
		entry.host = nil
	}
	h.stack = nil
}
