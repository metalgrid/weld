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
	elements map[ID]Element
	focused  ID
	hovered  Element
	active   Element
	disabled map[ID]bool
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

// Route delivers an event to its target or the focused element.
// Preedit events are only delivered to the focused element.
func (r *Router) Route(event Event) (bool, error) {
	target := event.Target
	if target == "" {
		target = r.focused
	}
	if target == "" {
		r.trackUnroutedPointerEvent(event)
		return false, nil
	}
	element, exists := r.elements[target]
	if !exists {
		r.trackUnroutedPointerEvent(event)
		return false, fmt.Errorf("ui: unknown event target %q", target)
	}
	event.Target = target
	return r.handleEvent(element, event), nil
}

func (r *Router) trackUnroutedPointerEvent(event Event) {
	switch event.Type {
	case EventPointerMove:
		r.setHovered(nil)
	case EventPointerDown, EventPointerUp:
		r.setActive(nil)
	}
}

func (r *Router) handleEvent(element Element, event Event) bool {
	id := element.ID()
	if event.Type == EventTextEditing && id != r.focused {
		return false
	}
	switch event.Type {
	case EventPointerMove:
		r.setHovered(element)
	case EventPointerDown:
		r.setActive(element)
	case EventPointerUp:
		r.setActive(nil)
	}
	if r.disabled[id] || isElementDisabled(element) {
		return false
	}
	return element.HandleEvent(&EventContext{router: r}, event)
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

func (r *Router) setActive(element Element) {
	r.updateElementState(r.active, func(metadata *StateMetadata) {
		metadata.Active = false
	})
	r.active = element
	if element != nil {
		r.updateElementState(element, func(metadata *StateMetadata) {
			metadata.Active = true
		})
	}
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
