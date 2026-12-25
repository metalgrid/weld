package ui

import "fmt"

// LayoutDirection identifies a container layout strategy.
type LayoutDirection uint8

const (
	// LayoutRow places children from left to right.
	LayoutRow LayoutDirection = iota
	// LayoutColumn places children from top to bottom.
	LayoutColumn
	// LayoutStack places children at the same origin.
	LayoutStack
)

// Container lays out and paints a group of child elements.
type Container struct {
	id         ID
	direction  LayoutDirection
	children   []Element
	childRects []Rect
	width      float32
	height     float32
	styled     *styledPlacement
}

// NewRow creates a left-to-right container.
func NewRow(id ID, children ...Element) *Container {
	return newContainer(id, LayoutRow, children...)
}

// NewColumn creates a top-to-bottom container.
func NewColumn(id ID, children ...Element) *Container {
	return newContainer(id, LayoutColumn, children...)
}

// NewStack creates a container that overlaps its children.
func NewStack(id ID, children ...Element) *Container {
	return newContainer(id, LayoutStack, children...)
}

func newContainer(id ID, direction LayoutDirection, children ...Element) *Container {
	return &Container{
		id:         id,
		direction:  direction,
		children:   children,
		childRects: make([]Rect, len(children)),
	}
}

// ID returns the stable container identifier.
func (c *Container) ID() ID {
	return c.id
}

// InputChildren visits the container's children in layout order.
func (c *Container) InputChildren(yield func(Element, bool) bool) {
	if c.styled != nil {
		for _, child := range c.styled.children {
			if !yield(child.element, true) {
				return
			}
		}
		return
	}
	for _, child := range c.children {
		if !yield(child, true) {
			return
		}
	}
}

// Layout computes child rectangles and returns the container size.
func (c *Container) Layout(context *LayoutContext, constraints Constraints) (Size, error) {
	if c.styled != nil {
		return c.layoutStyled(context, constraints)
	}
	var size Size
	var err error
	switch c.direction {
	case LayoutRow:
		size, err = c.layoutLinear(context, constraints, true)
	case LayoutColumn:
		size, err = c.layoutLinear(context, constraints, false)
	case LayoutStack:
		size, err = c.layoutStack(context, constraints)
	default:
		return Size{}, fmt.Errorf("ui: unknown layout direction %d", c.direction)
	}
	if err != nil {
		return Size{}, err
	}
	c.width = size.Width
	c.height = size.Height
	return size, nil
}

func (c *Container) childContext(parent *LayoutContext) *LayoutContext {
	if parent == nil {
		parent = &LayoutContext{}
	}
	return &LayoutContext{Children: c.children, Measure: parent.Measure, Shape: parent.Shape, StyleSheet: parent.StyleSheet}
}

func (c *Container) layoutLinear(context *LayoutContext, constraints Constraints, horizontal bool) (Size, error) {
	var main float32
	var cross float32
	for i, child := range c.children {
		childConstraints := Constraints{Max: constraints.Max}
		if horizontal {
			childConstraints.Max.Width = max(0, constraints.Max.Width-main)
			childConstraints.Min.Height = constraints.Min.Height
		} else {
			childConstraints.Max.Height = max(0, constraints.Max.Height-main)
			childConstraints.Min.Width = constraints.Min.Width
		}
		size, err := child.Layout(c.childContext(context), childConstraints)
		if err != nil {
			return Size{}, fmt.Errorf("ui: layout child %q: %w", child.ID(), err)
		}
		rect := Rect{Width: size.Width, Height: size.Height}
		if horizontal {
			rect.X = main
			main += size.Width
			cross = max(cross, size.Height)
		} else {
			rect.Y = main
			main += size.Height
			cross = max(cross, size.Width)
		}
		c.childRects[i] = rect
	}

	size := Size{Width: cross, Height: main}
	if horizontal {
		size = Size{Width: main, Height: cross}
	}
	return size.Constrain(constraints), nil
}

func (c *Container) layoutStack(context *LayoutContext, constraints Constraints) (Size, error) {
	var result Size
	for i, child := range c.children {
		size, err := child.Layout(c.childContext(context), constraints)
		if err != nil {
			return Size{}, fmt.Errorf("ui: layout child %q: %w", child.ID(), err)
		}
		size = size.Constrain(constraints)
		c.childRects[i] = Rect{Width: size.Width, Height: size.Height}
		result.Width = max(result.Width, size.Width)
		result.Height = max(result.Height, size.Height)
	}
	return result.Constrain(constraints), nil
}

// Paint paints children in their recorded order.
func (c *Container) Paint(context *PaintContext) {
	if c.styled != nil {
		c.styled.paint(context)
		return
	}
	context.SetClip(Rect{Width: c.width, Height: c.height})
	for i, child := range c.children {
		rect := c.childRects[i]
		childContext := context.Child(Point{X: rect.X, Y: rect.Y})
		child.Paint(childContext)
		context.Append(childContext.Commands())
	}
}

// HandleEvent forwards an event to the matching child.
func (c *Container) HandleEvent(context *EventContext, event Event) bool {
	if c.styled != nil {
		return c.handleStyledEvent(context, event)
	}
	if event.Target == c.id && (event.Type == EventPointerMove || event.Type == EventPointerDown || event.Type == EventPointerUp || event.Type == EventMouseWheel) {
		if !(Rect{Width: c.width, Height: c.height}).Contains(event.Pointer) {
			return false
		}
		for i, child := range c.children {
			rect := c.childRects[i]
			pointer := event.Pointer
			pointer.X -= rect.X
			pointer.Y -= rect.Y
			if (Rect{Width: rect.Width, Height: rect.Height}).Contains(pointer) {
				event.Pointer = pointer
				event.Target = child.ID()
				return context.handleEvent(child, event)
			}
		}
		return false
	}
	for _, child := range c.children {
		if child.ID() == event.Target {
			return context.handleEvent(child, event)
		}
	}
	return false
}
