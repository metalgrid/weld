package ui

import "github.com/metalgrid/weld/internal/viewport"

type localViewport = viewport.Slot[Rect]

func (c *Container) revealChild(childID string, local Rect) Rect {
	if c.styled != nil {
		for i, slot := range c.styled.placed {
			if c.styled.children[i].element.ID() == ID(childID) {
				return placedTarget(slot.content, local)
			}
		}
		return Rect{}
	}
	for i, child := range c.children {
		if child.ID() == ID(childID) {
			return placedTarget(c.childRects[i], local)
		}
	}
	return Rect{}
}

func (g *Grid) revealChild(childID string, local Rect) Rect {
	for i, child := range g.children {
		if child.ID() == ID(childID) {
			return placedTarget(g.childRects[i], local)
		}
	}
	return Rect{}
}

func (s *Spaced) revealChild(childID string, local Rect) Rect {
	// Spaced and its element share a node. The ID names a child of the
	// wrapped element, not the wrapped element itself.
	target := viewport.Reveal(s.element, childID, local)
	if target != (Rect{}) {
		target.X += s.childRect.X
		target.Y += s.childRect.Y
	}
	return target
}

func (s *Spaced) viewportKey(key string) bool {
	return viewport.Key[Rect](s.element, key)
}

func placedTarget(placement, local Rect) Rect {
	if local == (Rect{}) {
		return placement
	}
	local.X += placement.X
	local.Y += placement.Y
	return local
}
