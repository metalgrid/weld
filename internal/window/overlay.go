package window

import (
	"errors"

	"github.com/metalgrid/weld/internal/overlay"
	"github.com/metalgrid/weld/ui"
)

// Keep the last reconciled scope, not a list of transitions. A callback can
// open and close several layers before the window receives another event.
type overlayState struct {
	host     *overlay.Slot
	active   *overlay.Scope
	base     overlay.Scope
	revision uint64
	pending  bool
}

func (w *window) validateOverlayOwner(root ui.Element) error {
	if next := overlay.Of(root); next != w.layers.host && overlay.Mounted(next) {
		return errors.New("window: overlay host belongs to another window")
	}
	return nil
}

func (w *window) mountOverlays(root ui.Element) {
	next := overlay.Of(root)
	if w.layers.host == next {
		return
	}
	overlay.Retire(w.layers.host)
	w.layers = overlayState{host: next}
	overlay.Mount(next, w.invalidate)
}

// prepareFrame resolves projected anchors without publishing speculative
// bounds. Dismissal callbacks run after paint and may open another layer.
func (w *window) prepareFrame(size ui.Size, collectBounds bool) (*ui.PaintContext, string, uint64, error) {
	for range maxInputCleanupPasses {
		if err := w.layout(size); err != nil {
			return nil, "", 0, err
		}
		w.revealFocus()
		ctx := ui.NewPaintContext(ui.Point{})
		ctx.SetClip(ui.Rect{Width: size.Width, Height: size.Height})
		if collectBounds {
			ctx.EnableAccessibilityBounds()
		}
		owner, revision := w.paintRoot(ctx)
		if !overlay.RetireMissing(w.layers.host) {
			return ctx, owner, revision, nil
		}
		w.invalidate()
		if !w.mailbox.Claim() {
			return nil, "", 0, nil
		}
		if err := w.syncTextInput(); err != nil {
			return nil, "", 0, err
		}
	}
	return nil, "", 0, errors.New("window: overlay placement did not settle")
}

func (w *window) dismissLayer()         { overlay.Dismiss(w.layers.host) }
func (w *window) modal() bool           { return overlay.Current(w.layers.host) != nil }
func (w *window) layerRevision() uint64 { return overlay.Revision(w.layers.host) }

func (s *overlayState) scope() *overlay.Scope {
	if s.active != nil {
		return s.active
	}
	return &s.base
}

// A covered control can lose focus during router reconciliation. Save its
// identity before changing eligibility. Never restore an old native IME session.
func (w *window) changeLayer() error {
	s := &w.layers
	// A cancellation callback can open another layer before the intermediate
	// scope ever receives focus. Keep its saved target in that case.
	if !s.pending {
		s.scope().Saved = string(w.router.Focused())
	}
	s.revision = w.layerRevision()
	s.active = overlay.Current(s.host)
	s.pending = true
	// A posted callback can change layers between a press and its repeat.
	w.heldActivation = activationKeys{enter: true, escape: true, space: true}
	if w.preeditHandled && w.preeditOwner != "" && w.router.TextInput().Owner == w.preeditOwner {
		if _, err := w.router.Route(ui.Event{Type: ui.EventTextEditing, EditStart: -1, EditLength: -1}); err != nil {
			return err
		}
	}
	w.cancelPointer()
	w.router.Blur()
	if w.caretOwner != "" || w.preeditOwner != "" {
		if err := w.setTextInput(ui.TextInputIntent{}); err != nil {
			return err
		}
	}
	return w.retireTreeAccessibility()
}

func (w *window) focusLayer() error {
	s := &w.layers
	s.pending = false
	scope := s.scope()
	for _, id := range []ui.ID{ui.ID(scope.Saved), ui.ID(scope.Initial)} {
		if id == "" || id == w.root.ID() {
			continue
		}
		if _, ok := w.input.ids[id]; ok && w.targetEligible(id) && w.router.Focus(id) == nil {
			return nil
		}
	}
	if s.active != nil {
		return w.moveTabFocus(false)
	}
	return nil
}
