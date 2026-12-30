package widget

import (
	"github.com/metalgrid/weld/ui"
	"strconv"
)

// Each action is a fixed routing target for accessibility, not a Tab stop.
// Namespace the targets by menu and ordinal so item IDs can remain local.
type menuAction struct {
	menu  *Menu
	index int
	id    ui.ID
}

func (m *Menu) initActions() {
	m.actions = make([]menuAction, len(m.items))
	for i, item := range m.items {
		if !item.Separator {
			m.actions[i] = menuAction{menu: m, index: i, id: m.id + ":action:" + ui.ID(strconv.Itoa(i))}
		}
	}
}

// InputChildren exposes visible actions without moving keyboard focus off the menu.
func (m *Menu) InputChildren(yield func(ui.Element, bool) bool) {
	for i := range m.actions {
		a := &m.actions[i]
		if a.menu != nil && !yield(a, m.rowRect(i) != (ui.Rect{})) {
			return
		}
	}
}

func (a *menuAction) ID() ui.ID { return a.id }
func (a *menuAction) Layout(*ui.LayoutContext, ui.Constraints) (ui.Size, error) {
	r := a.menu.rowRect(a.index)
	return ui.Size{Width: r.Width, Height: r.Height}, nil
}
func (*menuAction) Paint(*ui.PaintContext) {}
func (a *menuAction) StateMetadata() ui.StateMetadata {
	rows := a.menu.frame.rows
	return ui.StateMetadata{Disabled: a.index >= len(rows) || !rows[a.index].enabled}
}
func (a *menuAction) Accessibility() ui.Accessibility {
	return ui.Accessibility{Role: ui.RoleButton, Name: a.menu.items[a.index].caption(), Activatable: !a.StateMetadata().Disabled}
}
func (a *menuAction) HandleEvent(ctx *ui.EventContext, e ui.Event) bool {
	m := a.menu
	return e.Type == ui.EventKeyDown && e.Key == "Enter" && e.Target == a.id && m.rowRect(a.index) != (ui.Rect{}) && m.activate(ctx, m.opening, a.index)
}
