package widget

import (
	"slices"

	"github.com/metalgrid/weld/ui"
)

// MenuItem describes an action or a separator. Its ID identifies the row, not
// an independently focusable element. Enabled is a read-only query used by
// layout and input; nil allows activation. Activation closes the menu
// before calling Execute, which may be nil. A separator ignores Label,
// Enabled, and Execute.
type MenuItem struct {
	ID        ui.ID
	Label     string
	Enabled   func() bool
	Execute   func()
	Separator bool
}

// Menu is a single focus stop for a list of overlay actions.
type Menu struct {
	styleMetadata
	id      ui.ID
	items   []MenuItem
	actions []menuAction

	opening *OverlayHandle
	active  int
	pressed int
	scroll  ui.ScrollState
	frame   menuFrame

	// Guard user predicates against recursively querying the same menu.
	checkingEnabled bool
}

// NewMenu retains the supplied rows and style. Use the menu as the direct
// content of an OverlayHost layer to activate its actions.
func NewMenu(id ui.ID, style Style, items ...MenuItem) *Menu {
	m := &Menu{id: id, items: slices.Clone(items), styleMetadata: styleMetadata{typeName: "menu", defaultStyle: style.clone()}, active: -1, pressed: -1}
	m.initActions()
	return m
}

// ID returns the menu's stable routing key.
func (m *Menu) ID() ui.ID { return m.id }

// TabStop reports that the menu, rather than its individual rows, takes focus.
func (*Menu) TabStop() bool { return true }

// bindOpening discards interaction and hit geometry from the previous opening
// before the new overlay takes focus. It must not invoke application callbacks.
func (m *Menu) bindOpening(handle *OverlayHandle) {
	m.opening = handle
	m.active, m.pressed = -1, -1
	m.state.Hover, m.state.Active = false, false
	m.scroll = ui.ScrollState{}
	m.frame = menuFrame{}
}

func (m *Menu) currentOpening(handle *OverlayHandle) bool {
	return m.opening == handle && handle.Open() && handle.entry.host.top() == handle.entry
}

func (m *Menu) itemEnabled(index int) bool {
	if index < 0 || index >= len(m.items) || m.items[index].Separator {
		return false
	}
	predicate := m.items[index].Enabled
	if predicate == nil {
		return true
	}
	if m.checkingEnabled {
		return false
	}
	m.checkingEnabled = true
	defer func() { m.checkingEnabled = false }()
	return predicate()
}
