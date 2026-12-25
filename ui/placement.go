package ui

import (
	"fmt"
	"math"
	"reflect"
	"slices"
)

// intrinsicMeasurer is optional for Elements in the private styled path.
// IntrinsicSize returns unconstrained content size, without box insets. It may
// use the text measurer but must not change the element's layout or paint state.
type intrinsicMeasurer interface {
	IntrinsicSize(*LayoutContext) (Size, error)
}

type styledChild struct {
	element Element
	style   sizingStyle // A nested styled Container supplies its own record instead.
}

type styledPlacement struct {
	style    sizingStyle
	children []styledChild
	placed   []placedChild // Nil until the entire tree has completed layout.
}

type placedChild struct {
	content Rect
	visible Rect
}

// newStyledContainer opts in with sizing records from sizingFromStyle. Public
// constructors continue to use legacy placement.
func newStyledContainer(id ID, direction LayoutDirection, style sizingStyle, children ...styledChild) *Container {
	return &Container{id: id, direction: direction, styled: &styledPlacement{
		style: style, children: slices.Clone(children),
	}}
}

// placementPass holds measurements and staged rectangles for one layout call.
// A nested container uses its already measured pass for final layout, with its
// allocated content size: its parent has already dealt with its frame/margin.
type placementPass struct {
	container *Container
	context   *LayoutContext
	intrinsic Size
	items     []flexItem
	nested    []*placementPass
	placed    []placedChild
}

func (c *Container) layoutStyled(context *LayoutContext, constraints Constraints) (Size, error) {
	c.styled.clear()
	pass, err := c.measurePlacement(context)
	if err != nil {
		return Size{}, err
	}
	style := c.styled.style
	box := style.resolve(pass.intrinsic, constraints)
	inset := func(outer, border, margin, padding float32) float64 {
		return min(float64(outer), float64(margin)+min(float64(border), float64(padding)+float64(style.box.border)))
	}
	content := flexHorizontal.rect(
		inset(box.outer.Width, box.border.Width, style.box.margin.Left, style.box.padding.Left),
		inset(box.outer.Height, box.border.Height, style.box.margin.Top, style.box.padding.Top),
		float64(box.content.Width), float64(box.content.Height),
	)
	if err := pass.layout(content); err != nil {
		return Size{}, err
	}
	pass.publish()
	return box.outer, nil
}

func (s *styledPlacement) clear() {
	s.placed = nil
	for _, child := range s.children {
		if nested, ok := child.element.(*Container); ok && nested != nil && nested.styled != nil {
			nested.styled.clear()
		}
	}
}

func (c *Container) measurePlacement(parent *LayoutContext) (*placementPass, error) {
	if c.direction != LayoutRow && c.direction != LayoutColumn && c.direction != LayoutStack {
		return nil, fmt.Errorf("ui: unknown layout direction %d", c.direction)
	}
	s := c.styled
	ctx := &LayoutContext{Children: make([]Element, len(s.children))}
	if parent != nil {
		ctx.Measure = parent.Measure
		ctx.Shape = parent.Shape
	}
	for i, child := range s.children {
		ctx.Children[i] = child.element
	}
	pass := &placementPass{
		container: c, context: ctx, items: make([]flexItem, len(s.children)), nested: make([]*placementPass, len(s.children)),
	}
	var width, height float64
	unbounded := Constraints{Max: Size{Width: math.MaxFloat32, Height: math.MaxFloat32}}
	for i, child := range s.children {
		item, err := pass.measureChild(i, child)
		if err != nil {
			return nil, err
		}
		pass.items[i] = item
		outer := item.style.resolve(item.intrinsic, unbounded).outer
		if c.direction == LayoutRow {
			width += float64(outer.Width)
		} else {
			width = max(width, float64(outer.Width))
		}
		if c.direction == LayoutColumn {
			height += float64(outer.Height)
		} else {
			height = max(height, float64(outer.Height))
		}
	}
	gaps := float64(max(0, len(s.children)-1)) * float64(s.style.gap)
	switch c.direction {
	case LayoutRow:
		width += gaps
	case LayoutColumn:
		height += gaps
	}
	pass.intrinsic = Size{Width: float32(min(width, math.MaxFloat32)), Height: float32(min(height, math.MaxFloat32))}
	return pass, nil
}

func (p *placementPass) measureChild(i int, child styledChild) (flexItem, error) {
	if nested, ok := child.element.(*Container); ok && nested != nil && nested.styled != nil {
		pass, err := nested.measurePlacement(p.context)
		if err != nil {
			return flexItem{}, fmt.Errorf("ui: measure child %q: %w", nested.ID(), err)
		}
		p.nested[i] = pass
		return flexItem{style: nested.styled.style, intrinsic: pass.intrinsic}, nil
	}
	measure, ok := child.element.(intrinsicMeasurer)
	if !ok {
		return flexItem{}, fmt.Errorf("ui: styled container %q child %d (%T) does not support intrinsic measurement", p.container.ID(), i, child.element)
	}
	value := reflect.ValueOf(measure)
	if value.Kind() == reflect.Pointer && value.IsNil() {
		return flexItem{}, fmt.Errorf("ui: styled container %q child %d (%T) is nil", p.container.ID(), i, child.element)
	}
	size, err := measure.IntrinsicSize(p.context)
	if err != nil {
		return flexItem{}, fmt.Errorf("ui: measure child %q: %w", child.element.ID(), err)
	}
	if !(size.Width >= 0 && size.Width <= math.MaxFloat32 && size.Height >= 0 && size.Height <= math.MaxFloat32) {
		return flexItem{}, fmt.Errorf("ui: measure child %q: invalid intrinsic size %v", child.element.ID(), size)
	}
	return flexItem{style: child.style, intrinsic: size}, nil
}

func (p *placementPass) layout(content Rect) error {
	s := p.container.styled
	available := Size{Width: content.Width, Height: content.Height}
	var allocations []flexPlacement
	switch p.container.direction {
	case LayoutRow:
		allocations = flexHorizontal.allocate(s.style, available, p.items)
	case LayoutColumn:
		allocations = flexVertical.allocate(s.style, available, p.items)
	case LayoutStack:
		allocations = p.allocateStack(available)
	}
	p.placed = make([]placedChild, len(s.children))
	for i, child := range s.children {
		rect := allocations[i].content
		size := Size{Width: rect.Width, Height: rect.Height}
		var err error
		if nested := p.nested[i]; nested != nil {
			err = nested.layout(Rect{Width: size.Width, Height: size.Height})
		} else {
			_, err = child.element.Layout(p.context, Constraints{Min: size, Max: size})
		}
		if err != nil {
			return fmt.Errorf("ui: layout child %q: %w", child.element.ID(), err)
		}
		rect.X = float32(min(float64(rect.X)+float64(content.X), math.MaxFloat32))
		rect.Y = float32(min(float64(rect.Y)+float64(content.Y), math.MaxFloat32))
		visible := (&PaintContext{}).intersect(rect, content)
		p.placed[i] = placedChild{content: rect, visible: visible}
	}
	return nil
}

func (p *placementPass) allocateStack(available Size) []flexPlacement {
	style := p.container.styled.style
	result := make([]flexPlacement, len(p.items))
	for i, item := range p.items {
		s, b := item.style, item.style.box
		x := newFlexAxisBox(s.width, item.intrinsic.Width, b.horizontal(), b.margin.Left, b.padding.Left, b.border)
		y := newFlexAxisBox(s.height, item.intrinsic.Height, b.vertical(), b.margin.Top, b.padding.Top, b.border)
		target := x.clamp(x.basis)
		start, _ := flexJustify(style.justifyContent, max(0, float64(available.Width)-target-x.metrics.margin), 1)
		result[i] = (flexAllocation{main: x, cross: y, target: target}).place(flexHorizontal, start, float64(available.Height), style.alignItems)
	}
	return result
}

func (p *placementPass) publish() {
	p.container.styled.placed = p.placed
	for _, nested := range p.nested {
		if nested != nil {
			nested.publish()
		}
	}
}

func (s *styledPlacement) paint(context *PaintContext) {
	for i, slot := range s.placed {
		child := context.Child(Point{})
		child.SetClip(slot.visible)
		clip := *child.clip
		if !(clip.Width > 0 && clip.Height > 0) {
			continue
		}
		child.origin.X += slot.content.X
		child.origin.Y += slot.content.Y
		s.children[i].element.Paint(child)
		for _, command := range child.commands {
			// Shadows expand their render clip, even at the backend. Do not
			// emit one that the legacy command format cannot clip here.
			if command.Type == PaintShadow {
				bounds := command.Clip
				if !(bounds.X >= clip.X && bounds.Y >= clip.Y &&
					bounds.X+bounds.Width <= clip.X+clip.Width && bounds.Y+bounds.Height <= clip.Y+clip.Height) {
					continue
				}
			}
			context.commands = append(context.commands, command)
		}
	}
}

func (c *Container) handleStyledEvent(context *EventContext, event Event) bool {
	s := c.styled
	switch event.Type {
	case EventPointerMove, EventPointerDown, EventPointerUp, EventMouseWheel:
		for i := range s.placed {
			if c.direction == LayoutStack {
				i = len(s.placed) - 1 - i
			}
			child, slot := s.children[i].element, s.placed[i]
			if (event.Target == c.id || event.Target == child.ID()) && slot.visible.Contains(event.Pointer) {
				event.Target = child.ID()
				event.Pointer.X -= slot.content.X
				event.Pointer.Y -= slot.content.Y
				return context.handleEvent(child, event)
			}
		}
	default:
		for i := range s.placed {
			child := s.children[i].element
			if child.ID() == event.Target {
				return context.handleEvent(child, event)
			}
		}
	}
	return false
}
