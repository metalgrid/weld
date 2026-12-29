package ui

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/ime"
	"github.com/metalgrid/weld/internal/mount"
)

// EventType identifies a platform-independent input event.
type EventType uint8

const (
	// EventNone marks an empty event.
	EventNone EventType = iota
	// EventPointerMove marks pointer movement.
	EventPointerMove
	// EventPointerDown marks a pointer button press.
	EventPointerDown
	// EventPointerUp marks a pointer button release.
	EventPointerUp
	// EventKeyDown marks a key press.
	EventKeyDown
	// EventKeyUp marks a key release.
	EventKeyUp
	// EventQuit marks a request to close the application.
	EventQuit
	// EventMouseWheel marks a mouse-wheel event.
	EventMouseWheel
	// EventTextInput carries committed text.
	EventTextInput
	// EventTextEditing carries uncommitted IME text. Empty text cancels preedit.
	EventTextEditing
	// EventPointerCancel abandons a pointer interaction without releasing it.
	EventPointerCancel
)

// TextInputMode describes the native text entry requested by a focused element.
type TextInputMode uint8

const (
	TextInputNone TextInputMode = iota
	TextInputText
	TextInputPassword
)

// TextInputIntent identifies the logical editor and its native text mode.
// Its owner need not be the focused event target.
type TextInputIntent struct {
	Owner ID
	Mode  TextInputMode
}

// TextInputProvider is an optional element capability. The context lets
// composite elements account for disabled parents or children.
type TextInputProvider interface {
	TextInputIntent(*EventContext) TextInputIntent
}

// Key identifies a logical key.
type Key string

// Event is a platform-independent input event.
type Event struct {
	Type    EventType
	Target  ID
	Pointer Point
	Wheel   Point
	Text    string
	Key     Key

	// EditStart and EditLength are the selection start and length for
	// EventTextEditing, in SDL UTF-8 character units (not bytes or graphemes).
	// Each is -1 when SDL does not provide it.
	EditStart  int32
	EditLength int32
}

type localTransfer = mount.Transfer[Router, ID]
type localFocusRevision = editor.FocusRevision
type localPointerCapture = editor.PointerCapture
type localHoverClear = editor.HoverClear[Router]

// Router registers elements and routes events by stable ID.
type Router struct {
	localTransfer
	localCancellation
	localEditorInput
	localFocusRevision
	localPointerCapture
	localHoverClear
	elements        map[ID]Element
	focused         ID
	hovered         Element
	press           *pointerPress
	pointerDown     bool // A down is pending even if no element accepted it.
	pointerCanceled bool
	disabled        map[ID]bool
	inputEligible   func(ID) bool
	stopped         bool
}

// pointerPress tracks the press owner and the elements that forwarded the down.
// Disabling any of them invalidates the gesture.
type pointerPress struct {
	owner                Element
	via                  *pointerPress
	localDown, routeDown Point // Keep both origins to avoid rounding a stationary release.
}

func (p *pointerPress) includes(id ID) bool {
	for ; p != nil; p = p.via {
		if p.owner.ID() == id {
			return true
		}
	}
	return false
}

// Register adds an element to the router.
func (r *Router) Register(element Element) error {
	if element == nil {
		return errors.New("ui: cannot register a nil element")
	}
	id := element.ID()
	if id == "" {
		return errors.New("ui: element ID must not be empty")
	}
	if r.elements == nil {
		r.localTransfer = (*Router).replace
		r.localHoverClear = (*Router).clearHover
		r.elements = make(map[ID]Element)
	}
	if _, exists := r.elements[id]; exists {
		return fmt.Errorf("ui: duplicate element ID %q", id)
	}
	r.elements[id] = element
	return nil
}

// replace runs only after discovery succeeds. Block reentrant routing while
// cleanup handlers can still see the old registration map.
func (r *Router) replace(next *Router) []ID {
	r.stopped = true
	r.CancelPointer()
	var retired []ID
	for id, old := range r.elements {
		old = routingTarget(old)
		if reflect.ValueOf(old).Kind() != reflect.Pointer || old != routingTarget(next.elements[id]) {
			retired = append(retired, id)
			if id == r.focused {
				r.Blur()
			}
			delete(r.disabled, id)
		}
	}
	next.focused = r.focused
	next.localFocusRevision = r.localFocusRevision
	next.disabled = r.disabled
	next.pointerCanceled = true
	*r = *next
	return retired
}

// Spacing changes layout without introducing a new routing identity.
func routingTarget(element Element) Element {
	for {
		wrapper, ok := element.(*Spaced)
		if !ok {
			return element
		}
		element = wrapper.element
	}
}

// Focus moves keyboard focus to a registered element.
func (r *Router) Focus(id ID) error {
	if r.stopped {
		return errors.New("ui: input router stopped")
	}
	element, exists := r.elements[id]
	if !exists {
		return fmt.Errorf("ui: unknown element ID %q", id)
	}
	if r.disabled[id] || isElementDisabled(element) {
		return fmt.Errorf("ui: cannot focus disabled element %q", id)
	}
	if r.inputEligible != nil && !r.inputEligible(id) {
		return fmt.Errorf("ui: cannot focus ineligible element %q", id)
	}
	previous := r.focused
	r.setFocused(id)
	// Make the new focus visible before clearing the old one. A composite
	// editor can then distinguish an internal handoff from ownership loss.
	r.updateState(id, func(metadata *StateMetadata) {
		metadata.Focus = true
	})
	if previous != id {
		r.updateState(previous, func(metadata *StateMetadata) {
			metadata.Focus = false
		})
	}
	return nil
}

func (r *Router) setFocused(id ID) {
	if r.focused != id {
		r.localFocusRevision++
		r.focused = id
	}
}

// Blur clears logical keyboard focus.
func (r *Router) Blur() {
	r.updateState(r.focused, func(metadata *StateMetadata) {
		metadata.Focus = false
	})
	r.setFocused("")
}

// TextInput returns the native text input intent of the focused enabled element.
func (r *Router) TextInput() TextInputIntent {
	if r.stopped {
		return TextInputIntent{}
	}
	element := r.elements[r.focused]
	context := &EventContext{router: r}
	if context.IsDisabled(element) {
		return TextInputIntent{}
	}
	if provider, ok := element.(TextInputProvider); ok {
		intent := provider.TextInputIntent(context)
		if r.inputEligible == nil || intent.Owner == "" || r.inputEligible(intent.Owner) {
			return intent
		}
	}
	return TextInputIntent{}
}

// Disabled reports a registered element's own disabled state, without the
// host's additional input eligibility rule. An unknown ID is not disabled.
func (r *Router) Disabled(id ID) bool {
	return r.disabled[id] || isElementDisabled(r.elements[id])
}

// SetDisabled changes whether an element suppresses input events.
func (r *Router) SetDisabled(id ID, disabled bool) error {
	if _, exists := r.elements[id]; !exists {
		return fmt.Errorf("ui: unknown element ID %q", id)
	}
	if r.disabled == nil {
		r.disabled = make(map[ID]bool)
	}
	r.disabled[id] = disabled
	if disabled {
		r.cancelDisabledPress()
		if r.hovered != nil && r.hovered.ID() == id {
			r.setHovered(nil)
		}
	}
	r.updateState(id, func(metadata *StateMetadata) {
		metadata.Disabled = disabled
		if disabled {
			metadata.Focus = false
		}
	})
	if disabled && r.focused == id {
		r.setFocused("")
	}
	return nil
}

// Focused returns the currently focused element ID.
func (r *Router) Focused() ID {
	return r.focused
}

// ReconcileInput applies the host's additional input eligibility rule without
// changing element metadata such as Disabled. The predicate must be read-only,
// accept IDs the host does not manage, and may be nil to remove the rule.
// The rule remains in effect for focus and dispatch, including nested dispatch.
//
// Each call clears at most one stale interaction. If changed is true, the
// host must refresh eligibility before calling again: cleanup can run element
// code that changes whether other interactions are still eligible. The
// second result reports whether a gesture was canceled without a replacement.
func (r *Router) ReconcileInput(eligible func(ID) bool) (changed, pointerCanceled bool) {
	r.inputEligible = eligible
	context := &EventContext{router: r}
	switch {
	case r.captureExpired() || r.hasDisabledPress():
		r.pointerCanceled = true
		r.cancelPress(r.press)
		// A reentrant handler can replace the canceled press.
		return true, r.press == nil || r.pointerCanceled
	case r.hovered != nil && context.IsDisabled(r.hovered):
		r.setHovered(nil)
	case r.focused != "" && context.IsDisabled(r.elements[r.focused]):
		r.Blur()
	default:
		return false, r.pointerCanceled
	}
	return true, r.pointerCanceled
}

func (r *Router) inputSuppressed(element Element, id ID) bool {
	if r.inputEligible == nil || r.inputEligible(id) {
		return false
	}
	// Spacing wrappers share the routing identity of the actual elements
	// they wrap. Unrelated owned parts may reuse the ID, but not the identity.
	for registered := r.elements[id]; registered != nil; {
		if reflect.TypeOf(registered) == reflect.TypeOf(element) &&
			(!reflect.ValueOf(element).Comparable() || !reflect.ValueOf(registered).Comparable() || registered == element) {
			return true
		}
		spaced, ok := registered.(*Spaced)
		if !ok {
			break
		}
		registered = spaced.element
	}
	return false
}

// CancelPointer clears pointer hover and press state without changing logical
// keyboard focus. Releases are ignored until the next pointer down.
func (r *Router) CancelPointer() {
	press := r.press
	r.pointerCanceled = true
	r.setHovered(nil)
	r.cancelPress(press)
}

// Stop ends input routing and clears pointer and keyboard state. It blocks
// new dispatch and focus before running cleanup handlers, but those handlers
// can still forward pointer cancellation through their EventContext.
func (r *Router) Stop() {
	if r.stopped {
		return
	}
	r.stopped = true
	r.pointerDown = false
	r.CancelPointer()
	r.Blur()
}

// Route delivers an event to its target or the focused element. Preedit goes
// only to the focused element. Pointer cancellation is router-wide. A release
// following a press can reach only the press owner. A captured gesture delivers
// motion and release directly using the owner's press-time coordinate space.
func (r *Router) Route(event Event) (bool, error) {
	r.localCancellation = ime.Cancellation{}
	input := r.localEditorInput
	r.localEditorInput = editor.Input{}
	if r.stopped {
		return false, nil
	}
	context := &EventContext{router: r, localEditorInput: input}
	if editor.Keys(context).Clipboard != nil {
		defer editor.ExpireClipboard(context)
	}
	press := r.press
	if event.Type == EventPointerMove || event.Type == EventPointerUp {
		if press != nil && r.localPointerCapture.Cursor != 0 && !r.captureExpired() {
			handled := r.routeCaptured(context, press, event)
			r.cancelExpiredCapture(press)
			r.localCancellation = context.localCancellation
			return handled, nil
		}
		r.cancelExpiredCapture(press)
		if r.press == press {
			r.cancelDisabledPress()
		}
		if r.press != nil && r.press != press {
			// A cancellation callback started a new gesture. This event
			// belonged to the old one and must not affect its replacement.
			return false, nil
		}
	}
	var rejectedRelease bool
	switch event.Type {
	case EventPointerCancel:
		r.CancelPointer()
		return true, nil
	case EventPointerDown:
		r.cancelPress(r.press)
		r.pointerCanceled = false
		r.pointerDown = true
		context.downOrigin = event.Pointer
		context.routingDown = true
		defer func() { context.routingDown = false }()
	case EventPointerUp:
		rejectedRelease = r.pointerDown && r.press == nil
		r.pointerDown = false
		context.press = r.press
		if press := r.press; press != nil {
			r.setActive(press.owner, false)
			if r.press != press {
				return false, nil
			}
			// A hit-tested release can miss the press owner. Cancel only
			// that gesture, not a new one started by a release callback.
			defer r.cancelPress(press)
		}
	}
	target := event.Target
	if target == "" {
		target = r.focused
	}
	element, exists := r.elements[target]
	if !exists {
		if event.Type == EventPointerMove {
			r.setHovered(nil)
		}
		if target == "" {
			return false, nil
		}
		return false, fmt.Errorf("ui: unknown event target %q", target)
	}
	if rejectedRelease {
		return false, nil
	}
	event.Target = target
	handled := r.handleEvent(context, element, event)
	r.localCancellation = context.localCancellation
	if event.Type == EventPointerDown {
		press = context.press
		if !handled {
			r.cancelPress(press)
			return false, nil
		}
	}
	r.cancelExpiredCapture(press)
	return handled, nil
}

func (r *Router) routeCaptured(context *EventContext, press *pointerPress, event Event) bool {
	if !r.pointerDown || r.pointerCanceled {
		return false
	}
	// Captured motion is not a hit test. Drop stale hover without claiming
	// the pointer is over the owner or sending motion to a sibling.
	r.setHovered(nil)
	if r.press != press || !r.pointerDown || r.pointerCanceled {
		return false
	}
	r.cancelDisabledPress()
	r.cancelExpiredCapture(press)
	if r.press != press {
		return false
	}
	if event.Type == EventPointerUp {
		r.pointerDown = false
		r.setActive(press.owner, false)
		// State updates can cancel the old press or start a new one.
		if r.press != press {
			return false
		}
		r.cancelDisabledPress()
		r.cancelExpiredCapture(press)
		if r.press != press {
			return false
		}
		r.press = nil
		r.localPointerCapture = editor.PointerCapture{}
	}
	context.press = press
	event.Target = press.owner.ID()
	event.Pointer.X = press.localDown.X + (event.Pointer.X - press.routeDown.X)
	event.Pointer.Y = press.localDown.Y + (event.Pointer.Y - press.routeDown.Y)
	return context.deliverEvent(press.owner, event, nil)
}

func (r *Router) handleEvent(context *EventContext, element Element, event Event) bool {
	if r.stopped {
		return false
	}
	id := element.ID()
	if context.IsDisabled(element) {
		if event.Type == EventPointerMove {
			r.setHovered(nil)
		}
		return false
	}
	switch event.Type {
	case EventTextEditing:
		if id != r.focused {
			return false
		}
	case EventPointerMove:
		r.setHovered(element)
	case EventPointerDown:
		parent := context.press
		if r.pointerCanceled || r.press != parent {
			return false
		}
		if parent != nil {
			r.setActive(parent.owner, false)
			// The setter can cancel the parent press or start a new one.
			if r.press != parent {
				return false
			}
		}
		press := &pointerPress{owner: element, via: parent}
		r.press, context.press = press, press
		r.setActive(element, true)
		if r.press != press {
			return false
		}
		if context.routingDown {
			var request editor.CaptureRequest
			handled := context.deliverEvent(element, event, &request)
			if handled && request.DescendantCurrent != nil && r.press != nil && r.press == context.press && r.press != press && r.localPointerCapture.Cursor != 0 {
				guard, previous := request.DescendantCurrent, r.localPointerCapture.Current
				r.localPointerCapture.Current = func() bool { return guard() && (previous == nil || previous()) }
			}
			if handled && request.Requested && r.press == press {
				shape := request.Cursor
				if shape == 0 {
					shape = editor.CaptureCursor(cursorFor(element, event.Pointer))
				}
				if r.press != press {
					return handled
				}
				r.localPointerCapture = editor.PointerCapture{Cursor: shape, Current: request.Current}
				press.localDown, press.routeDown = event.Pointer, context.downOrigin
			}
			return handled
		}
	case EventPointerUp:
		// An ancestor may forward the release, but a different hit must not
		// receive it. Retain the original path throughout nested dispatch.
		if r.pointerCanceled || (context.press != nil && !context.press.includes(id)) {
			return false
		}
		if r.press == context.press && context.CanActivatePointerRelease(id) {
			r.press = nil
		}
	}
	return context.deliverEvent(element, event, nil)
}

func (r *Router) cancelDisabledPress() {
	if r.hasDisabledPress() {
		r.CancelPointer()
	}
}

func (r *Router) hasDisabledPress() bool {
	context := &EventContext{router: r}
	for press := r.press; press != nil; press = press.via {
		if context.IsDisabled(press.owner) {
			return true
		}
	}
	return false
}

func (r *Router) captureExpired() bool {
	return r.localPointerCapture.Cursor != 0 && editor.CapturedCursor(r) == 0
}

func (r *Router) cancelExpiredCapture(press *pointerPress) {
	if r.press == press && r.captureExpired() {
		// Do not let a release from this gesture activate the hit target
		// once capture stops routing to the original owner.
		r.pointerCanceled = true
		r.cancelPress(press)
	}
}

func (r *Router) cancelPress(press *pointerPress) {
	if press == nil || r.press != press {
		return
	}
	r.press = nil
	r.localPointerCapture = editor.PointerCapture{}
	r.setActive(press.owner, false)
	id := press.owner.ID()
	if r.press.includes(id) {
		// The setter started a new gesture on this path. An old cancel
		// could clear selection or activation that now belongs to it.
		return
	}
	// Cleanup must reach the press owner even when it is now disabled or
	// no longer hit by the pointer.
	press.owner.HandleEvent(&EventContext{router: r}, Event{Type: EventPointerCancel, Target: id})
}

func (r *Router) clearHover() bool {
	if r.hovered == nil {
		return false
	}
	r.setHovered(nil)
	return true
}

func (r *Router) setHovered(element Element) {
	previous := r.hovered
	r.hovered = nil
	r.updateElementState(previous, func(metadata *StateMetadata) {
		metadata.Hover = false
	})
	if element != nil {
		r.hovered = element
		r.updateElementState(element, func(metadata *StateMetadata) {
			metadata.Hover = true
		})
	}
}

func (r *Router) setActive(element Element, active bool) {
	r.updateElementState(element, func(metadata *StateMetadata) {
		metadata.Active = active
	})
}

func (r *Router) updateState(id ID, update func(*StateMetadata)) {
	element, exists := r.elements[id]
	if !exists {
		return
	}
	r.updateElementState(element, update)
}

func (r *Router) updateElementState(element Element, update func(*StateMetadata)) {
	if element == nil {
		return
	}
	provider, ok := element.(StateMetadataProvider)
	if !ok {
		return
	}
	setter, ok := element.(StateMetadataSetter)
	if !ok {
		return
	}
	metadata := provider.StateMetadata()
	update(&metadata)
	setter.SetStateMetadata(metadata)
}
