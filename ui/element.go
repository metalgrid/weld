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

// TabStop optionally lets an element participate in keyboard focus traversal.
// A true result makes the element a candidate when it is visible and enabled.
// The result may change with the element's state.
type TabStop interface {
	TabStop() bool
}

// InputChildrenProvider optionally exposes an element's direct, independently
// routed children. InputChildren calls yield synchronously in stable order,
// including hidden children with visible=false, and stops when yield returns
// false. It must not retain yield. Visibility is local to this parent. For a
// retained run, each child must have a stable, unique, nonempty ID, and child
// identity and order stay fixed between successful root replacements.
type InputChildrenProvider interface {
	InputChildren(yield func(child Element, visible bool) bool)
}
