// Package window runs a single retained element tree on a caller-owned window thread.
package window

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/runloop"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
)

// Only Wake may be called off the window thread. It must notify the event
// source without waiting for the UI thread or calling into the mailbox.
type platform interface {
	runloop.EventSource
	Wake() error
	FrameSize() (ui.Size, error)
	MeasureText(string, string, float32) (ui.Size, error)
	ShapeText(string, string, float32) (ui.TextGeometry, error)
	DrawFrame(ui.Color, []ui.PaintCommand, bool) (sdl3.FrameResult, error)
	SetTextInput(ui.TextInputIntent) error
	SyncTextInputArea(*ui.PaintContext) error
}

var _ platform = (*sdl3.Platform)(nil)

var errCloseRequested = errors.New("window: close requested")

type window struct {
	platform platform
	mailbox  *mailbox.Mailbox
	root     ui.Element
	router   ui.Router

	// eligible is an optional read-only predicate, set before run. The caller
	// supplies effective visibility and ancestor eligibility for registered IDs.
	// The retained tree still owns pointer hit testing.
	eligible func(ui.ID) bool
	targets  map[ui.ID]routeTarget

	ran         bool
	dirty       bool
	layoutDirty bool
	viewport    ui.Size
	pointerDown bool // An accepted native down still awaiting an up.
}

type routeTarget struct {
	element    ui.Element
	ineligible bool
}

// newWindow retains the caller's tree. The root owns descendant traversal for
// layout, paint, and hit testing; descendants that need router IDs must be
// supplied explicitly. The tree and its IDs remain fixed for this run.
func newWindow(p platform, root ui.Element, descendants ...ui.Element) (*window, error) {
	if isNil(p) {
		return nil, errors.New("window: missing platform")
	}
	w := &window{
		platform: p, root: root, dirty: true, layoutDirty: true,
		targets: make(map[ui.ID]routeTarget, 1+len(descendants)),
	}
	if err := w.register(root); err != nil {
		return nil, fmt.Errorf("window: register root: %w", err)
	}
	for _, element := range descendants {
		if err := w.register(element); err != nil {
			return nil, fmt.Errorf("window: register descendant: %w", err)
		}
	}
	w.mailbox = mailbox.New(p.Wake)
	return w, nil
}

func isNil(value any) bool {
	switch v := reflect.ValueOf(value); v.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

func (w *window) register(element ui.Element) error {
	if isNil(element) {
		return errors.New("nil element")
	}
	if err := w.router.Register(element); err != nil {
		return err
	}
	w.targets[element.ID()] = routeTarget{element: element}
	return nil
}

// Post schedules a mutation on the window thread. A successful callback
// invalidates layout and paint; a callback error terminates the run.
// Post and Close may be called concurrently, including from a callback.
func (w *window) Post(fn func() error) error {
	if fn == nil {
		return w.mailbox.Post(nil)
	}
	return w.mailbox.Post(func() error {
		if err := fn(); err != nil {
			return err
		}
		w.invalidate()
		w.reconcileInput()
		return nil
	})
}

// Close cancels unstarted callbacks and wakes the loop for a graceful exit.
// If waking fails, Close can be retried.
func (w *window) Close() error {
	return w.mailbox.Close()
}

// run runs once on the thread that owns the platform. It releases UI and
// native input state on exit, but platform teardown belongs to the caller.
func (w *window) run() (err error) {
	if w.ran {
		return errors.New("window: loop already run")
	}
	w.ran = true
	defer func() {
		w.mailbox.Stop()
		w.cancelPointer()
		w.router.Blur()
		err = errors.Join(err, w.syncTextInput(), w.syncTextInputArea(nil))
	}()

	w.reconcileInput()
	err = runloop.New(w.platform, w.routeNative).Run("window", runloop.Frame{
		Dirty: &w.dirty,
		Size:  w.frameSize,
		Draw:  w.draw,
	})
	if err == errCloseRequested {
		return nil
	}
	return err
}

func (w *window) invalidate() {
	w.dirty, w.layoutDirty = true, true
}

func (w *window) routeNative(result sdl3.EventResult) error {
	if result == (sdl3.EventResult{}) {
		return nil
	}
	if result.Wake {
		// SDL has already removed this notification. Work posted during
		// Drain can now enqueue another wake for the next batch.
		quit, err := w.mailbox.Drain()
		if err != nil {
			return fmt.Errorf("window: service wake: %w", err)
		}
		if quit {
			return errCloseRequested
		}
	}
	if result.FocusLost || result.CancelPointer {
		w.cancelPointer()
	}
	if result.GeometryChanged {
		w.invalidate()
	}
	if result.Redraw {
		w.dirty = true
	}

	if err := w.route(result.Event); err != nil {
		return err
	}
	// SDL can change native focus without a logical input event. In case of
	// focus loss, route its preedit cancellation before stopping the session.
	return w.syncTextInput()
}

func (w *window) route(event ui.Event) error {
	positional := false
	switch event.Type {
	case ui.EventNone:
		return nil
	case ui.EventPointerCancel:
		w.cancelPointer()
		return nil
	case ui.EventPointerMove, ui.EventPointerDown, ui.EventPointerUp, ui.EventMouseWheel:
		positional = true
		if w.layoutDirty {
			size, err := w.frameSize()
			if err != nil {
				return err
			}
			if size == (ui.Size{}) {
				return nil // No visible surface to hit-test.
			}
			if err := w.layout(size); err != nil {
				return err
			}
		}
	}

	w.reconcileInput()
	if positional {
		viewport := ui.Rect{Width: w.viewport.Width, Height: w.viewport.Height}
		dragMotion := event.Type == ui.EventPointerMove && w.pointerDown
		if !viewport.Contains(event.Pointer) && !dragMotion {
			if event.Type != ui.EventMouseWheel {
				w.cancelPointer()
			}
			return nil
		}
		if event.Target == "" {
			event.Target = w.root.ID()
		}
	}
	if event.Type == ui.EventPointerUp {
		// The standalone router accepts targeted releases without a press.
		// A native up must consume a down exactly once instead.
		if !w.pointerDown {
			return nil
		}
		w.pointerDown = false
	}
	if !w.targetEligible(event.Target) {
		if event.Type == ui.EventPointerDown || event.Type == ui.EventPointerUp {
			w.cancelPointer()
		}
		return nil
	}
	handled, err := w.router.Route(event)
	if err != nil {
		return fmt.Errorf("window: route event: %w", err)
	}
	if event.Type == ui.EventPointerDown {
		w.pointerDown = handled
		if !handled {
			w.router.Blur()
		}
	}
	w.invalidate()
	return nil
}

func (w *window) cancelPointer() {
	w.pointerDown = false
	w.router.CancelPointer()
	w.invalidate()
}

func (w *window) reconcileInput() {
	lostEligibility := false
	if w.eligible != nil {
		for id, target := range w.targets {
			ineligible := !w.eligible(id)
			if ineligible != target.ineligible {
				target.ineligible = ineligible
				w.targets[id] = target
				lostEligibility = lostEligibility || ineligible
			}
		}
	}
	// The router doesn't expose its press path. Cancel conservatively on
	// eligibility loss, not on ordinary events or a stable hidden panel.
	if lostEligibility || (w.pointerDown && w.focusIneligible()) {
		w.cancelPointer()
	}
	// Cancellation can run element handlers, so inspect the current focus
	// after it and before publishing the native text owner.
	if w.focusIneligible() {
		w.router.Blur()
		w.invalidate()
	}
}

func (w *window) targetEligible(id ui.ID) bool {
	_, registered := w.targets[id]
	return !registered || w.eligible == nil || w.eligible(id)
}

func (w *window) focusIneligible() bool {
	id := w.router.Focused()
	metadata, hasMetadata := w.targets[id].element.(ui.StateMetadataProvider)
	return !w.targetEligible(id) || (hasMetadata && metadata.StateMetadata().Disabled)
}

func (w *window) frameSize() (ui.Size, error) {
	size, err := w.platform.FrameSize()
	if err != nil {
		return ui.Size{}, fmt.Errorf("window: frame size: %w", err)
	}
	if size == (ui.Size{}) {
		w.cancelPointer()
	}
	return size, nil
}

func (w *window) layout(size ui.Size) error {
	if !w.layoutDirty && w.viewport == size {
		return nil
	}
	ctx := &ui.LayoutContext{Measure: w.platform.MeasureText, Shape: w.platform.ShapeText}
	if _, err := w.root.Layout(ctx, ui.Constraints{Min: size, Max: size}); err != nil {
		return fmt.Errorf("window: layout: %w", err)
	}
	w.viewport, w.layoutDirty = size, false
	return nil
}

func (w *window) draw(size ui.Size) (bool, error) {
	var frame *ui.PaintContext
	if size != (ui.Size{}) {
		if err := w.layout(size); err != nil {
			return false, err
		}
		ctx := ui.NewPaintContext(ui.Point{})
		ctx.SetClip(ui.Rect{Width: size.Width, Height: size.Height})
		w.root.Paint(ctx)
		result, err := w.platform.DrawFrame(ui.Color{A: 255}, ctx.Commands(), false)
		if err != nil {
			return false, fmt.Errorf("window: draw frame: %w", err)
		}
		if result.Presented {
			frame = ctx
		}
	}
	if err := w.syncTextInput(); err != nil {
		return false, err
	}
	return frame != nil, w.syncTextInputArea(frame)
}

func (w *window) syncTextInput() error {
	w.reconcileInput()
	if err := w.platform.SetTextInput(w.router.TextInput()); err != nil {
		return fmt.Errorf("window: sync text input: %w", err)
	}
	return nil
}

func (w *window) syncTextInputArea(frame *ui.PaintContext) error {
	if err := w.platform.SyncTextInputArea(frame); err != nil {
		return fmt.Errorf("window: sync text input area: %w", err)
	}
	return nil
}
