package ui

// ID is a stable element identifier within an application.
type ID string

// Element describes one node in a UI tree.
type Element interface {
	ID() ID
	Layout(*LayoutContext, Constraints) (Size, error)
	Paint(*PaintContext)
	HandleEvent(*EventContext, Event) bool
}
