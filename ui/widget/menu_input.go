package widget

import (
	"sort"

	"github.com/metalgrid/weld/ui"
)

// HandleEvent changes the highlighted row, scrolls the menu, or activates a
// matching pointer press or keyboard selection on the current opening.
func (m *Menu) HandleEvent(ctx *ui.EventContext, event ui.Event) bool {
	if event.Target != m.id {
		return false
	}
	if event.Type == ui.EventPointerCancel {
		wasPressed := m.pressed >= 0
		m.pressed = -1
		return wasPressed
	}
	handle := m.opening
	if !m.currentOpening(handle) || ctx.IsDisabled(m) || m.checkingEnabled {
		return false
	}
	switch event.Type {
	case ui.EventPointerMove, ui.EventPointerDown:
		if event.Type == ui.EventPointerDown {
			m.pressed = -1
			if ctx.Focus(m.id) != nil || !m.currentOpening(handle) || ctx.IsDisabled(m) {
				return false
			}
		}
		index := m.rowAt(event.Pointer)
		allowed := m.itemEnabled(index)
		if !m.currentOpening(handle) || ctx.IsDisabled(m) {
			return true
		}
		m.active = -1
		if allowed {
			m.active = index
			if event.Type == ui.EventPointerDown {
				m.pressed = index
			}
		}
		return true
	case ui.EventPointerUp:
		index := m.pressed
		m.pressed = -1
		if index >= 0 && ctx.CanActivatePointerRelease(m.id) && m.rowAt(event.Pointer) == index {
			m.activate(ctx, handle, index)
		}
		return true
	case ui.EventMouseWheel:
		before := m.scroll.Offset()
		m.scroll.ScrollBy(-event.Wheel.Y * max(20, m.frame.style.FontSize*2))
		if m.scroll.Offset() != before {
			m.pressed = -1
			if m.rowRect(m.active) == (ui.Rect{}) {
				m.active = -1
			}
		}
		return true
	case ui.EventKeyDown:
		return m.handleKey(ctx, handle, event.Key)
	}
	return false
}

func (m *Menu) handleKey(ctx *ui.EventContext, handle *OverlayHandle, key ui.Key) bool {
	var start, step int
	switch key {
	case "ArrowDown":
		start, step = m.active+1, 1
	case "ArrowUp":
		start, step = m.active-1, -1
		if m.active < 0 {
			start = len(m.items) - 1
		}
	case "Home":
		start, step = 0, 1
	case "End":
		start, step = len(m.items)-1, -1
	case "Enter", " ", "Space":
		m.pressed = -1
		if m.rowRect(m.active) != (ui.Rect{}) {
			m.activate(ctx, handle, m.active)
		}
		return true
	default:
		return false
	}
	m.pressed = -1
	for index := start; index >= 0 && index < len(m.items); index += step {
		allowed := m.itemEnabled(index)
		if !m.currentOpening(handle) || ctx.IsDisabled(m) {
			return true
		}
		if allowed {
			m.active = index
			m.reveal(index)
			break
		}
	}
	return true
}

// activate rechecks the exact opening after Enabled, which can run arbitrary
// application code. Close also rejects covered or retired openings.
func (m *Menu) activate(ctx *ui.EventContext, handle *OverlayHandle, index int) bool {
	if m.checkingEnabled || !m.currentOpening(handle) || ctx.IsDisabled(m) || !m.itemEnabled(index) ||
		!m.currentOpening(handle) || ctx.IsDisabled(m) {
		return false
	}
	execute := m.items[index].Execute
	if !handle.Close() {
		return false
	}
	if execute != nil {
		execute()
	}
	return true
}

func (m *Menu) rowAt(point ui.Point) int {
	point = m.frame.style.contentPoint(point)
	if !m.frame.box.Contains(point) {
		return -1
	}
	y := point.Y + m.scroll.Offset()
	index := sort.Search(len(m.frame.rows), func(i int) bool {
		return m.frame.offsets[i+1] > y
	})
	if index == len(m.frame.rows) {
		return -1
	}
	return index
}

func (m *Menu) reveal(index int) {
	if index < 0 || index >= len(m.frame.rows) {
		return
	}
	top, bottom := m.frame.offsets[index], m.frame.offsets[index+1]
	offset, height := m.scroll.Offset(), m.frame.box.Height
	if top < offset || bottom-top > height {
		m.scroll.SetOffset(top)
	} else if bottom > offset+height {
		m.scroll.SetOffset(bottom - height)
	}
}
