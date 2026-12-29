package widget

import (
	"github.com/metalgrid/weld/internal/cursorstyle"
	"github.com/metalgrid/weld/internal/pointer"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
)

type cursorSlot = cursorstyle.Slot[ui.Cursor]

// CursorStyle opts a custom element in to host CSS cursor styling. Embed its
// zero value by value in a control that implements ui.StyleMetadataProvider,
// then pass the control's pointer to LoadFileTheme or LoadThemeFS. Use the
// control and its theme on the UI thread, and do not copy it after attachment.
// CursorStyle does not style layout, painting, or named parts.
type CursorStyle struct {
	cursorSlot
}

type cursorStyleBinding struct {
	bindings *presentation.Bindings
	key      string
}

func (b cursorStyleBinding) lookup(element any, focused, active bool) ui.Cursor {
	if provider, ok := element.(ui.StateMetadataProvider); ok {
		state := provider.StateMetadata()
		if state.Disabled {
			return ui.CursorAuto
		}
		focused = focused || state.Focus
		active = active || state.Active
	}

	state := presentation.Hovered
	if focused {
		state |= presentation.Focused
	}
	if active {
		state |= presentation.Pressed
	}
	frame, _ := b.bindings.Snapshot()
	host, _ := frame.Lookup(b.key, state)
	keyword, ok := host.Slots(presentation.Host).Alignment("cursor")
	if !ok {
		return ui.CursorAuto
	}
	return pointer.Keyword(keyword)
}
