package widget

import (
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

type localViewport = viewport.Slot[ui.Rect]

func (t *Tabs) revealChild(childID string, local ui.Rect) ui.Rect {
	index := t.selectedIndex()
	if index < 0 || t.items[index].Content == nil || t.items[index].Content.ID() != ui.ID(childID) {
		return ui.Rect{}
	}
	placement := t.contentRect
	placement.Width, placement.Height = t.contentSize.Width, t.contentSize.Height
	return widgetTarget(t.style.contentOrigin(), placement, local)
}

func (d *Dropdown) revealChild(childID string, local ui.Rect) ui.Rect {
	if d.input == nil || d.input.ID() != ui.ID(childID) || !d.state.Open() {
		return ui.Rect{}
	}
	return widgetTarget(d.style.contentOrigin(), d.inputRect, local)
}

func widgetTarget(origin ui.Point, placement, local ui.Rect) ui.Rect {
	if local == (ui.Rect{}) {
		local.Width, local.Height = placement.Width, placement.Height
	}
	local.X += origin.X + placement.X
	local.Y += origin.Y + placement.Y
	return local
}
