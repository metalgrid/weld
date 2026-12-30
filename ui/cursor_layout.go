package ui

import "github.com/metalgrid/weld/internal/cursorstyle"

func cursorFor(child Element, local Point) Cursor {
	if isElementDisabled(child) {
		return CursorDefault
	}
	if shape := cursorstyle.Lookup[Cursor](child, false, false); shape != CursorAuto {
		return shape
	}
	if provider, ok := child.(CursorProvider); ok {
		if shape := provider.CursorAt(local); shape != CursorAuto {
			return shape
		}
	}
	return CursorDefault
}

func localPoint(rect Rect, p Point) Point { return Point{X: p.X - rect.X, Y: p.Y - rect.Y} }

// CursorAt uses the same clipped child and translation as pointer events.
func (c *Container) CursorAt(p Point) Cursor {
	return cursorFor(c.pointerChild(p))
}
func (c *Container) pointerChild(p Point) (Element, Point) {
	if c.styled != nil {
		return c.styledChildAt(c.id, p)
	}
	return c.childAt(p)
}

func (c *Container) childAt(p Point) (Element, Point) {
	if (Rect{Width: c.width, Height: c.height}).Contains(p) {
		for i := range c.children {
			if c.direction == LayoutStack {
				i = len(c.children) - 1 - i
			}
			rect := c.childRects[i]
			local := localPoint(rect, p)
			if (Rect{Width: rect.Width, Height: rect.Height}).Contains(local) {
				return c.children[i], local
			}
		}
	}
	return nil, Point{}
}

func (c *Container) styledChildAt(target ID, p Point) (Element, Point) {
	s := c.styled
	for i := range s.placed {
		if c.direction == LayoutStack {
			i = len(s.placed) - 1 - i
		}
		child, slot := s.children[i].element, s.placed[i]
		if (target == c.id || target == child.ID()) && slot.visible.Contains(p) {
			return child, localPoint(slot.content, p)
		}
	}
	return nil, Point{}
}

// CursorAt resolves a pointer relative to the matching grid cell.
func (g *Grid) CursorAt(p Point) Cursor { return cursorFor(g.childAt(p)) }

func (g *Grid) childAt(p Point) (Element, Point) {
	for i, cell := range g.cells {
		rect := g.childRects[i]
		local := localPoint(rect, p)
		if (Rect{Width: rect.Width, Height: rect.Height}).Contains(local) {
			return cell.Element, local
		}
	}
	return nil, Point{}
}

// CursorAt leaves the arrow over the outer margin and padding.
func (s *Spaced) CursorAt(p Point) Cursor {
	return cursorFor(s.pointerChild(p))
}
func (s *Spaced) pointerChild(p Point) (Element, Point) {
	if !s.childRect.Contains(p) {
		return nil, Point{}
	}
	return s.element, localPoint(s.childRect, p)
}
