package widget

import "github.com/metalgrid/weld/ui"

// CursorAt resolves cursor styles using the visible row and its last laid-out
// enabled state, without running application predicates.
func (m *Menu) CursorAt(local ui.Point) ui.Cursor {
	index := m.rowAt(local)
	switch {
	case index < 0:
		if !m.frame.box.Contains(m.frame.style.contentPoint(local)) {
			return ui.CursorDefault
		}
		return m.resolveCursor(ui.CursorDefault, false)
	case m.items[index].Separator:
		return m.resolveCursor(ui.CursorDefault, false, "separator")
	case !m.frame.rows[index].enabled:
		return m.resolveCursor(ui.CursorDefault, false, "disabled")
	case index == m.active:
		return m.resolveCursor(ui.CursorPointer, false, "selection")
	default:
		return m.resolveCursor(ui.CursorPointer, false)
	}
}
