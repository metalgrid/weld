package ui

import (
	"errors"
	"unicode/utf8"
)

// TextMeasurer returns the size required to draw text in the requested font and size.
type TextMeasurer func(text, fontPath string, fontSize float32) (Size, error)

// LayoutContext carries child elements, style rules, and text services
// needed during layout. A nil context uses deterministic metrics so widgets can
// still be layout-tested without a platform text service.
type LayoutContext struct {
	Children   []Element
	Measure    TextMeasurer
	Shape      TextShaper
	StyleSheet *StyleSheet
}

// MeasureText uses the configured measurer when available. A nil context or
// measurer falls back to deterministic metrics rather than failing layout.
func (c *LayoutContext) MeasureText(text, fontPath string, fontSize float32) (Size, error) {
	if c == nil || c.Measure == nil {
		return Size{
			Width:  float32(utf8.RuneCountInString(text)) * fontSize * 0.6,
			Height: fontSize * 1.2,
		}, nil
	}
	return c.Measure(text, fontPath, fontSize)
}

// ShapeText returns native text geometry when a shaper is configured. Without
// one, it returns ErrTextShapeUnsupported rather than inventing cluster stops.
func (c *LayoutContext) ShapeText(text, fontPath string, fontSize float32) (TextGeometry, error) {
	if c == nil || c.Shape == nil {
		return TextGeometry{}, ErrTextShapeUnsupported
	}
	return c.Shape(text, fontPath, fontSize)
}

// ResolveStyle applies defaults before stylesheet and inline declarations so
// inline styles take precedence. Invalid declarations are returned to the
// caller instead of being silently ignored.
func (c *LayoutContext) ResolveStyle(element Element, defaults StyleDeclarations) (StyleDeclarations, error) {
	var sheet *StyleSheet
	if c != nil {
		sheet = c.StyleSheet
	}
	inline := ""
	if provider, ok := element.(InlineStyleProvider); ok {
		inline = provider.InlineStyle()
	}
	return sheet.Resolve(element, defaults, inline)
}

// EventContext delivers events while preserving router focus and disabled-state
// policy. Without a router, it still updates interaction metadata and invokes
// the element directly.
type EventContext struct {
	router *Router
	press  *pointerPress // The press path for this dispatch, not a later reentrant gesture.
}

// Focus returns an error when the router is absent or the ID is not registered,
// allowing callers to reject input instead of silently focusing nothing.
func (c *EventContext) Focus(id ID) error {
	if c == nil || c.router == nil {
		return errors.New("ui: event context has no router")
	}
	return c.router.Focus(id)
}

// IsDisabled treats nil and router-suppressed elements as disabled so callers
// can avoid delivering events to invalid targets.
func (c *EventContext) IsDisabled(element Element) bool {
	if element == nil {
		return true
	}
	if c != nil && c.router != nil {
		id := element.ID()
		if c.router.disabled[id] || c.router.inputSuppressed(element, id) {
			return true
		}
	}
	return isElementDisabled(element)
}

// CanActivatePointerRelease reports whether a release may activate id. A
// container that also handles releases itself must check this after trying to
// forward the event. Standalone releases have no press owner to match.
func (c *EventContext) CanActivatePointerRelease(id ID) bool {
	return c == nil || c.press == nil || c.press.owner.ID() == id
}

// HandleEvent returns false for nil or disabled elements, except that pointer
// cancellation reaches disabled elements so they can discard gesture state.
// A router tracks ordinary pointer events across nested handlers.
func (c *EventContext) HandleEvent(element Element, event Event) bool {
	return c.handleEvent(element, event)
}

func (c *EventContext) handleEvent(element Element, event Event) bool {
	if element == nil {
		return false
	}
	if c != nil && c.router != nil && event.Type != EventPointerCancel {
		return c.router.handleEvent(c, element, event)
	}
	c.updateElementInteraction(element, event)
	if event.Type != EventPointerCancel && isElementDisabled(element) {
		return false
	}
	return element.HandleEvent(c, event)
}

func isElementDisabled(element Element) bool {
	provider, ok := element.(StateMetadataProvider)
	return ok && provider.StateMetadata().Disabled
}

func (c *EventContext) updateElementInteraction(element Element, event Event) {
	provider, ok := element.(StateMetadataProvider)
	if !ok {
		return
	}
	setter, ok := element.(StateMetadataSetter)
	if !ok {
		return
	}
	metadata := provider.StateMetadata()
	switch event.Type {
	case EventPointerMove:
		metadata.Hover = true
	case EventPointerDown:
		metadata.Hover = true
		metadata.Active = true
	case EventPointerUp:
		metadata.Active = false
	case EventPointerCancel:
		metadata.Active = false
		metadata.Hover = false
	}
	setter.SetStateMetadata(metadata)
}
