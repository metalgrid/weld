package ui

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/overlay"
	"github.com/metalgrid/weld/internal/tablesem"
	"github.com/metalgrid/weld/internal/viewport"
)

// Edges describes space on four sides of an element.
type Edges struct {
	Top    float32
	Right  float32
	Bottom float32
	Left   float32
}

// Horizontal returns the combined left and right space.
func (e Edges) Horizontal() float32 {
	return e.Left + e.Right
}

// Vertical returns the combined top and bottom space.
func (e Edges) Vertical() float32 {
	return e.Top + e.Bottom
}

// Add combines two edge values.
func (e Edges) Add(other Edges) Edges {
	return Edges{
		Top:    e.Top + other.Top,
		Right:  e.Right + other.Right,
		Bottom: e.Bottom + other.Bottom,
		Left:   e.Left + other.Left,
	}
}

// Subtract removes another edge value.
func (e Edges) Subtract(other Edges) Edges {
	return Edges{
		Top:    e.Top - other.Top,
		Right:  e.Right - other.Right,
		Bottom: e.Bottom - other.Bottom,
		Left:   e.Left - other.Left,
	}
}

// Validate rejects negative edge values.
func (e Edges) Validate() error {
	var errs []error
	if e.Top < 0 {
		errs = append(errs, errors.New("ui: top edge must not be negative"))
	}
	if e.Right < 0 {
		errs = append(errs, errors.New("ui: right edge must not be negative"))
	}
	if e.Bottom < 0 {
		errs = append(errs, errors.New("ui: bottom edge must not be negative"))
	}
	if e.Left < 0 {
		errs = append(errs, errors.New("ui: left edge must not be negative"))
	}
	return errors.Join(errs...)
}

type localOverlay = overlay.Slot
type localMultiline = editor.Multiline
type localTableAccess = tablesem.Slot

// Spaced wraps an element with padding and margin.
type Spaced struct {
	localViewport
	*localTableAccess
	*localOverlay
	*localMultiline
	element   Element
	padding   Edges
	margin    Edges
	childRect Rect
}

// NewSpaced creates a padding and margin wrapper. A typed nil is treated as
// a missing element, just like nil.
func NewSpaced(element Element, padding, margin Edges) *Spaced {
	switch value := reflect.ValueOf(element); value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		if value.IsNil() {
			element = nil
		}
	}
	s := &Spaced{element: element, localOverlay: overlay.Of(element), padding: padding, margin: margin, localTableAccess: tablesem.Of(element), localMultiline: editor.Lines(element)}
	viewport.Bind(&s.localViewport, s.revealChild, s.viewportKey)
	viewport.BindHit(&s.localViewport, s.pointerChild)
	return s
}

// ID returns the wrapped element identifier.
func (s *Spaced) ID() ID {
	if s.element == nil {
		return ""
	}
	return s.element.ID()
}

// InputChildren forwards traversal through the wrapper, which shares its
// element's routing ID.
func (s *Spaced) InputChildren(yield func(Element, bool) bool) {
	if provider, ok := s.element.(InputChildrenProvider); ok {
		provider.InputChildren(yield)
	}
}

// TabStop reports whether the wrapped element participates in keyboard focus traversal.
func (s *Spaced) TabStop() bool {
	if s == nil {
		return false
	}
	stop, ok := s.element.(TabStop)
	return ok && stop.TabStop()
}

// TextInputIntent forwards the wrapped element's native text input request.
func (s *Spaced) TextInputIntent(context *EventContext) TextInputIntent {
	if provider, ok := s.element.(TextInputProvider); ok {
		return provider.TextInputIntent(context)
	}
	return TextInputIntent{}
}

// StateMetadata returns the wrapped element's interaction state.
func (s *Spaced) StateMetadata() StateMetadata {
	if s == nil || s.element == nil {
		return StateMetadata{}
	}
	if provider, ok := s.element.(StateMetadataProvider); ok {
		return provider.StateMetadata()
	}
	return StateMetadata{}
}

// SetStateMetadata forwards interaction state to the wrapped element.
func (s *Spaced) SetStateMetadata(metadata StateMetadata) {
	if s == nil || s.element == nil {
		return
	}
	if setter, ok := s.element.(StateMetadataSetter); ok {
		setter.SetStateMetadata(metadata)
	}
}

// Layout applies margin and padding around the wrapped element.
func (s *Spaced) Layout(context *LayoutContext, constraints Constraints) (Size, error) {
	if s.element == nil {
		return Size{}, errors.New("ui: cannot layout a nil spaced element")
	}
	if err := errors.Join(s.padding.Validate(), s.margin.Validate()); err != nil {
		return Size{}, err
	}
	inner := constraints
	inner.Min = Size{
		Width:  max(0, constraints.Min.Width-s.margin.Horizontal()-s.padding.Horizontal()),
		Height: max(0, constraints.Min.Height-s.margin.Vertical()-s.padding.Vertical()),
	}
	inner.Max = Size{
		Width:  max(0, constraints.Max.Width-s.margin.Horizontal()-s.padding.Horizontal()),
		Height: max(0, constraints.Max.Height-s.margin.Vertical()-s.padding.Vertical()),
	}
	content, err := s.element.Layout(context, inner)
	if err != nil {
		return Size{}, fmt.Errorf("ui: layout spaced element %q: %w", s.element.ID(), err)
	}
	content = content.Constrain(inner)
	s.childRect = Rect{
		X:      s.margin.Left + s.padding.Left,
		Y:      s.margin.Top + s.padding.Top,
		Width:  content.Width,
		Height: content.Height,
	}
	outer := Size{
		Width:  content.Width + s.padding.Horizontal() + s.margin.Horizontal(),
		Height: content.Height + s.padding.Vertical() + s.margin.Vertical(),
	}
	return outer.Constrain(constraints), nil
}

// Paint paints the wrapped element inside its padding.
func (s *Spaced) Paint(context *PaintContext) {
	childContext := context.Child(Point{X: s.childRect.X, Y: s.childRect.Y})
	s.element.Paint(childContext)
	context.Append(childContext.commands)
}

// HandleEvent translates the pointer into the wrapped element coordinates.
func (s *Spaced) HandleEvent(context *EventContext, event Event) bool {
	event.Pointer.X -= s.childRect.X
	event.Pointer.Y -= s.childRect.Y
	return context.handleEvent(s.element, event)
}
