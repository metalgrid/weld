package widget

import (
	"fmt"
	"slices"

	"github.com/metalgrid/weld/internal/overlay"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

// Overlay declares a layer and its dismissal policy. Its ID is local to the host.
type Overlay struct {
	ID           ui.ID
	Content      ui.Element
	InitialFocus ui.ID
	Anchor       *Anchor
	Context      bool // Enable right-click and keyboard context gestures on Anchor.
	CanDismiss   func() bool
	OnDismiss    func()
}

type localOverlay = overlay.Slot

// OverlayHost retains a fixed set of window-root children and stacks open layers.
type OverlayHost struct {
	transitionPaint presentation.Binding
	localOverlay
	localViewport
	styleMetadata
	id             ui.ID
	base           ui.Element
	layers         []Overlay
	stack          []*overlayEntry
	contextBounds  []ui.Rect
	size, baseSize ui.Size
}

// overlayEntry identifies one opening, not just its declared layer. Clearing
// host invalidates all handles to that opening without retaining the host.
type overlayEntry struct {
	scope           overlay.Scope
	host            *OverlayHost
	layerIndex      int
	point           *ui.Point // When set, this overrides the declared anchor.
	checkingDismiss bool
	size            ui.Size
	rect, hit       ui.Rect
	anchorMissing   bool
	trackAnchor     bool
}

// OverlayHandle refers to one opening of a layer. Use it on the UI thread.
type OverlayHandle struct {
	entry *overlayEntry
}

// Anchor provides a retained placement reference for an overlay.
type Anchor struct {
	styleMetadata
	localViewport
	size  ui.Size
	id    ui.ID
	child ui.Element
}

// NewAnchor associates a placement reference with a retained child.
func NewAnchor(id ui.ID, child ui.Element) *Anchor {
	a := &Anchor{id: id, child: child, styleMetadata: styleMetadata{typeName: "anchor"}}
	viewport.BindHit(&a.localViewport, func(p ui.Point) (ui.Element, ui.Point) {
		if (ui.Rect{Width: a.size.Width, Height: a.size.Height}).Contains(p) {
			return a.child, p
		}
		return nil, p
	})
	return a
}

// ID returns the anchor's stable element ID.
func (a *Anchor) ID() ui.ID { return a.id }

// NewOverlayHost declares the base and layers once, all layers initially closed.
func NewOverlayHost(id ui.ID, base ui.Element, layers ...Overlay) *OverlayHost {
	h := &OverlayHost{id: id, base: base, layers: slices.Clone(layers), styleMetadata: styleMetadata{typeName: "overlay-host", defaultStyle: DefaultStyle()}}
	viewport.BindHit(&h.localViewport, func(p ui.Point) (ui.Element, ui.Point) { return h.hit(h.top(), p) })
	overlay.Bind(&h.localOverlay, func() { h.dismiss(h.top()) }, h.retireOverlays, h.retireMissing)
	for _, layer := range h.layers {
		if layer.Context && layer.Anchor != nil {
			h.contextBounds = make([]ui.Rect, len(h.layers))
			overlay.BindContext(&h.localOverlay, h.openContext)
			break
		}
	}
	return h
}

// ID returns the host's stable element ID.
func (h *OverlayHost) ID() ui.ID { return h.id }

// Only dialogs dim the window. An explicit transparent fill disables dimming.
func (h *OverlayHost) backdrop() ui.Color {
	if b := h.hostBinding; b != nil {
		binding, _ := b.frame().Lookup(b.key, h.interactionState())
		part := newPartColors(binding.WithSamples(h.transitionPaint), "backdrop")
		if part.hasFill {
			return part.fill
		}
	}
	return ui.Color{A: 96}
}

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
	if id == "" {
		return nil, fmt.Errorf("widget: empty overlay ID")
	}
	if point != nil && (!finiteDimension(point.X) || !finiteDimension(point.Y)) {
		return nil, fmt.Errorf("widget: overlay point must be finite")
	}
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

	entry := &overlayEntry{host: h, layerIndex: index, point: point}
	entry.scope.Initial = string(h.layers[index].InitialFocus)
	h.stack = append(h.stack, entry)
	handle := &OverlayHandle{entry: entry}
	if content, ok := h.layers[index].Content.(interface{ bindOpening(*OverlayHandle) }); ok {
		content.bindOpening(handle)
	}
	overlay.Change(&h.localOverlay, &entry.scope)
	return handle, nil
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
	if previousTop == entry {
		var scope *overlay.Scope
		if top := h.top(); top != nil {
			scope = &top.scope
		}
		overlay.Change(&h.localOverlay, scope)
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
