package ui

import (
	"errors"
	"fmt"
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

// Router registers elements and routes events by stable ID.
type Router struct {
	elements        map[ID]Element
	focused         ID
	hovered         Element
	press           *pointerPress
	pointerCanceled bool
	disabled        map[ID]bool
}

// pointerPress tracks the press owner and the elements that forwarded the down.
// Disabling any of them invalidates the gesture.
type pointerPress struct {
	owner Element
	via   *pointerPress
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
		r.elements = make(map[ID]Element)
	}
	if _, exists := r.elements[id]; exists {
		return fmt.Errorf("ui: duplicate element ID %q", id)
	}
	r.elements[id] = element
	return nil
}

// Focus moves keyboard focus to a registered element.
func (r *Router) Focus(id ID) error {
	element, exists := r.elements[id]
	if !exists {
		return fmt.Errorf("ui: unknown element ID %q", id)
	}
	if r.disabled[id] || isElementDisabled(element) {
		return fmt.Errorf("ui: cannot focus disabled element %q", id)
	}
	previous := r.focused
	r.focused = id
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

// Blur clears logical keyboard focus.
func (r *Router) Blur() {
	r.updateState(r.focused, func(metadata *StateMetadata) {
		metadata.Focus = false
	})
	r.focused = ""
}

// TextInput returns the native text input intent of the focused enabled element.
func (r *Router) TextInput() TextInputIntent {
	element := r.elements[r.focused]
	context := &EventContext{router: r}
	if context.IsDisabled(element) {
		return TextInputIntent{}
	}
	if provider, ok := element.(TextInputProvider); ok {
		return provider.TextInputIntent(context)
	}
	return TextInputIntent{}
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
		r.focused = ""
	}
	return nil
}

// Focused returns the currently focused element ID.
func (r *Router) Focused() ID {
	return r.focused
}

// CancelPointer clears pointer hover and press state without changing logical
// keyboard focus. Releases are ignored until the next pointer down.
func (r *Router) CancelPointer() {
	r.pointerCanceled = true
	r.setHovered(nil)
	r.cancelPress(r.press)
}

// Route delivers an event to its target or the focused element. Preedit goes
// only to the focused element. Pointer cancellation is router-wide.
func (r *Router) Route(event Event) (bool, error) {
	switch event.Type {
	case EventPointerCancel:
		r.CancelPointer()
		return true, nil
	case EventPointerDown:
		r.cancelPress(r.press)
		r.pointerCanceled = false
	case EventPointerMove:
		r.cancelDisabledPress()
	case EventPointerUp:
		r.cancelDisabledPress()
		if press := r.press; press != nil {
			r.setActive(press.owner, false)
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
	event.Target = target
	return r.handleEvent(element, event), nil
}

func (r *Router) handleEvent(element Element, event Event) bool {
	id := element.ID()
	context := &EventContext{router: r}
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
		if r.pointerCanceled {
			return false
		}
		if r.press != nil {
			r.setActive(r.press.owner, false)
		}
		r.press = &pointerPress{owner: element, via: r.press}
		r.setActive(element, true)
	case EventPointerUp:
		if r.pointerCanceled {
			return false
		}
		if r.press != nil && r.press.owner.ID() == id {
			r.press = nil
		}
	}
	return element.HandleEvent(context, event)
}

func (r *Router) cancelDisabledPress() {
	context := &EventContext{router: r}
	for press := r.press; press != nil; press = press.via {
		if context.IsDisabled(press.owner) {
			r.CancelPointer()
			return
		}
	}
}

func (r *Router) cancelPress(press *pointerPress) {
	if press == nil || r.press != press {
		return
	}
	r.press = nil
	r.setActive(press.owner, false)
	// Cleanup must reach the press owner even when it is now disabled or
	// no longer hit by the pointer.
	press.owner.HandleEvent(&EventContext{router: r}, Event{Type: EventPointerCancel, Target: press.owner.ID()})
}

func (r *Router) setHovered(element Element) {
	r.updateElementState(r.hovered, func(metadata *StateMetadata) {
		metadata.Hover = false
	})
	r.hovered = element
	r.updateElementState(element, func(metadata *StateMetadata) {
		metadata.Hover = true
	})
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
